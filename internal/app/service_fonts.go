package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"stillpoets/internal/domain"
	booksync "stillpoets/internal/sync"
)

// IsFontSyncEnabled 返回当前是否开启了 WebDAV 自定义字体同步。
func (s *Service) IsFontSyncEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile.Enabled && s.profile.BaseURL != "" && s.profile.SyncFonts
}

// SetSyncFontsEnabled 切换「同步导入的字体」选项并立即持久化到 WebDAV 配置文件，不触发工作区重置。
func (s *Service) SetSyncFontsEnabled(enabled bool) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("app: service closed")
	}
	if s.profile.SyncFonts == enabled {
		s.mu.Unlock()
		return nil
	}
	next := s.profile
	next.SyncFonts = enabled
	if err := s.writeWebDAVConfig(next, s.migrationSources); err != nil {
		s.mu.Unlock()
		return err
	}
	s.profile = next
	canSync := enabled && s.profile.Enabled && strings.TrimSpace(s.profile.BaseURL) != ""
	s.mu.Unlock()

	s.LogEvent("font", "set syncFonts=%v", enabled)
	s.notifyDataChanged()
	if canSync {
		s.scheduleDebouncedSync()
	}
	return nil
}

// onLocalFontImported 在本地新导入字体后检查是否需要解除旧墓碑并触发防抖同步。
func (s *Service) onLocalFontImported(filename string) {
	if !s.IsFontSyncEnabled() {
		return
	}
	s.scheduleDebouncedSync()
}

// ListAvailableFonts 聚合本地已下载自定义字体与云端已同步但未下载字体（按名称稳定排序）。
// 仅在开启「同步导入的字体」时展示云端未下载字体，且绝不自动下载或更改当前阅读字体。
func (s *Service) ListAvailableFonts(ctx context.Context) []FontItem {
	local := s.ListLocalFonts()
	byFile := make(map[string]FontItem, len(local))
	for _, lf := range local {
		byFile[lf.Filename] = FontItem{
			Family:     lf.Family,
			Filename:   lf.Filename,
			Path:       lf.Path,
			Size:       lf.Size,
			Downloaded: true,
		}
	}

	if s.IsFontSyncEnabled() {
		if synced, err := s.store.ListActiveSyncedFonts(ctx); err == nil {
			for _, sf := range synced {
				if cur, ok := byFile[sf.Filename]; ok {
					cur.CloudSynced = true
					cur.Hash = sf.Hash
					byFile[sf.Filename] = cur
					continue
				}
				byFile[sf.Filename] = FontItem{
					Family:      sf.Family,
					Filename:    sf.Filename,
					Size:        sf.Size,
					Hash:        sf.Hash,
					Downloaded:  false,
					CloudSynced: true,
				}
			}
		}
	}

	out := make([]FontItem, 0, len(byFile))
	for _, item := range byFile {
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b FontItem) int {
		if cmp := strings.Compare(strings.ToLower(a.Family), strings.ToLower(b.Family)); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Filename, b.Filename)
	})
	return out
}

// DownloadCloudFont 在用户显式点击某款未下载的云端自定义字体时，从 WebDAV 按需下载、校验 SHA-256 并保存到本地私有字体目录。
// 注意：本方法仅落盘字体文件，不自动修改用户当前阅读字体设置。
func (s *Service) DownloadCloudFont(ctx context.Context, filename string) (LocalFont, []byte, error) {
	if !domain.IsValidFontFilename(filename) {
		return LocalFont{}, nil, errors.New("app: invalid font filename")
	}
	sf, err := s.store.GetSyncedFont(ctx, filename)
	if err != nil {
		return LocalFont{}, nil, fmt.Errorf("未找到云端字体记录 %s：%w", filename, err)
	}
	if !sf.Active || !domain.IsHexSHA256(sf.Hash) {
		return LocalFont{}, nil, fmt.Errorf("云端字体 %s 元数据无效或已被移除", filename)
	}

	dst := filepath.Join(s.dataDir, "fonts", sf.Filename)
	if existing, readErr := os.ReadFile(dst); readErr == nil && len(existing) > 0 {
		sum := sha256.Sum256(existing)
		if hex.EncodeToString(sum[:]) == sf.Hash {
			return LocalFont{
				Family:   sf.Family,
				Filename: sf.Filename,
				Path:     dst,
				Size:     int64(len(existing)),
			}, existing, nil
		}
	}

	client, err := s.newWebDAVClient()
	if err != nil {
		return LocalFont{}, nil, err
	}
	raw, err := booksync.NewEngine(client).DownloadFontAsset(ctx, sf)
	if err != nil {
		s.LogEvent("font", "download cloud font %s failed: %v", sf.Filename, err)
		return LocalFont{}, nil, err
	}
	if err := os.MkdirAll(filepath.Join(s.dataDir, "fonts"), 0o755); err != nil {
		return LocalFont{}, nil, err
	}
	if err := writeFileAtomic(dst, raw); err != nil {
		return LocalFont{}, nil, err
	}
	s.LogEvent("font", "downloaded cloud font family=%s file=%s sizeBytes=%d", sf.Family, sf.Filename, len(raw))
	s.notifyDataChanged()
	return LocalFont{
		Family:   sf.Family,
		Filename: sf.Filename,
		Path:     dst,
		Size:     int64(len(raw)),
	}, raw, nil
}

