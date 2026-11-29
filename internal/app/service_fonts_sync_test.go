package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSyncFontOptionOnDemandDownloadAndNoAutoApply(t *testing.T) {
	ctx := t.Context()
	srv := newMockDAVServer(t)
	defer srv.Close()

	// 设备 A：导入自定义字体并开启「同步导入的字体」
	svcA, err := Open(ctx, t.TempDir(), NewMemorySecretStore())
	if err != nil {
		t.Fatalf("Open A: %v", err)
	}
	defer svcA.Close()

	cfgA := syncTestConfig(srv.URL)
	cfgA.SyncFonts = true
	if err := svcA.SaveWebDAVConfig(ctx, cfgA); err != nil {
		t.Fatalf("SaveWebDAVConfig A: %v", err)
	}

	fontBytes := []byte("stillpoets-custom-font-binary-payload-v1")
	srcFont := filepath.Join(t.TempDir(), "LXGWWenKai.ttf")
	if err := os.WriteFile(srcFont, fontBytes, 0o600); err != nil {
		t.Fatalf("write src font: %v", err)
	}
	if _, _, err := svcA.ImportFont(srcFont); err != nil {
		t.Fatalf("ImportFont A: %v", err)
	}
	if _, err := svcA.SyncNow(ctx, true); err != nil {
		t.Fatalf("SyncNow A: %v", err)
	}

	// 设备 B：默认关闭字体同步 -> 同步后不展示云端字体、不自动下载、不修改当前字体
	svcB, err := Open(ctx, t.TempDir(), NewMemorySecretStore())
	if err != nil {
		t.Fatalf("Open B: %v", err)
	}
	defer svcB.Close()

	cfgB := syncTestConfig(srv.URL)
	cfgB.SyncFonts = false
	if err := svcB.SaveWebDAVConfig(ctx, cfgB); err != nil {
		t.Fatalf("SaveWebDAVConfig B: %v", err)
	}
	if _, err := svcB.SyncNow(ctx, false); err != nil {
		t.Fatalf("SyncNow B (syncFonts=false): %v", err)
	}
	if items := svcB.ListAvailableFonts(ctx); len(items) != 0 {
		t.Fatalf("expected 0 visible fonts when syncFonts=false, got %+v", items)
	}

	// 设备 B 开启「同步导入的字体」后：立刻可见云端字体（未下载），但绝不自动下载也不自动应用
	if err := svcB.SetSyncFontsEnabled(true); err != nil {
		t.Fatalf("SetSyncFontsEnabled B: %v", err)
	}
	items := svcB.ListAvailableFonts(ctx)
	if len(items) != 1 || items[0].Filename != "LXGWWenKai.ttf" || items[0].Downloaded || !items[0].CloudSynced {
		t.Fatalf("expected 1 cloud-only undownloaded font, got %+v", items)
	}
	if local := svcB.ListLocalFonts(); len(local) != 0 {
		t.Fatalf("expected font NOT auto-downloaded to local disk, got %+v", local)
	}
	if st, err := svcB.LoadSettings(ctx); err != nil || st.FontFamily != "" {
		t.Fatalf("expected font NOT auto-applied to settings, got family=%q err=%v", st.FontFamily, err)
	}

	// 用户在字体页点击后按需下载
	lf, raw, err := svcB.DownloadCloudFont(ctx, "LXGWWenKai.ttf")
	if err != nil {
		t.Fatalf("DownloadCloudFont B: %v", err)
	}
	if lf.Family != "LXGWWenKai" || !bytes.Equal(raw, fontBytes) {
		t.Fatalf("unexpected downloaded font: meta=%+v len=%d", lf, len(raw))
	}
	itemsAfter := svcB.ListAvailableFonts(ctx)
	if len(itemsAfter) != 1 || !itemsAfter[0].Downloaded {
		t.Fatalf("expected downloaded font after click, got %+v", itemsAfter)
	}
}

func TestSyncInteractiveToastFlagAndErrorOverview(t *testing.T) {
	ctx := t.Context()
	failRequests := true
	baseHandler := mockDAVHandler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failRequests {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		baseHandler.ServeHTTP(w, r)
	}))
	defer srv.Close()

	svc, err := Open(ctx, t.TempDir(), NewMemorySecretStore())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer svc.Close()

	var (
		mu     sync.Mutex
		events []SyncToastState
	)
	svc.SetCallbacks(func(st SyncToastState) {
		mu.Lock()
		events = append(events, st)
		mu.Unlock()
	}, nil)

	if err := svc.SaveWebDAVConfig(ctx, syncTestConfig(srv.URL)); err != nil {
		t.Fatalf("SaveWebDAVConfig: %v", err)
	}

	// 1. 后台静默同步失败：Interactive=false，且设置页概览记录同步异常
	if _, err := svc.SyncNow(ctx, false); err == nil {
		t.Fatalf("expected sync error when server returns 500")
	}
	mu.Lock()
	for _, ev := range events {
		if ev.Interactive {
			t.Fatalf("expected SyncNow toast events to be non-interactive, got %+v", ev)
		}
	}
	events = nil
	mu.Unlock()

	ov, err := svc.GetSyncOverview(ctx)
	if err != nil {
		t.Fatalf("GetSyncOverview: %v", err)
	}
	if ov.LastSyncError == "" || ov.LastSyncErrAt == 0 {
		t.Fatalf("expected LastSyncError recorded after failed sync, got %+v", ov)
	}

	// 2. 恢复服务后执行主动同步：Interactive=true，并清空上次同步异常
	failRequests = false
	if _, err := svc.SyncInteractive(ctx, true); err != nil {
		t.Fatalf("SyncInteractive: %v", err)
	}
	mu.Lock()
	if len(events) == 0 {
		t.Fatalf("expected interactive toast events")
	}
	for _, ev := range events {
		if !ev.Interactive {
			t.Fatalf("expected SyncInteractive toast events to be interactive, got %+v", ev)
		}
	}
	mu.Unlock()

	ovAfter, err := svc.GetSyncOverview(ctx)
	if err != nil {
		t.Fatalf("GetSyncOverview after recovery: %v", err)
	}
	if ovAfter.LastSyncError != "" || ovAfter.LastSyncErrAt != 0 {
		t.Fatalf("expected LastSyncError cleared after successful sync, got %+v", ovAfter)
	}
}
