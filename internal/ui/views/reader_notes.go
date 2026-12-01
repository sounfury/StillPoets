package views

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/domain"
	"stillpoets/internal/ui/components"
	"stillpoets/internal/ui/theme"
)

var inlineNoteRefPattern = regexp.MustCompile(`\[[0-9]+\]|［[0-9]+］|【[0-9]+】|[①-⑳㉑-㉟㊱-㊿⁰¹²³⁴⁵⁶⁷⁸⁹]+`)

type poemNoteSegment struct {
	text    string
	noteIdx int
	isNote  bool
}

type inlineNoteTextConfig struct {
	keyPrefix   string
	text        string
	poem        domain.Poem
	font        string
	fontSize    float32
	fontWeight  int
	lineHeight  float32
	textColor   ui.Color
	italic      bool
	interactive bool
}

func normalizeNoteMarkerKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	s = strings.TrimPrefix(s, "［")
	s = strings.TrimSuffix(s, "］")
	s = strings.TrimPrefix(s, "【")
	s = strings.TrimSuffix(s, "】")
	s = strings.TrimSpace(s)
	if num, ok := circledOrSuperscriptNumber(s); ok {
		return strconv.Itoa(num)
	}
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return strconv.Itoa(n)
	}
	return s
}

func circledOrSuperscriptNumber(s string) (int, bool) {
	runes := []rune(s)
	if len(runes) == 1 {
		r := runes[0]
		switch {
		case r >= '①' && r <= '⑳':
			return int(r-'①') + 1, true
		case r >= '㉑' && r <= '㉟':
			return int(r-'㉑') + 21, true
		case r >= '㊱' && r <= '㊿':
			return int(r-'㊱') + 36, true
		}
	}
	var digits strings.Builder
	for _, r := range runes {
		d, ok := superscriptDigit(r)
		if !ok {
			return 0, false
		}
		digits.WriteByte(d)
	}
	if digits.Len() == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(digits.String())
	return n, err == nil && n > 0
}

func superscriptDigit(r rune) (byte, bool) {
	switch r {
	case '⁰':
		return '0', true
	case '¹':
		return '1', true
	case '²':
		return '2', true
	case '³':
		return '3', true
	case '⁴':
		return '4', true
	case '⁵':
		return '5', true
	case '⁶':
		return '6', true
	case '⁷':
		return '7', true
	case '⁸':
		return '8', true
	case '⁹':
		return '9', true
	default:
		return 0, false
	}
}

func matchPoemNoteIndex(notes []domain.Note, marker string) int {
	if len(notes) == 0 {
		return -1
	}
	trimmed := strings.TrimSpace(marker)
	for i, note := range notes {
		if strings.TrimSpace(note.Label) == trimmed {
			return i
		}
	}
	key := normalizeNoteMarkerKey(trimmed)
	if key == "" {
		return -1
	}
	for i, note := range notes {
		if normalizeNoteMarkerKey(note.Label) == key {
			return i
		}
	}
	if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= len(notes) {
		if strings.TrimSpace(notes[n-1].Label) == "" {
			return n - 1
		}
	}
	return -1
}

func splitTextNoteSegments(text string, notes []domain.Note) ([]poemNoteSegment, bool) {
	if len(notes) == 0 || text == "" {
		return nil, false
	}
	locs := inlineNoteRefPattern.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return nil, false
	}
	var segs []poemNoteSegment
	pos := 0
	matchedAny := false
	for _, loc := range locs {
		marker := text[loc[0]:loc[1]]
		noteIdx := matchPoemNoteIndex(notes, marker)
		if noteIdx < 0 {
			continue
		}
		if loc[0] > pos {
			segs = append(segs, poemNoteSegment{text: text[pos:loc[0]]})
		}
		segs = append(segs, poemNoteSegment{text: marker, noteIdx: noteIdx, isNote: true})
		pos = loc[1]
		matchedAny = true
	}
	if !matchedAny {
		return nil, false
	}
	if pos < len(text) {
		segs = append(segs, poemNoteSegment{text: text[pos:]})
	}
	return segs, true
}

func textWithoutPoemNoteRefs(text string, notes []domain.Note) string {
	segs, ok := splitTextNoteSegments(text, notes)
	if !ok {
		return text
	}
	var plain strings.Builder
	for _, seg := range segs {
		if !seg.isNote {
			plain.WriteString(seg.text)
		}
	}
	return plain.String()
}

func formatPoemNoteLabel(note domain.Note, idx int) string {
	label := strings.TrimSpace(note.Label)
	if label != "" {
		return label
	}
	return fmt.Sprintf("注 %d", idx+1)
}

