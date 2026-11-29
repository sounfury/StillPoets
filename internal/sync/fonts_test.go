package sync

import (
	"reflect"
	"strings"
	"testing"

	"stillpoets/internal/domain"
)

func TestMergeFontsCommutativeAssociativeIdempotent(t *testing.T) {
	hash1 := strings.Repeat("a", 64)
	hash2 := strings.Repeat("b", 64)

	a := []domain.SyncedFont{
		{
			Filename:   "LXGWWenKai.ttf",
			Family:     "LXGWWenKai",
			Hash:       hash1,
			Size:       1024,
			ContentVer: domain.Version{Counter: 2, InstallID: "dev-a"},
			Active:     true,
			ActiveVer:  domain.Version{Counter: 2, InstallID: "dev-a"},
			CreatedAt:  1000,
		},
	}
	b := []domain.SyncedFont{
		{
			Filename:   "LXGWWenKai.ttf",
			Family:     "LXGWWenKai",
			Hash:       hash2,
			Size:       2048,
			ContentVer: domain.Version{Counter: 3, InstallID: "dev-b"},
			Active:     false,
			ActiveVer:  domain.Version{Counter: 4, InstallID: "dev-b"},
			CreatedAt:  1200,
		},
	}
	c := []domain.SyncedFont{
		{
			Filename:   "Song.otf",
			Family:     "Song",
			Hash:       hash1,
			Size:       512,
			ContentVer: domain.Version{Counter: 1, InstallID: "dev-c"},
			Active:     true,
			ActiveVer:  domain.Version{Counter: 1, InstallID: "dev-c"},
			CreatedAt:  900,
		},
	}

	ab := MergeFonts(a, b)
	ba := MergeFonts(b, a)
	if !reflect.DeepEqual(ab, ba) {
		t.Fatalf("MergeFonts not commutative: ab=%+v ba=%+v", ab, ba)
	}
	if len(ab) != 1 || ab[0].Hash != hash2 || ab[0].Active || ab[0].CreatedAt != 1000 {
		t.Fatalf("unexpected merged font: %+v", ab)
	}
	if !reflect.DeepEqual(ab, MergeFonts(ab, ab)) {
		t.Fatalf("MergeFonts not idempotent")
	}

	abc1 := MergeFonts(MergeFonts(a, b), c)
	abc2 := MergeFonts(a, MergeFonts(b, c))
	if !reflect.DeepEqual(abc1, abc2) {
		t.Fatalf("MergeFonts not associative: %+v vs %+v", abc1, abc2)
	}
}

func TestFontAssetPathValidation(t *testing.T) {
	validHash := strings.Repeat("01234567", 8)
	got, err := FontAssetPath(validHash, "LXGWWenKai.ttf")
	if err != nil {
		t.Fatalf("FontAssetPath valid: %v", err)
	}
	if got != "fonts/"+validHash+"/LXGWWenKai.ttf" {
		t.Fatalf("unexpected FontAssetPath: %q", got)
	}
	if _, err := FontAssetPath("bad-hash", "LXGWWenKai.ttf"); err == nil {
		t.Fatalf("expected invalid hash error")
	}
	if _, err := FontAssetPath(validHash, "../evil.ttf"); err == nil {
		t.Fatalf("expected path traversal error")
	}
	if _, err := FontAssetPath(validHash, "notes.txt"); err == nil {
		t.Fatalf("expected unsupported extension error")
	}
}
