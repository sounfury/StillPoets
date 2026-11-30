package sharecard

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/domain"
	"stillpoets/internal/ui/theme"
)

func renderPoemHeader(c *ui.Context, data CardData, pal CardPalette, poetryFont string) {
	ui.Column(c.Key("sc-poem-header")).FillWidth().Gap(6).Children(func() {
		title := strings.TrimSpace(data.PoemTitle)
		if title == "" {
			title = "无题"
		}
		ui.Text(c, title).
			Font(poetryFont).FontSize(20).Bold().LineHeight(1.38).TextColor(pal.TextPrimary)

		if sub := strings.TrimSpace(data.PoemSubtitle); sub != "" {
			ui.Text(c, sub).
				Font(theme.FontNote).FontSize(12.5).LineHeight(1.5).TextColor(pal.TextSecondary)
		}

		meta := []string{}
		if a := strings.TrimSpace(data.Author); a != "" {
			meta = append(meta, a)
		}
		if sec := strings.TrimSpace(data.PoemSection); sec != "" {
			meta = append(meta, sec)
		}
		if len(meta) > 0 {
			ui.Text(c, strings.Join(meta, " · ")).
				Font(theme.FontNote).FontSize(12).TextColor(pal.TextMuted)
		}
	})
}

type shareCardVerseStyle struct {
	pal        CardPalette
	poetryFont string
	weight     int
	baseEm     float32
}

func renderPoemVerses(c *ui.Context, data CardData, pal CardPalette, poetryFont string, weight int) {
	// 完整诗节正文（同样扣除整诗公共基线缩进，避免旧诗集统一左偏与孤字折行）
	style := shareCardVerseStyle{
		pal:        pal,
		poetryFont: poetryFont,
		weight:     weight,
		baseEm:     domain.PoemCommonIndentEm(data.Stanzas),
	}
	ui.Column(c.Key("sc-poem-stanzas")).FillWidth().Gap(14).Padding(4, 0, 2, 0).Children(func() {
		if len(data.Stanzas) == 0 && strings.TrimSpace(data.QuoteText) != "" {
			ui.Text(c, strings.TrimSpace(data.QuoteText)).
				Font(poetryFont).FontSize(15.5).FontWeight(weight).LineHeight(1.85).TextColor(pal.TextPrimary)
			return
		}
		for si, stanza := range data.Stanzas {
			renderShareCardStanza(c, si, stanza.Lines, style)
		}
	})
}

func renderShareCardStanza(c *ui.Context, si int, rawLines []string, style shareCardVerseStyle) {
	type cardLine struct {
		body  string
		relEm float32
	}
	lines := make([]cardLine, 0, len(rawLines))
	hasIndent := false
	for _, raw := range rawLines {
		rawEm, body := domain.MeasureLeadingIndentEm(raw)
		if body == "" {
			continue
		}
		relEm := min(domain.MaxRelativePoemIndentEm, max(float32(0), rawEm-style.baseEm))
		if relEm > 0 {
			hasIndent = true
		}
		lines = append(lines, cardLine{body: body, relEm: relEm})
	}
	if len(lines) == 0 {
		return
	}
	if !hasIndent {
		plain := make([]string, len(lines))
		for i, l := range lines {
			plain[i] = l.body
		}
		ui.Text(c.Key(fmt.Sprintf("sc-stanza-%d", si)), strings.Join(plain, "\n")).
			Font(style.poetryFont).FontSize(15.2).FontWeight(style.weight).LineHeight(1.86).TextColor(style.pal.TextPrimary)
		return
	}
	ui.Column(c.Key(fmt.Sprintf("sc-stanza-%d", si))).FillWidth().Gap(2).Children(func() {
		for li, l := range lines {
			box := ui.Box(c.Key(fmt.Sprintf("sc-stanza-%d-%d", si, li))).FillWidth()
			if l.relEm > 0 {
				box.Padding(0, 0, 0, l.relEm*15.2)
			}
			box.Children(func() {
				ui.Text(c, l.body).
					Font(style.poetryFont).FontSize(15.2).FontWeight(style.weight).LineHeight(1.86).TextColor(style.pal.TextPrimary)
			})
		}
	})
}

func renderPoemColophon(c *ui.Context, data CardData, pal CardPalette) {
	// 落款与原书出处
	colophon := strings.TrimSpace(data.Colophon)
	bookTitle := strings.TrimSpace(data.BookTitle)
	if bookTitle == "" {
		bookTitle = strings.TrimSpace(data.SourceBook)
	}
	if colophon != "" || bookTitle != "" {
		ui.Column(c.Key("sc-poem-tail")).FillWidth().Gap(4).Padding(6, 0, 0, 0).AlignItems(ui.End).Children(func() {
			if colophon != "" {
				ui.Text(c, colophon).Font(theme.FontNote).FontSize(11).Italic().TextColor(pal.TextMuted)
			}
			if bookTitle != "" {
				ui.Text(c, "选自《"+bookTitle+"》").Font(theme.FontNote).FontSize(11).TextColor(pal.TextSecondary)
			}
		})
	}
}
