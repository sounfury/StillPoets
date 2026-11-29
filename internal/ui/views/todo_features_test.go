package views

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/app"
	"stillpoets/internal/domain"
	"stillpoets/internal/ui/components"
)

func TestReaderInlineNoteClickOpensPopupAndSwitchesNotes(t *testing.T) {
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	defer svc.Close()

	sp := &domain.SPBook{
		SchemaVersion: 1,
		BookID:        "book-note-1",
		Title:         "带批注诗集",
		Author:        "测试诗人",
		SourceFormat:  "epub",
		Poems: []domain.Poem{
			{
				ID:         "poem-note-1",
				BookID:     "book-note-1",
				OrderIndex: 0,
				Kind:       domain.EntryKindPoem,
				Title:      "海边札记",
				Author:     "测试诗人",
				Epigraph:   "献给远方①",
				Stanzas: []domain.Stanza{
					{Lines: []string{
						"潮水漫过旧码头[1]",
						"风里传来远方的钟声②",
					}},
				},
				Notes: []domain.Note{
					{ID: "n1", Label: "[1]", Body: "此处旧码头指诗人少年时常去的渡口。"},
					{ID: "n2", Label: "②", Body: "钟声象征时间流逝与乡愁。"},
				},
			},
		},
	}
	book := domain.Book{
		ID:          "book-note-1",
		Title:       "带批注诗集",
		Author:      "测试诗人",
		ContentHash: "hash-note-1",
		RawFilename: "notes.epub",
		PoemCount:   1,
	}
	if err := svc.Store().UpsertImportedBook(ctx, book, sp); err != nil {
		t.Fatalf("UpsertImportedBook: %v", err)
	}

	appUI := NewAppUI(svc, nil, nil)
	appUI.openBook(book.ID, "poem-note-1", nil, true)
	appUI.reloadSync(ctx)

	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()

	// 1. 点击正文行内批注标记 [1] -> 打开批注小窗并展示第一条批注内容
	info, ok := tester.Access("查看批注 [1]")
	if !ok {
		t.Fatalf("inline note link [1] not found in accessibility tree")
	}
	tester.ClickAt(info.Bounds.X+info.Bounds.W*0.5, info.Bounds.Y+info.Bounds.H*0.5)
	tester.Frame()

	if !appUI.showNoteModal || appUI.activeNoteIdx != 0 {
		t.Fatalf("expected note modal open at index 0, got open=%v idx=%d", appUI.showNoteModal, appUI.activeNoteIdx)
	}
	if _, found := tester.Find("此处旧码头指诗人少年时常去的渡口。"); !found {
		t.Fatalf("expected note 1 body visible in popup; visible=%v", tester.Texts())
	}

	// 2. 点击「下一条 →」切换到第二条批注
	if err := tester.Click("下一条 →"); err != nil {
		t.Fatalf("click next note: %v", err)
	}
	tester.Frame()
	if appUI.activeNoteIdx != 1 {
		t.Fatalf("expected activeNoteIdx=1, got %d", appUI.activeNoteIdx)
	}
	if _, found := tester.Find("钟声象征时间流逝与乡愁。"); !found {
		t.Fatalf("expected note 2 body visible in popup")
	}

	// 3. 点击关闭按钮关闭批注小窗
	closeInfo, ok := tester.Access("关闭批注")
	if !ok {
		t.Fatalf("close note button not found")
	}
	tester.ClickAt(closeInfo.Bounds.X+closeInfo.Bounds.W*0.5, closeInfo.Bounds.Y+closeInfo.Bounds.H*0.5)
	tester.Frame()
	if appUI.showNoteModal {
		t.Fatalf("expected note modal closed after clicking close")
	}

	// 4. 点击顶部「批注 · 2」胶囊同样可直接打开小窗
	if err := tester.Click("批注 · 2"); err != nil {
		t.Fatalf("click top notes pill: %v", err)
	}
	tester.Frame()
	if !appUI.showNoteModal {
		t.Fatalf("expected note modal opened from top pill")
	}
}

func TestSyncToastSilentByDefaultSettingsErrorAndCloudFontsUI(t *testing.T) {
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	defer svc.Close()

	appUI := NewAppUI(svc, nil, nil)
	appUI.activeTab = components.TabProfile
	appUI.syncOverview = app.SyncOverview{
		Configured:    true,
		InstallID:     "dev-local-1",
		LocalRev:      5,
		LastSyncAt:    time.Now().Add(-5 * time.Minute).UnixMilli(),
		LastSyncError: "WebDAV 鉴权失败（401）",
		LastSyncErrAt: time.Now().Add(-1 * time.Minute).UnixMilli(),
	}
	appUI.availableFonts = []app.FontItem{
		{
			Family:      "LXGWWenKai",
			Filename:    "LXGWWenKai.ttf",
			Size:        12 << 20,
			Hash:        strings.Repeat("a", 64),
			Downloaded:  false,
			CloudSynced: true,
		},
	}

	// 1. 后台自动同步不弹出底部云同步轻胶囊
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSyncing, Message: "同步中…", Interactive: false})
	if !appUI.syncInFlight || appUI.toastMessage != "" {
		t.Fatalf("background sync should not show floating toast: inFlight=%v toast=%q", appUI.syncInFlight, appUI.toastMessage)
	}
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSuccess, Message: "云同步成功", Interactive: false})
	if appUI.syncInFlight || appUI.toastMessage != "" {
		t.Fatalf("background sync completion should stay silent: inFlight=%v toast=%q", appUI.syncInFlight, appUI.toastMessage)
	}

	// 2. 用户主动触发同步（如下拉刷新 / 立即同步）才弹出云同步轻胶囊
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSyncing, Message: "同步中…", Interactive: true})
	if appUI.toastMessage != "同步中…" {
		t.Fatalf("interactive sync should show toast pill, got %q", appUI.toastMessage)
	}
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSuccess, Message: "云同步成功", Interactive: true})
	if appUI.toastMessage != "云同步成功" {
		t.Fatalf("interactive sync completion should show toast pill, got %q", appUI.toastMessage)
	}

	// 3. 设置页主页展示「同步异常」与错误详情
	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()
	if _, ok := tester.Find("同步异常"); !ok {
		t.Fatalf("expected '同步异常' badge on profile page; visible=%v", tester.Texts())
	}
	if _, ok := tester.Find("WebDAV 鉴权失败（401）"); !ok {
		t.Fatalf("expected sync error text on profile page")
	}

	// 4. WebDAV 同步页展示「同步导入的字体」开关
	appUI.openProfileSubpage(profileSubpageWebDAV)
	tester.Frame()
	if _, ok := tester.Find("同步导入的字体"); !ok {
		t.Fatalf("expected '同步导入的字体' option on WebDAV subpage; visible=%v", tester.Texts())
	}

	// 5. 字体页展示带云端标识的未下载字体，且系统默认字体文案已更新
	appUI.openProfileSubpage(profileSubpageFonts)
	tester.Frame()
	if _, ok := tester.Find("云端"); !ok {
		t.Fatalf("expected cloud badge for undownloaded synced font; visible=%v", tester.Texts())
	}
	if _, ok := tester.Find("系统默认字体"); !ok {
		t.Fatalf("expected updated default font label; visible=%v", tester.Texts())
	}
}
