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
