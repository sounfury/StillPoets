package theme

import "strings"

// 语义字体栈：针对现代诗阅读与出版物排版区分 5 类字形角色，
// 兼顾 iOS (CoreText cascadeList)、Android (Typeface 通用族回退) 与 Linux (Pango/Fontconfig)。
const (
	// FontBrand 用于顶部品牌字标「StillPoets」与平板左侧「S」徽标（经典出版衬线）。
	FontBrand = "Baskerville, Georgia, Palatino, Songti SC, Noto Serif CJK SC, PingFang SC, serif"

	// FontSerif 用于诗句正文、书封书名、区块标题与统计主数字。
	// 避免将日文字体（如 Hiragino Mincho ProN）、残缺旧字库（STSong）或纯拉丁字体置于简中字体之前，
	// 杜绝同一诗行内部分汉字命中细明体、其余简中字回退黑体导致的笔画粗细不一。
	// - macOS / 已安装宋体的环境：优先使用全字集 Songti SC / Noto Serif CJK SC
	// - iOS / Android 默认环境：统一回退至全字集多字重系统字体（PingFang SC / system-ui），字重 300–600 笔画完全一致
	FontSerif = "Songti SC, Noto Serif CJK SC, Source Han Serif SC, PingFang SC, system-ui, sans-serif"

	// FontNote 用于诗人署名、副标题、题记、落款与书籍出处。
	FontNote = "Kaiti SC, Songti SC, Noto Serif CJK SC, Source Han Serif SC, PingFang SC, system-ui, sans-serif"

	// FontSans 用于导航、Tab、筛选胶囊、按钮与设置说明（清晰克制的界面无衬线）。
	FontSans = "system-ui, PingFang SC, Noto Sans CJK SC, DejaVu Sans, sans-serif"

	// FontMono 用于页码计数、进度百分比、角落微标与注释序号（等宽版次细标）。
	FontMono = "SF Mono, Menlo, Noto Sans Mono CJK SC, DejaVu Sans Mono, monospace"
)

// PoetryFont 返回诗歌与摘录正文的字体栈；若用户已选择自定义导入字体则优先使用，并回退至文学衬线体。
func PoetryFont(userFamily string) string {
	f := strings.TrimSpace(userFamily)
	if f == "" {
		return FontSerif
	}
	return f + ", " + FontSerif
}