func writeFileAtomic(dst string, raw []byte) error {
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// syncLocalFontsToRemote 在开启字体同步时，将本机私有目录中尚未上传的自定义字体上传至 WebDAV 不可变目录并记录元数据。
func (s *Service) syncLocalFontsToRemote(ctx context.Context, engine *booksync.Engine, epoch uint64) (uploadedAny bool, errMsg string) {
	if !s.IsFontSyncEnabled() {
		return false, ""
	}
	localFonts := s.ListLocalFonts()
	if len(localFonts) == 0 {
		return false, ""
	}
	existingList, err := s.store.ListAllSyncedFonts(ctx)
	if err != nil {
		return false, err.Error()
	}
	existingByFile := make(map[string]domain.SyncedFont, len(existingList))
	for _, sf := range existingList {
		existingByFile[sf.Filename] = sf
	}
	meta, err := s.store.GetSyncMeta(ctx)
	if err != nil {
		return false, err.Error()
	}

	var firstErr string
	for _, lf := range localFonts {
		if ctx.Err() != nil {
			return uploadedAny, ctx.Err().Error()
		}
		uploaded, uErr := s.uploadOneLocalFont(ctx, engine, epoch, lf, existingByFile, meta.InstallID)
		if uErr != nil {
			s.LogEvent("font", "sync font %s failed: %v", lf.Filename, uErr)
			if firstErr == "" {
				firstErr = fmt.Sprintf("字体 %s 同步失败：%v", lf.Family, uErr)
			}
			continue
		}
		uploadedAny = uploadedAny || uploaded
	}
	return uploadedAny, firstErr
}

func (s *Service) uploadOneLocalFont(
	ctx context.Context,
	engine *booksync.Engine,
	epoch uint64,
	lf LocalFont,
	existingByFile map[string]domain.SyncedFont,
	localInstallID string,
) (bool, error) {
	if !domain.IsValidFontFilename(lf.Filename) {
		return false, nil
	}
	raw, err := os.ReadFile(lf.Path)
	if err != nil {
		return false, err
	}
	if len(raw) == 0 {
		return false, nil
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])

	if cur, ok := existingByFile[lf.Filename]; ok && cur.Hash == hash {
		// 已经同步过同哈希字体（或由其他设备删除了该字体），避免重复上传或死灰复燃
		if cur.Active || (cur.ActiveVer.InstallID != "" && cur.ActiveVer.InstallID != localInstallID) {
			return false, nil
		}
	}

	candidate := domain.SyncedFont{
		Filename: lf.Filename,
		Family:   lf.Family,
		Hash:     hash,
		Size:     int64(len(raw)),
	}
	if err := engine.UploadFontAsset(ctx, candidate, raw); err != nil {
		return false, err
	}
	s.mu.Lock()
	stale := s.workspaceEpoch != epoch
	s.mu.Unlock()
	if stale {
		return false, errSyncWorkspaceChanged
	}
	if _, err := s.store.UpsertSyncedFont(ctx, lf.Filename, lf.Family, hash, int64(len(raw))); err != nil {
		return false, err
	}
	s.LogEvent("font", "uploaded synced font family=%s file=%s sizeBytes=%d", lf.Family, lf.Filename, len(raw))
	return true, nil
}
