package theme

import (
	"slices"
	"strings"
	"testing"
)

func TestResolveFollowSystemDark(t *testing.T) {
	cases := []struct {
		name             string
		preferred        PresetID
		followSystemDark bool
		systemDark       bool
		wantID           PresetID
	}{
		{"light keeps artbook", PresetArtbook, true, false, PresetArtbook},
		{"dark switches artbook", PresetArtbook, true, true, PresetDarkMinimal},
		{"dark switches editorial", PresetEditorial, true, true, PresetDarkMinimal},
		{"follow disabled keeps editorial", PresetEditorial, false, true, PresetEditorial},
		{"manual dark stays dark in light", PresetDarkMinimal, false, false, PresetDarkMinimal},
		{"empty preset in dark falls back to dark", "", true, true, PresetDarkMinimal},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Resolve(tc.preferred, tc.followSystemDark, tc.systemDark); got.ID != tc.wantID {
				t.Fatalf("Resolve(%q, follow=%v, dark=%v) = %q, want %q",
					tc.preferred, tc.followSystemDark, tc.systemDark, got.ID, tc.wantID)
			}
		})
	}
}

func TestPoetryFontAndDefaultStacks(t *testing.T) {
	if got := PoetryFont(""); got != FontSerif {
		t.Fatalf("PoetryFont empty = %q, want %q", got, FontSerif)
	}
	if got := PoetryFont("LXGW WenKai"); got != "LXGW WenKai, "+FontSerif {
		t.Fatalf("PoetryFont custom = %q", got)
	}
	splitStack := func(stack string) []string {
		parts := strings.Split(stack, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	}
	serifStack, noteStack := splitStack(FontSerif), splitStack(FontNote)
	for _, bad := range []string{"Hiragino Mincho ProN", "STSong", "STKaiti"} {
		if slices.Contains(serifStack, bad) || slices.Contains(noteStack, bad) {
			t.Fatalf("default font stack should not include %q (causes uneven CJK glyph weights)", bad)
		}
	}
}

func TestUIThemeAccentStatesStayInPaletteHue(t *testing.T) {
	// 画册风与暗夜极简均为暖赤陶主色（R > B），按压/悬停/聚焦/选区色不得泄漏 MyGo 默认蓝色（B > R）。
	for _, pal := range []Palette{Artbook(), DarkMinimal()} {
		ut := pal.UITheme()
		for name, col := range map[string]struct{ r, b uint8 }{
			"Accent":        {ut.Accent.R, ut.Accent.B},
			"AccentHover":   {ut.AccentHover.R, ut.AccentHover.B},
			"AccentPressed": {ut.AccentPressed.R, ut.AccentPressed.B},
			"Focus":         {ut.Focus.R, ut.Focus.B},
			"Selection":     {ut.Selection.R, ut.Selection.B},
		} {
			if col.r <= col.b {
				t.Fatalf("theme %q %s leaked blue hue: R=%d B=%d", pal.ID, name, col.r, col.b)
			}
		}
	}
}
