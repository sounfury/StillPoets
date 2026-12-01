package views

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/app"
	"stillpoets/internal/domain"
	"stillpoets/internal/storage"
	"stillpoets/internal/ui/sharecard"
)

func setupLongPressTestApp(t *testing.T) (*app.Service, *AppUI, domain.Book, *domain.SPBook) {
	t.Helper()
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	sp := &domain.SPBook{
		SchemaVersion: 1,
		BookID:        "book-ctx-1",
		Title:         "长按交互测试诗集",
		Author:        "测试诗人",
		SourceFormat:  "epub",
		Poems: []domain.Poem{
			{
				ID:         "poem-short",
				BookID:     "book-ctx-1",
				OrderIndex: 0,
				Kind:       domain.EntryKindPoem,
				Title:      "分节短诗",
				Author:     "测试诗人",
				Stanzas: []domain.Stanza{
					{Lines: []string{"第一段第一句秋风起", "第一段第二句落叶黄"}},
					{Lines: []string{"第二段第一句灯火明", "第二段第二句归舟晚"}},
				},
			},
			{
				ID:         "poem-long",
				BookID:     "book-ctx-1",
				OrderIndex: 1,
				Kind:       domain.EntryKindPoem,
				Title:      "不分节长诗",
				Author:     "测试诗人",
				Stanzas: []domain.Stanza{
					{Lines: []string{
						"长诗第零一行海面微澜",
						"长诗第零二行鸥鸟低飞",
						"长诗第零三行远帆如豆",
						"长诗第零四行云影徘徊",
						"长诗第零五行灯塔初亮",
						"长诗第零六行潮声渐起",
						"长诗第零七行晚风轻拂",
						"长诗第零八行石阶生凉",
						"长诗第零九行归人停步",
						"长诗第十零行夜色温柔",
					}},
				},
			},
		},
	}
	book := domain.Book{
		ID:          "book-ctx-1",
		Title:       "长按交互测试诗集",
		Author:      "测试诗人",
		ContentHash: "hash-ctx-1",
		RawFilename: "ctx.epub",
		PoemCount:   2,
	}
	if err := svc.Store().UpsertImportedBook(ctx, book, sp); err != nil {
		t.Fatalf("UpsertImportedBook: %v", err)
	}

	appUI := NewAppUI(svc, nil, nil)
	appUI.openBook(book.ID, "poem-short", nil, true)
	appUI.reloadSync(ctx)
	return svc, appUI, book, sp
}

func longPressText(t *testing.T, tester *ui.Tester, text string) ui.Rect {
	t.Helper()
	rect, ok := tester.Find(text)
	if !ok {
		t.Fatalf("text %q not found on screen; visible=%v", text, tester.Texts())
	}
	cx := rect.X + rect.W/2
	cy := rect.Y + rect.H/2
	tester.FingerDown(cx, cy)
	tester.Advance(650 * time.Millisecond)
	tester.FingerUp(cx, cy)
	tester.Frame()
	return rect
}

func dragHandleToText(t *testing.T, tester *ui.Tester, handleLabel, targetText string) {
	t.Helper()
	info, ok := tester.Access(handleLabel)
	if !ok {
		t.Fatalf("selection handle %q not found in accessibility tree", handleLabel)
	}
	targetRect, ok := tester.Find(targetText)
	if !ok {
		t.Fatalf("target line %q not found", targetText)
	}
	startX := info.Bounds.X + info.Bounds.W*0.5
	startY := info.Bounds.Y + info.Bounds.H*0.5
	endX := startX
	endY := targetRect.Y + targetRect.H*0.5

	tester.FingerDown(startX, startY)
	tester.Frame()
	const steps = 8
	for i := 1; i <= steps; i++ {
		f := float32(i) / float32(steps)
		tester.FingerMove(startX+(endX-startX)*f, startY+(endY-startY)*f)
		tester.Frame()
	}
	tester.FingerUp(endX, endY)
	tester.Frame()
}

