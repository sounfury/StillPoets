package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/app"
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
