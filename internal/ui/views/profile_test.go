package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/app"
	"stillpoets/internal/domain"
	"stillpoets/internal/ui/components"
)

func TestProfileSubpagesAndSyncToast(t *testing.T) {
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	defer svc.Close()

	appUI := NewAppUI(svc, nil, nil)
	appUI.SetAppVersion("0.1.7")
	appUI.activeTab = components.TabProfile
	appUI.reloadSync(ctx)

	// 1. 后台自动同步静默，仅用户主动触发同步时展示底部轻胶囊
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSyncing, Message: "同步中…", Interactive: false})
	if !appUI.syncInFlight || appUI.toastMessage != "" {
		t.Fatalf("background sync should stay silent: inFlight=%v toast=%q", appUI.syncInFlight, appUI.toastMessage)
	}
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSuccess, Message: "云同步成功", Interactive: false})
	if appUI.syncInFlight || appUI.toastMessage != "" {
		t.Fatalf("background sync completion should stay silent: inFlight=%v toast=%q", appUI.syncInFlight, appUI.toastMessage)
	}
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSyncing, Message: "同步中…", Interactive: true})
	if appUI.toastMessage != "同步中…" {
		t.Fatalf("interactive sync should show toast, got %q", appUI.toastMessage)
	}
	appUI.handleSyncToast(app.SyncToastState{Phase: app.SyncToastSuccess, Message: "云同步成功", Interactive: true})
	if appUI.toastMessage != "云同步成功" {
		t.Fatalf("interactive sync completion should show toast, got %q", appUI.toastMessage)
	}

	// 2. 二级页与三级更新日志抽屉状态联动 + 轻量烟雾渲染
	appUI.releasesLoaded = true
	appUI.releases = []app.ReleaseInfo{{
		TagName:     "v0.2.0",
		Name:        "StillPoets v0.2.0",
		Body:        "## StillPoets v0.2.0\n\n- 更新日志测试",
		PublishedAt: time.Now(),
	}}
	for _, sub := range []profileSubpage{
		profileSubpageNone,
		profileSubpageWebDAV,
		profileSubpageFonts,
		profileSubpageWidget,
		profileSubpageAbout,
	} {
		appUI.openProfileSubpage(sub)
		if img := ui.Render(appUI.Render, 390, 844, 1.0); img == nil {
			t.Fatalf("profile subpage %v render returned nil", sub)
		}
	}

	appUI.openChangelogSheet()
	if !appUI.showChangelogModal {
		t.Fatalf("expected changelog sheet open")
	}
	if img := ui.Render(appUI.Render, 390, 844, 1.0); img == nil {
		t.Fatalf("changelog sheet render returned nil")
	}

	appUI.closeProfileSubpage()
	if appUI.profileSub != profileSubpageNone || appUI.showChangelogModal {
		t.Fatalf("expected closeProfileSubpage to reset subpage and close changelog sheet")
	}

	// 3. 桌面小组件预览尺寸切换：2×2 隐藏跳转提示，4×3 / 4×4 展示诗题与 LargeText 多段正文
	appUI.widgetPreview = &domain.WidgetTimeline{
		Entries: []domain.WidgetEntry{{
			EntryType:   "poem",
			DisplayText: "面朝大海，春暖花开。",
			LargeText:   "从明天起，做一个幸福的人\n喂马、劈柴，周游世界\n从明天起，关心粮食和蔬菜\n我有一所房子，面朝大海，春暖花开",
			PoemTitle:   "面朝大海，春暖花开",
			SourceTitle: "海子诗集",
			Author:      "海子",
			Deeplink:    "stillpoets://poem/bk-1/p-1",
		}},
	}
	appUI.openProfileSubpage(profileSubpageWidget)
	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()
	if !tester.HasText("4×2 预览") {
		t.Fatalf("expected default 4x2 widget preview")
	}
	if err := tester.Click("4×4"); err != nil {
		t.Fatalf("click 4x4 preview chip: %v", err)
	}
	tester.Frame()
	if appUI.widgetPreviewSize != widgetPreviewLarge || !tester.HasText("4×4 预览") || !tester.HasText("面朝大海，春暖花开") {
		t.Fatalf("expected 4x4 preview to show title and large badge, size=%v texts=%v", appUI.widgetPreviewSize, tester.Texts())
	}
	if err := tester.Click("2×2"); err != nil {
		t.Fatalf("click 2x2 preview chip: %v", err)
	}
	tester.Frame()
	if appUI.widgetPreviewSize != widgetPreviewSmall || !tester.HasText("2×2 预览") || tester.HasText("读全诗 ›") {
		t.Fatalf("expected 2x2 preview without action hint, size=%v texts=%v", appUI.widgetPreviewSize, tester.Texts())
	}
	if err := tester.Click("4×3"); err != nil {
		t.Fatalf("click 4x3 preview chip: %v", err)
	}
	tester.Frame()
	if appUI.widgetPreviewSize != widgetPreviewTall || !tester.HasText("4×3 预览") {
		t.Fatalf("expected 4x3 preview badge, size=%v", appUI.widgetPreviewSize)
	}
}

func TestNormalizeReleaseMarkdown(t *testing.T) {
	rel := app.ReleaseInfo{
		TagName: "v0.1.2",
		Name:    "StillPoets v0.1.2",
		Body:    "## StillPoets v0.1.2\r\n\r\n### 安装包说明\r\n- **iOS**：`StillPoetsWidget.appex`",
	}
	want := "### 安装包说明\n- **iOS**：`StillPoetsWidget.appex`"
	if got := normalizeReleaseMarkdown(rel); got != want {
		t.Fatalf("normalizeReleaseMarkdown mismatch:\ngot:  %q\nwant: %q", got, want)
	}

	other := app.ReleaseInfo{
		TagName: "v0.1.2",
		Name:    "StillPoets v0.1.2",
		Body:    "### 独立更新说明\n- 修复若干问题",
	}
	if got := normalizeReleaseMarkdown(other); got != other.Body {
		t.Fatalf("unexpected strip for non-duplicate heading: got %q", got)
	}
}