func TestReaderLongPressDragHandlesCrossStanzaFlow(t *testing.T) {
	svc, appUI, book, _ := setupLongPressTestApp(t)

	var (
		copyMu     sync.Mutex
		copiedText string
	)
	appUI.SetCopyTextFunc(func(s string) {
		copyMu.Lock()
		copiedText = s
		copyMu.Unlock()
	})

	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()

	// 1. 触屏长按第 1 行 -> 选中第 1 行并展示起止手柄与全功能悬浮菜单
	longPressText(t, tester, "第一段第一句秋风起")
	if appUI.poemCtxTarget == nil {
		t.Fatalf("expected long press inside swipe pager + scroll to open poem selection")
	}
	if appUI.poemCtxTarget.lineStart != 1 || appUI.poemCtxTarget.lineEnd != 1 {
		t.Fatalf("expected initial selection 1..1, got %+v", appUI.poemCtxTarget)
	}
	for _, label := range []string{"已选 1 行", "选本节", "全选", "勾选", "复制", "留散页", "设为金句", "分享"} {
		if !tester.HasText(label) {
			t.Fatalf("expected popover text %q to be visible, got texts=%v", label, tester.Texts())
		}
	}
	// 1.5 验证起止手柄远离屏幕左右边缘（>= 70dp），彻底避免触发系统边缘返回手势
	for _, hLabel := range []string{"选区起点手柄", "选区终点手柄"} {
		hInfo, ok := tester.Access(hLabel)
		if !ok {
			t.Fatalf("expected handle %q in accessibility tree", hLabel)
		}
		hcx := hInfo.Bounds.X + hInfo.Bounds.W*0.5
		if hcx < 70 || hcx > 390-70 {
			t.Fatalf("handle %q center X=%.1f too close to screen edge (screenW=390)", hLabel, hcx)
		}
	}

	// 2. 拖动终点水滴手柄跨越段落至第 3 行 -> 选区无缝扩至 1..3，松手后菜单自动回到 3 行状态
	dragHandleToText(t, tester, "选区终点手柄", "第二段第一句灯火明")
	if appUI.poemCtxTarget == nil {
		t.Fatalf("selection should stay open while and after dragging handle")
	}
	if appUI.poemCtxTarget.lineStart != 1 || appUI.poemCtxTarget.lineEnd != 3 {
		t.Fatalf("expected dragged cross-stanza selection 1..3, got %+v", appUI.poemCtxTarget)
	}
	if !tester.HasText("已选 3 行") {
		t.Fatalf("expected updated count label 已选 3 行, got texts=%v", tester.Texts())
	}

	// 3. 点击「复制」-> 写入跨段 3 行并关闭气泡
	if err := tester.Click("复制"); err != nil {
		t.Fatalf("click 复制: %v", err)
	}
	tester.Frame()
	wantThreeLines := "第一段第一句秋风起\n第一段第二句落叶黄\n第二段第一句灯火明"
	copyMu.Lock()
	gotCopied := copiedText
	copyMu.Unlock()
	if gotCopied != wantThreeLines {
		t.Fatalf("copyTextFn got %q, want %q", gotCopied, wantThreeLines)
	}
	if got := tester.Clipboard(); got != wantThreeLines {
		t.Fatalf("ui clipboard got %q, want %q", got, wantThreeLines)
	}
	if appUI.poemCtxTarget != nil {
		t.Fatalf("expected popover to dismiss after copy")
	}

	// 4. 长按第 3 行 -> 点击「选本节」扩至 3..4 -> 点击「设为金句」直接生效
	longPressText(t, tester, "第二段第一句灯火明")
	if err := tester.Click("选本节"); err != nil {
		t.Fatalf("click 选本节: %v", err)
	}
	tester.Frame()
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 3 || appUI.poemCtxTarget.lineEnd != 4 {
		t.Fatalf("expected stanza expansion 3..4, got %+v", appUI.poemCtxTarget)
	}
	if err := tester.Click("设为金句"); err != nil {
		t.Fatalf("click 设为金句: %v", err)
	}
	tester.Frame()

	wantStanza2 := "第二段第一句灯火明\n第二段第二句归舟晚"
	deadline := time.Now().Add(3 * time.Second)
	var favMatched bool
	for time.Now().Before(deadline) {
		favs, err := svc.ListFavorites(t.Context(), book.ID)
		if err == nil && len(favs) == 1 && favs[0].Excerpt == wantStanza2 && favs[0].HighlightLines == "3-4" && favs[0].IsCustomQuote {
			favMatched = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !favMatched {
		t.Fatalf("expected stanza 3..4 saved as widget custom excerpt")
	}

	// 5. 长按第 1 行 -> 点「选本节」-> 点「留散页」写入诗歌节选散页
	longPressText(t, tester, "第一段第二句落叶黄")
	if err := tester.Click("选本节"); err != nil {
		t.Fatalf("click 选本节: %v", err)
	}
	tester.Frame()
	if err := tester.Click("留散页"); err != nil {
		t.Fatalf("click 留散页: %v", err)
	}
	tester.Frame()

	wantStanza1 := "第一段第一句秋风起\n第一段第二句落叶黄"
	deadline = time.Now().Add(3 * time.Second)
	var savedQuotes []storage.QuoteView
	for time.Now().Before(deadline) {
		qs, err := svc.ListQuotes(t.Context(), storage.QuoteFilter{})
		if err == nil && len(qs) > 0 {
			savedQuotes = qs
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(savedQuotes) != 1 || savedQuotes[0].Quote.Content != wantStanza1 || savedQuotes[0].Quote.HighlightLines != "1-2" {
		t.Fatalf("expected stanza saved as excerpt quote, got %+v", savedQuotes)
	}

	// 6. 长按第 2 行 -> 点击「全选」-> 点击「分享」直达卡片弹窗
	longPressText(t, tester, "第一段第二句落叶黄")
	if err := tester.Click("全选"); err != nil {
		t.Fatalf("click 全选: %v", err)
	}
	tester.Frame()
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 1 || appUI.poemCtxTarget.lineEnd != 4 {
		t.Fatalf("expected select all 1..4, got %+v", appUI.poemCtxTarget)
	}
	if err := tester.Click("分享"); err != nil {
		t.Fatalf("click 分享: %v", err)
	}
	tester.Frame()
	wantAll := wantStanza1 + "\n" + wantStanza2
	if !appUI.showShareCardModal || appUI.shareCardData.Kind != sharecard.KindQuote || appUI.shareCardData.QuoteText != wantAll {
		t.Fatalf("unexpected share card modal state: open=%v kind=%v text=%q", appUI.showShareCardModal, appUI.shareCardData.Kind, appUI.shareCardData.QuoteText)
	}
	appUI.showShareCardModal = false
	tester.Frame()

	// 7. 点按未选中诗行文字即可一键扩选，点短诗行右侧纸面空白或关闭按钮可关闭选区
	longPressText(t, tester, "第一段第一句秋风起")
	if err := tester.Click("第二段第一句灯火明"); err != nil {
		t.Fatalf("tap line 3 to extend selection: %v", err)
	}
	tester.Frame()
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 1 || appUI.poemCtxTarget.lineEnd != 3 {
		t.Fatalf("expected tap-to-extend selection 1..3, got %+v", appUI.poemCtxTarget)
	}
	// 点短诗行右侧纸面空白 -> 取消选区
	line1Rect, ok := tester.Find("第一段第一句秋风起")
	if !ok {
		t.Fatalf("line 1 not found")
	}
	tester.ClickAt(360, line1Rect.Y+line1Rect.H/2)
	tester.Frame()
	if appUI.poemCtxTarget != nil {
		t.Fatalf("expected clicking paper whitespace to dismiss selection")
	}

	// 8. 桌面右键兼容 + 菜单关闭按钮 + 点击气泡外关闭 + Esc 关闭
	rect, ok := tester.Find("第一段第一句秋风起")
	if !ok {
		t.Fatalf("line 1 not found")
	}
	tester.RightClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tester.Frame()
	if appUI.poemCtxTarget == nil {
		t.Fatalf("expected right click to open popover")
	}
	closeInfo, ok := tester.Access("关闭选区")
	if !ok {
		t.Fatalf("expected 关闭选区 button in popover")
	}
	tester.ClickAt(closeInfo.Bounds.X+closeInfo.Bounds.W/2, closeInfo.Bounds.Y+closeInfo.Bounds.H/2)
	tester.Frame()
	if appUI.poemCtxTarget != nil {
		t.Fatalf("expected 关闭选区 button to dismiss selection")
	}

	tester.RightClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tester.Frame()
	if appUI.poemCtxTarget == nil {
		t.Fatalf("expected right click to reopen popover")
	}
	tester.ClickAt(20, 760)
	tester.Frame()
	if appUI.poemCtxTarget != nil {
		t.Fatalf("expected outside click to dismiss popover")
	}

	tester.RightClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tester.Frame()
	if appUI.poemCtxTarget == nil {
		t.Fatalf("expected right click to reopen popover")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if appUI.poemCtxTarget != nil {
		t.Fatalf("expected Escape to dismiss popover")
	}
}

func TestReaderLongPoemHandleDragBothDirectionsAndFlip(t *testing.T) {
	_, appUI, book, _ := setupLongPressTestApp(t)
	appUI.openBook(book.ID, "poem-long", nil, true)
	appUI.reloadSync(t.Context())

	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()

	// 1. 不分节长诗长按第 5 行 -> 选中第 5 行
	longPressText(t, tester, "长诗第零五行灯塔初亮")
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 5 || appUI.poemCtxTarget.lineEnd != 5 {
		t.Fatalf("expected initial selection 5..5, got %+v", appUI.poemCtxTarget)
	}

	// 2. 向下拖动终点手柄至第 8 行 -> 选区变为 5..8
	dragHandleToText(t, tester, "选区终点手柄", "长诗第零八行石阶生凉")
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 5 || appUI.poemCtxTarget.lineEnd != 8 {
		t.Fatalf("expected expanded selection 5..8, got %+v", appUI.poemCtxTarget)
	}

	// 3. 向上拖动起点手柄至第 3 行 -> 选区变为 3..8
	dragHandleToText(t, tester, "选区起点手柄", "长诗第零三行远帆如豆")
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 3 || appUI.poemCtxTarget.lineEnd != 8 {
		t.Fatalf("expected upward expanded selection 3..8, got %+v", appUI.poemCtxTarget)
	}

	// 4. 反向越过另一端：把终点手柄向上拖过第 3 行到第 2 行 -> 自动翻转为 2..3
	dragHandleToText(t, tester, "选区终点手柄", "长诗第零二行鸥鸟低飞")
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 2 || appUI.poemCtxTarget.lineEnd != 3 {
		t.Fatalf("expected flipped selection 2..3, got %+v", appUI.poemCtxTarget)
	}

	if err := tester.Click("复制"); err != nil {
		t.Fatalf("click 复制 on dragged multi-line selection: %v", err)
	}
	tester.Frame()
	want := "长诗第零二行鸥鸟低飞\n长诗第零三行远帆如豆"
	if got := tester.Clipboard(); got != want {
		t.Fatalf("dragged multi-line copy got %q, want %q", got, want)
	}
}

func TestReaderInlineNoteClickOpensPopupAndSwitchesNotes(t *testing.T) {
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	defer svc.Close()

	sp := &domain.SPBook{
		SchemaVersion: 1, BookID: "book-note-1", Title: "带批注诗集", Author: "测试诗人", SourceFormat: "epub",
		Poems: []domain.Poem{{
			ID: "poem-note-1", BookID: "book-note-1", OrderIndex: 0, Kind: domain.EntryKindPoem,
			Title: "海边札记", Author: "测试诗人", Epigraph: "献给远方①",
			Stanzas: []domain.Stanza{{Lines: []string{"潮水漫过旧码头[1]", "风里传来远方的钟声②"}}},
			Notes: []domain.Note{
				{ID: "n1", Label: "[1]", Body: "此处旧码头指诗人少年时常去的渡口。"},
				{ID: "n2", Label: "②", Body: "钟声象征时间流逝与乡愁。"},
			},
		}},
	}
	book := domain.Book{
		ID: "book-note-1", Title: "带批注诗集", Author: "测试诗人",
		ContentHash: "hash-note-1", RawFilename: "notes.epub", PoemCount: 1,
	}
	if err := svc.Store().UpsertImportedBook(ctx, book, sp); err != nil {
		t.Fatalf("UpsertImportedBook: %v", err)
	}

	appUI := NewAppUI(svc, nil, nil)
	appUI.openBook(book.ID, "poem-note-1", nil, true)
	appUI.reloadSync(ctx)

	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()

	info, ok := tester.Access("查看批注 [1]")
	if !ok {
		t.Fatalf("inline note link [1] not found in accessibility tree")
	}
	tester.ClickAt(info.Bounds.X+info.Bounds.W*0.5, info.Bounds.Y+info.Bounds.H*0.5)
	tester.Frame()
	if !appUI.showNoteModal || appUI.activeNoteIdx != 0 {
		t.Fatalf("expected note modal open at index 0, got open=%v idx=%d", appUI.showNoteModal, appUI.activeNoteIdx)
	}

	if err := tester.Click("下一条 →"); err != nil {
		t.Fatalf("click next note: %v", err)
	}
	tester.Frame()
	if appUI.activeNoteIdx != 1 {
		t.Fatalf("expected activeNoteIdx=1, got %d", appUI.activeNoteIdx)
	}

	closeInfo, ok := tester.Access("关闭批注")
	if !ok {
		t.Fatalf("close note button not found")
	}
	tester.ClickAt(closeInfo.Bounds.X+closeInfo.Bounds.W*0.5, closeInfo.Bounds.Y+closeInfo.Bounds.H*0.5)
	tester.Frame()
	if appUI.showNoteModal {
		t.Fatalf("expected note modal closed after clicking close")
	}
}

func TestReaderSelectionHugsIndentedPoemLineTightly(t *testing.T) {
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	sp := &domain.SPBook{
		SchemaVersion: 1,
		BookID:        "book-indent-1",
		Title:         "缩进诗集",
		Author:        "测试诗人",
		SourceFormat:  "epub",
		Poems: []domain.Poem{
			{
				ID:         "poem-indent",
				BookID:     "book-indent-1",
				OrderIndex: 0,
				Kind:       domain.EntryKindPoem,
				Title:      "阶梯诗",
				Author:     "测试诗人",
				Stanzas: []domain.Stanza{
					{Lines: []string{
						"第一行无缩进",
						"　　　　第二行四格缩进",
						"　　第三行是一句带有缩进且需要自动换行的长诗句用于验证右侧不会溢出屏幕边界",
					}},
				},
			},
		},
	}
	book := domain.Book{
		ID:          "book-indent-1",
		Title:       "缩进诗集",
		Author:      "测试诗人",
		ContentHash: "hash-indent-1",
		RawFilename: "indent.epub",
		PoemCount:   1,
	}
	if err := svc.Store().UpsertImportedBook(ctx, book, sp); err != nil {
		t.Fatalf("UpsertImportedBook: %v", err)
	}

	appUI := NewAppUI(svc, nil, nil)
	appUI.openBook(book.ID, "poem-indent", nil, true)
	appUI.reloadSync(ctx)

	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()

	line1Rect, ok := tester.Find("第一行无缩进")
	if !ok {
		t.Fatalf("line 1 not found")
	}
	line2Rect, ok := tester.Find("第二行四格缩进")
	if !ok {
		t.Fatalf("line 2 trimmed body not found; texts=%v", tester.Texts())
	}
	if line2Rect.X-line1Rect.X < 40 {
		t.Fatalf("expected indented line 2 to stay visually shifted right: line1.X=%.1f line2.X=%.1f", line1Rect.X, line2Rect.X)
	}

	// 长按第 2 行后，选区手柄应围绕可见正文居中，而不是偏到左侧空白里
	longPressText(t, tester, "第二行四格缩进")
	if appUI.poemCtxTarget == nil || appUI.poemCtxTarget.lineStart != 2 {
		t.Fatalf("expected line 2 selected, got %+v", appUI.poemCtxTarget)
	}
	handleInfo, ok := tester.Access("选区起点手柄")
	if !ok {
		t.Fatalf("start handle not found")
	}
	handleCX := handleInfo.Bounds.X + handleInfo.Bounds.W*0.5
	textCX := line2Rect.X + line2Rect.W*0.5
	if diff := handleCX - textCX; diff < -12 || diff > 12 {
		t.Fatalf("handle should center on visible indented text: handleCX=%.1f textCX=%.1f (line2=%+v)", handleCX, textCX, line2Rect)
	}

	// 点击第 2 行左侧缩进空白区，不应命中 textBox，应直接关闭选区
	tester.ClickAt(line1Rect.X+4, line2Rect.Y+line2Rect.H*0.5)
	tester.Frame()
	if appUI.poemCtxTarget != nil {
		t.Fatalf("expected clicking left indent whitespace to dismiss selection")
	}

	// 验证长缩进行不会溢出屏幕右侧
	line3Rect, ok := tester.Find("第三行是一句带有缩进且需要自动换行的长诗句用于验证右侧不会溢出屏幕边界")
	if !ok {
		t.Fatalf("line 3 not found")
	}
	if line3Rect.X+line3Rect.W > 390-16 {
		t.Fatalf("indented long line overflowed viewport: rect=%+v", line3Rect)
	}
}

func TestReaderStripsUniformIndentOnStoredPoem(t *testing.T) {
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	// 模拟已入库旧诗集（每行均带有 4 个全角空格的统一缩进）
	sp := &domain.SPBook{
		SchemaVersion: 1,
		BookID:        "book-baudelaire-1",
		Title:         "恶之花",
		Author:        "夏尔·波德莱尔",
		SourceFormat:  "epub",
		Poems: []domain.Poem{
			{
				ID:         "poem-moesta",
				BookID:     "book-baudelaire-1",
				OrderIndex: 0,
				Kind:       domain.EntryKindPoem,
				Title:      "苦闷和流浪",
				Author:     "夏尔·波德莱尔",
				Stanzas: []domain.Stanza{
					{Lines: []string{
						"　　　　你说，阿加特，你的心可曾高飞？",
						"　　　　远离这丑恶城市的黑色海洋，",
						"　　　　童贞般蔚蓝、清澄、深邃的海洋？",
					}},
					{Lines: []string{
						"　　　　海，浩瀚的海，抚慰我们的劳动！",
					}},
				},
			},
		},
	}
	book := domain.Book{
		ID:          "book-baudelaire-1",
		Title:       "恶之花",
		Author:      "夏尔·波德莱尔",
		ContentHash: "hash-baudelaire-1",
		RawFilename: "baudelaire.epub",
		PoemCount:   1,
	}
	if err := svc.Store().UpsertImportedBook(ctx, book, sp); err != nil {
		t.Fatalf("UpsertImportedBook: %v", err)
	}

	appUI := NewAppUI(svc, nil, nil)
	appUI.openBook(book.ID, "poem-moesta", nil, true)
	appUI.reloadSync(ctx)

	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()

	titleRect, ok := tester.Find("苦闷和流浪")
	if !ok {
		t.Fatalf("title not found")
	}
	line1Rect, ok := tester.Find("你说，阿加特，你的心可曾高飞？")
	if !ok {
		t.Fatalf("stripped line 1 not found; texts=%v", tester.Texts())
	}
	line2Rect, ok := tester.Find("远离这丑恶城市的黑色海洋，")
	if !ok {
		t.Fatalf("stripped line 2 not found")
	}
	// 扣除公共 4em 缩进后，正文应紧靠标题左基准（仅相差 textBox 自身的 8pt padding + 1pt border），
	// 不再整体向右偏出 ~72pt
	if shift := line1Rect.X - titleRect.X; shift < 0 || shift > 16 {
		t.Fatalf("expected uniform 4em indent stripped: title.X=%.1f line1.X=%.1f (shift=%.1f)", titleRect.X, line1Rect.X, shift)
	}
	// 原本被 4em 挤成两行孤字的 15 字诗句，现在单行高度应与 13 字短行基本一致（不再折行）
	if line1Rect.H > line2Rect.H+6 {
		t.Fatalf("expected 15-char verse not to wrap into orphan line: line1.H=%.1f line2.H=%.1f", line1Rect.H, line2Rect.H)
	}
}
