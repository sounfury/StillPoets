package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"stillpoets/internal/domain"
	"stillpoets/internal/sync/webdav"
)

// FontAssetPath 返回自定义字体在 WebDAV 工作区内的不可变内容寻址路径：fonts/<sha256>/<filename>。
func FontAssetPath(hash, filename string) (string, error) {
	if !domain.IsHexSHA256(hash) {
		return "", fmt.Errorf("sync: invalid font sha256 %q", hash)
	}
	if !domain.IsValidFontFilename(filename) {
		return "", fmt.Errorf("sync: invalid font filename %q", filename)
	}
	return fmt.Sprintf("%s/%s/%s", FontsDir, hash, filename), nil
}

// MergeFonts 按文件名确定性合并同步字体清单（满足交换律、结合律与幂等性）。
func MergeFonts(a, b []domain.SyncedFont) []domain.SyncedFont {
	merged := make(map[string]domain.SyncedFont, len(a)+len(b))
	insert := func(in domain.SyncedFont) {
		if !domain.IsValidFontFilename(in.Filename) {
			return
		}
		cur, exists := merged[in.Filename]
		if !exists {
			merged[in.Filename] = in
			return
		}
		merged[in.Filename] = mergeOneFont(cur, in)
	}
	for _, f := range a {
		insert(f)
	}
	for _, f := range b {
		insert(f)
	}

	out := make([]domain.SyncedFont, 0, len(merged))
	for _, f := range merged {
		out = append(out, f)
	}
	slices.SortFunc(out, func(x, y domain.SyncedFont) int {
		return strings.Compare(x.Filename, y.Filename)
	})
	return out
}

func mergeOneFont(x, y domain.SyncedFont) domain.SyncedFont {
	out := domain.SyncedFont{
		Filename:  x.Filename,
		CreatedAt: minPositive(x.CreatedAt, y.CreatedAt),
	}

	useXContent := false
	if cmp := x.ContentVer.Compare(y.ContentVer); cmp > 0 {
		useXContent = true
	} else if cmp == 0 {
		if x.Hash != y.Hash {
			useXContent = x.Hash > y.Hash
		} else {
			useXContent = x.Family >= y.Family
		}
	}
	if useXContent {
		out.Family = x.Family
		out.Hash = x.Hash
		out.Size = x.Size
		out.ContentVer = x.ContentVer
	} else {
		out.Family = y.Family
		out.Hash = y.Hash
		out.Size = y.Size
		out.ContentVer = y.ContentVer
	}

	if cmp := x.ActiveVer.Compare(y.ActiveVer); cmp > 0 || (cmp == 0 && (!x.Active || y.Active)) {
		out.Active, out.ActiveVer = x.Active, x.ActiveVer
	} else {
		out.Active, out.ActiveVer = y.Active, y.ActiveVer
	}
	return out
}

// UploadFontAsset 将自定义字体二进制上传至不可变路径并回查长度；若远端已存在同哈希且长度匹配则跳过重传。
func (e *Engine) UploadFontAsset(ctx context.Context, font domain.SyncedFont, raw []byte) error {
	if len(raw) == 0 {
		return errors.New("sync: font payload is empty")
	}
	if int64(len(raw)) > MaxFontBytes {
		return fmt.Errorf("sync: font %s exceeds size limit (%d > %d)", font.Filename, len(raw), MaxFontBytes)
	}
	sum := sha256.Sum256(raw)
	actualHash := hex.EncodeToString(sum[:])
	if font.Hash != "" && actualHash != font.Hash {
		return fmt.Errorf("sync: font %s sha256 mismatch", font.Filename)
	}
	targetPath, err := FontAssetPath(actualHash, font.Filename)
	if err != nil {
		return err
	}

	// 若远端已有同内容哈希且长度合法的不可变字体，避免重复上传大文件
	if existing, err := e.client.Stat(ctx, targetPath); err == nil && validateRawBookEntry(existing, int64(len(raw))) == nil {
		return nil
	} else if err != nil && !errors.Is(err, webdav.ErrNotFound) {
		return fmt.Errorf("sync: stat font %s: %w", targetPath, err)
	}

	if err := e.client.EnsureDir(ctx, FontsDir); err != nil {
		return fmt.Errorf("sync: ensure fonts dir: %w", err)
	}
	if err := e.client.EnsureDir(ctx, FontsDir+"/"+actualHash); err != nil {
		return fmt.Errorf("sync: ensure font hash dir: %w", err)
	}
	if _, err := e.client.Put(ctx, targetPath, raw, "application/octet-stream"); err != nil {
		return fmt.Errorf("sync: put font %s: %w", targetPath, err)
	}
	entry, err := e.statWithRetry(ctx, targetPath)
	if err != nil {
		return fmt.Errorf("sync: verify font %s: %w", targetPath, err)
	}
	if err := validateRawBookEntry(entry, int64(len(raw))); err != nil {
		return fmt.Errorf("sync: verify font %s: %w", targetPath, err)
	}
	return nil
}

// DownloadFontAsset 按需从 WebDAV 下载自定义字体文件并强制校验 SHA-256 完整性。
func (e *Engine) DownloadFontAsset(ctx context.Context, font domain.SyncedFont) ([]byte, error) {
	targetPath, err := FontAssetPath(font.Hash, font.Filename)
	if err != nil {
		return nil, err
	}
	raw, _, err := e.client.GetWithLimit(ctx, targetPath, MaxFontBytes)
	if err != nil {
		return nil, fmt.Errorf("sync: download font %s: %w", targetPath, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("sync: downloaded font %s is empty", font.Filename)
	}
	sum := sha256.Sum256(raw)
	actualHash := hex.EncodeToString(sum[:])
	if actualHash != font.Hash {
		return nil, fmt.Errorf("sync: font %s sha256 mismatch (got %s, want %s)", font.Filename, actualHash, font.Hash)
	}
	return raw, nil
}
