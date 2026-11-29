package storage

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"

	"stillpoets/internal/domain"
)

const syncedFontColumns = `filename, family, hash, size, content_ver_c, content_ver_i,
	active, active_ver_c, active_ver_i, created_at`

func decodeSyncedFont(r row) (domain.SyncedFont, error) {
	return domain.SyncedFont{
		Filename:   r.text(0),
		Family:     r.text(1),
		Hash:       r.text(2),
		Size:       r.integer(3),
		ContentVer: r.version(4),
		Active:     r.flag(6),
		ActiveVer:  r.version(7),
		CreatedAt:  r.integer(9),
	}, nil
}

func putSyncedFont(f domain.SyncedFont) sqlite.Statement {
	return stmt(`INSERT INTO synced_fonts (`+syncedFontColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(filename) DO UPDATE SET family = excluded.family, hash = excluded.hash, size = excluded.size,
		content_ver_c = excluded.content_ver_c, content_ver_i = excluded.content_ver_i,
		active = excluded.active, active_ver_c = excluded.active_ver_c, active_ver_i = excluded.active_ver_i`,
		f.Filename, f.Family, f.Hash, f.Size, f.ContentVer.Counter, f.ContentVer.InstallID,
		f.Active, f.ActiveVer.Counter, f.ActiveVer.InstallID, f.CreatedAt)
}

// UpsertSyncedFont 记录一条已上传校验通过的云端自定义字体元数据并推进 Lamport 版本。
func (s *Store) UpsertSyncedFont(ctx context.Context, filename, family, hash string, size int64) (domain.SyncedFont, error) {
	if !domain.IsValidFontFilename(filename) {
		return domain.SyncedFont{}, errors.New("storage: invalid font filename")
	}
	if !domain.IsHexSHA256(hash) {
		return domain.SyncedFont{}, errors.New("storage: invalid font sha256")
	}
	var out domain.SyncedFont
	err := s.mutate(ctx, func(v domain.Version, now int64) ([]sqlite.Statement, error) {
		existing, err := s.getSyncedFontLocked(ctx, filename)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		createdAt := existing.CreatedAt
		if createdAt == 0 {
			createdAt = now
		}
		fam := strings.TrimSpace(family)
		if fam == "" {
			fam = strings.TrimSuffix(filename, filepath.Ext(filename))
		}
		out = domain.SyncedFont{
			Filename:   filename,
			Family:     fam,
			Hash:       hash,
			Size:       size,
			ContentVer: v,
			Active:     true,
			ActiveVer:  v,
			CreatedAt:  createdAt,
		}
		return []sqlite.Statement{putSyncedFont(out)}, nil
	})
	if err != nil {
		return domain.SyncedFont{}, err
	}
	return out, nil
}

// MarkSyncedFontInactive 将指定字体标记为已删除（active=0），同步后其他端不再展示该云端字体。
func (s *Store) MarkSyncedFontInactive(ctx context.Context, filename string) error {
	return s.mutate(ctx, func(v domain.Version, _ int64) ([]sqlite.Statement, error) {
		existing, err := s.getSyncedFontLocked(ctx, filename)
		if errors.Is(err, ErrNotFound) || (err == nil && !existing.Active) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		existing.Active = false
		existing.ActiveVer = v
		return []sqlite.Statement{putSyncedFont(existing)}, nil
	})
}

func (s *Store) getSyncedFontLocked(ctx context.Context, filename string) (domain.SyncedFont, error) {
	r, err := s.firstRow(ctx, `SELECT `+syncedFontColumns+` FROM synced_fonts WHERE filename = ?`, filename)
	if err != nil {
		return domain.SyncedFont{}, err
	}
	return decodeSyncedFont(r)
}

// GetSyncedFont 按文件名查询同步字体元数据。
func (s *Store) GetSyncedFont(ctx context.Context, filename string) (domain.SyncedFont, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getSyncedFontLocked(ctx, filename)
}

// ListActiveSyncedFonts 列出当前所有活跃（未删除）的同步字体元数据。
func (s *Store) ListActiveSyncedFonts(ctx context.Context) ([]domain.SyncedFont, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return selectRows(ctx, s, decodeSyncedFont,
		`SELECT `+syncedFontColumns+` FROM synced_fonts WHERE active = 1 ORDER BY LOWER(family), filename`)
}

// ListAllSyncedFonts 列出全部同步字体记录（含墓碑），用于同步对比与测试。
func (s *Store) ListAllSyncedFonts(ctx context.Context) ([]domain.SyncedFont, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return selectRows(ctx, s, decodeSyncedFont,
		`SELECT `+syncedFontColumns+` FROM synced_fonts ORDER BY filename`)
}