func (a *AppUI) openPoemNoteModal(poem domain.Poem, noteIdx int) {
	if len(poem.Notes) == 0 {
		return
	}
	if noteIdx < 0 || noteIdx >= len(poem.Notes) {
		noteIdx = 0
	}
	a.poemCtxTarget = nil
	a.activeNotePoem = poem
	a.activeNoteIdx = noteIdx
	a.showNoteModal = true
}

func (a *AppUI) renderTextWithInlineNotes(c *ui.Context, pal theme.Palette, cfg inlineNoteTextConfig) {
	segs, ok := splitTextNoteSegments(cfg.text, cfg.poem.Notes)
	if !cfg.interactive || !ok {
		t := ui.Text(c, cfg.text).
			Font(cfg.font).
			FontSize(cfg.fontSize).
			FontWeight(cfg.fontWeight).
			LineHeight(cfg.lineHeight).
			TextColor(cfg.textColor)
		if cfg.italic {
			t.Italic()
		}
		return
	}

	rt := ui.RichText(c.Key(cfg.keyPrefix + "-rt")).
		Font(cfg.font).
		FontSize(cfg.fontSize).
		FontWeight(cfg.fontWeight).
		LineHeight(cfg.lineHeight).
		TextColor(cfg.textColor)
	if cfg.italic {
		rt.Italic()
	}
	refSize := max(float32(11.5), cfg.fontSize*0.76)
	rt.Children(func() {
		for si, seg := range segs {
			if !seg.isNote {
				ui.Text(c, seg.text)
				continue
			}
			noteIdx := seg.noteIdx
			link := ui.Link(c.Key(fmt.Sprintf("%s-n-%d", cfg.keyPrefix, si)), seg.text, "").
				Font(theme.FontMono).
				FontSize(refSize).
				FontWeight(600).
				TextColor(pal.Accent).
				Background(pal.HighlightBg).
				Label("查看批注 " + seg.text)
			if link.Clicked() {
				a.openPoemNoteModal(cfg.poem, noteIdx)
			}
		}
	})
}

func (a *AppUI) renderPoemNoteModal(c *ui.Context, pal theme.Palette) {
	components.AnimatedDialog(c, &a.showNoteModal, pal, components.DialogOptions{
		Key:       "poem-note-dialog",
		MaxWidth:  390,
		MaxHeight: 440,
	}, func() {
		notes := a.activeNotePoem.Notes
		if len(notes) == 0 {
			a.showNoteModal = false
			return
		}
		idx := max(0, min(a.activeNoteIdx, len(notes)-1))
		a.activeNoteIdx = idx
		note := notes[idx]
		label := formatPoemNoteLabel(note, idx)

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Padding(2, 8).Radius(999).Background(pal.HighlightBg).Border(1, pal.Accent.Alpha(0.35)).Children(func() {
				ui.Text(c, label).Font(theme.FontMono).FontSize(11).Bold().TextColor(pal.Accent)
			})
			ui.Text(c, "诗中批注").Font(theme.FontSerif).FontSize(16).Bold().TextColor(pal.TextPrimary).Grow(1)
			if len(notes) > 1 {
				ui.Textf(c, "%d / %d", idx+1, len(notes)).
					Font(theme.FontMono).FontFeatures("tnum").FontSize(11).TextColor(pal.TextMuted)
			}
			closeBtn := ui.Box(c.Key("note-modal-close")).Label("关闭批注").Padding(4).Cursor(ui.CursorPointer)
			theme.ApplyPressScale(closeBtn, 0.90)
			closeBtn.Children(func() {
				ui.Icon(c, components.IconClose).Width(16).Height(16).TextColor(pal.TextMuted)
			})
			if closeBtn.Clicked() {
				a.showNoteModal = false
			}
		})

		if title := strings.TrimSpace(a.activeNotePoem.Title); title != "" {
			ui.Text(c, "《"+title+"》").Font(theme.FontNote).FontSize(12).TextColor(pal.TextMuted).MaxLines(1)
		}

		ui.Scroll(c.Key("note-modal-scroll")).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(4, 2).Children(func() {
				ui.Text(c, note.Body).
					Font(theme.FontSans).
					FontSize(14.5).
					LineHeight(1.75).
					TextColor(pal.TextPrimary)
			})
		})

		if len(notes) > 1 {
			ui.Divider(c)
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				prevBtn := ui.Button(c, "← 上一条").Disabled(idx == 0)
				if idx > 0 && prevBtn.Clicked() {
					a.activeNoteIdx = idx - 1
				}
				ui.Spacer(c)
				nextBtn := ui.Button(c, "下一条 →").Disabled(idx+1 >= len(notes))
				if idx+1 < len(notes) && nextBtn.Clicked() {
					a.activeNoteIdx = idx + 1
				}
			})
		}
	})
}
