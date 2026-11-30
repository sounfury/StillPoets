package domain

import (
	"math"
	"regexp"
	"strings"
	"unicode"
)

// MaxRelativePoemIndentEm 限制单行相对缩进在阅读器/卡片中的最大视觉宽度（em），
// 避免个别 EPUB 极端阶梯缩进（如 10em+）把手机窄屏挤成竖条。
const MaxRelativePoemIndentEm float32 = 6.0

var (
	poemSectionNumberRe = regexp.MustCompile(`^(?:[0-9一二三四五六七八九十百千零〇○IVXLCDMivxlcdm]+|[（(][0-9一二三四五六七八九十百IVXLCDM]+[)）]|第[0-9一二三四五六七八九十百]+[节首章部部分])$`)
	poemDividerLineRe   = regexp.MustCompile(`^[\s*·•・—–\-~～_=＝#＃◇◆○●☆★※§]+$`)
)

func leadingIndentRuneEm(r rune) float32 {
	switch r {
	case '\u3000', '\u2003':
		return 1.0
	case '\t':
		return 2.0
	case '\u2002':
		return 0.5
	case ' ', '\u00a0':
		return 0.45
	default:
		return 0.5
	}
}

// MeasureLeadingIndentEm 计算诗行开头的视觉缩进宽度（单位 em），
// 并返回裁去首尾空白后的可见诗句文本。
func MeasureLeadingIndentEm(line string) (float32, string) {
	trimmedLeft := strings.TrimLeftFunc(line, unicode.IsSpace)
	if trimmedLeft == "" {
		return 0, ""
	}
	lead := line[:len(line)-len(trimmedLeft)]
	body := strings.TrimRightFunc(trimmedLeft, unicode.IsSpace)
	if lead == "" {
		return 0, body
	}
	var ems float32
	for _, r := range lead {
		ems += leadingIndentRuneEm(r)
	}
	return ems, body
}

func isPoemSectionMarker(body string) bool {
	return poemSectionNumberRe.MatchString(body) || poemDividerLineRe.MatchString(body)
}

// PoemCommonIndentEm 计算一首诗中所有常规正文行（至少 2 行）共有的最小前导缩进（em）。
// 许多出版 EPUB 会给整首诗的每一行施加统一的左缩进（例如 text-indent: 4em 或行首 4 个全角空格）
// 以模拟纸书左留白；扣除该公共基线后，既可消除整诗右偏与窄屏孤字折行，又完整保留阶梯诗的相对缩进。
func PoemCommonIndentEm(stanzas []Stanza) float32 {
	minEm := float32(math.MaxFloat32)
	count := 0
	for _, stanza := range stanzas {
		for _, line := range stanza.Lines {
			ems, body := MeasureLeadingIndentEm(line)
			if body == "" || isPoemSectionMarker(body) {
				continue
			}
			count++
			if ems < minEm {
				minEm = ems
			}
		}
	}
	if count < 2 || minEm <= 0 || minEm == float32(math.MaxFloat32) {
		return 0
	}
	return minEm
}

// TrimLeadingIndentEm 从诗行开头剥离不超过 stripEm（em）的前导空白，
// 保留剩余的相对缩进，并裁去行尾空白。
func TrimLeadingIndentEm(line string, stripEm float32) string {
	trimmedRight := strings.TrimRightFunc(line, unicode.IsSpace)
	if stripEm <= 0 || trimmedRight == "" {
		return trimmedRight
	}
	var removed float32
	idx := 0
	for i, r := range trimmedRight {
		if !unicode.IsSpace(r) {
			idx = i
			break
		}
		step := leadingIndentRuneEm(r)
		if removed+step > stripEm+0.02 {
			idx = i
			break
		}
		removed += step
		idx = i + len(string(r))
	}
	return trimmedRight[idx:]
}

// NormalizeStanzaIndents 就地扣除诗节中所有常规正文行共有的统一公共缩进，
// 保留相对阶梯缩进。
func NormalizeStanzaIndents(stanzas []Stanza) {
	baseEm := PoemCommonIndentEm(stanzas)
	if baseEm <= 0 {
		return
	}
	for si := range stanzas {
		for li, line := range stanzas[si].Lines {
			stanzas[si].Lines[li] = TrimLeadingIndentEm(line, baseEm)
		}
	}
}
