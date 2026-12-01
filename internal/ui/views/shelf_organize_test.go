package views

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/app"
	"stillpoets/internal/domain"
	"stillpoets/internal/ui/components"
)

func TestShelfOrganizeAndBookQuickActions(t *testing.T) {
	ctx := t.Context()
	svc, err := app.Open(ctx, t.TempDir(), app.NewMemorySecretStore())
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	defer svc.Close()

	grpModern, err := svc.CreateGroup(ctx, "现代诗")
	if err != nil {
		t.Fatalf("CreateGroup modern: %v", err)
	}
	grpForeign, err := svc.CreateGroup(ctx, "外国诗")
	if err != nil {
		t.Fatalf("CreateGroup foreign: %v", err)
	}

	seedBook := func(id, title, author, groupID string) domain.Book {
		sp := &domain.SPBook{
			SchemaVersion: 1,
			BookID:        id,
			Title:         title,
			Author:        author,
			SourceFormat:  "epub",
			Poems: []domain.Poem{
				{ID: id + "-p1", BookID: id, OrderIndex: 0, Kind: domain.EntryKindPoem, Title: "第一首", Author: author, Stanzas: []domain.Stanza{{Lines: []string{"星辰落在纸页上"}}}},
			},
		}
		b := domain.Book{
			ID: id, GroupID: groupID, Title: title, Author: author,
			ContentHash: "hash-" + id, RawFilename: id + ".epub", PoemCount: 1,
		}
		if err := svc.Store().UpsertImportedBook(ctx, b, sp); err != nil {
			t.Fatalf("UpsertImportedBook %s: %v", id, err)
		}
		return b
	}

	b1 := seedBook("bk-1", "海子诗集", "海子", grpModern.ID)
	b2 := seedBook("bk-2", "恶之花", "波德莱尔", "")
	b3 := seedBook("bk-3", "里尔克诗选", "里尔克", "")

	appUI := NewAppUI(svc, nil, nil)
	appUI.activeTab = components.TabShelf
	appUI.shelfSubTab = components.SubTabBooks
	appUI.reloadSync(ctx)

	// 1. 「未分组」筛选仅展示尚未归组的诗集
	appUI.selectedGrp = unassignedGroupFilter
	if unassigned := appUI.filteredBooks(); len(unassigned) != 2 {
		t.Fatalf("expected 2 unassigned books, got %d", len(unassigned))
	}

	// 2. 空分组定向选入模式：切全书架挑书并批量收入
	appUI.enterShelfOrganizeForGroup(grpForeign.ID)
	if !appUI.shelfOrganizing || appUI.shelfTargetGroupID != grpForeign.ID || appUI.selectedGrp != "" {
		t.Fatalf("unexpected targeted organize state: organizing=%v target=%q grp=%q",
			appUI.shelfOrganizing, appUI.shelfTargetGroupID, appUI.selectedGrp)
	}
	appUI.toggleShelfBookSelected(b2.ID)
	appUI.toggleShelfBookSelected(b3.ID)
	if len(appUI.selectedShelfBookIDs()) != 2 {
		t.Fatalf("expected 2 selected books, got %d", len(appUI.selectedShelfBookIDs()))
	}
	if img := ui.Render(appUI.Render, 390, 844, 1.0); img == nil {
		t.Fatalf("organize render returned nil")
	}

	appUI.applyBatchGroupMoveAsync(appUI.selectedShelfBookIDs(), grpForeign.ID, grpForeign.Name, true)
	if appUI.shelfOrganizing || appUI.selectedGrp != grpForeign.ID {
		t.Fatalf("expected organize exited and switched to target group, organizing=%v grp=%q",
			appUI.shelfOrganizing, appUI.selectedGrp)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		inForeign, err := svc.ListBooks(ctx, grpForeign.ID)
		if err == nil && len(inForeign) == 2 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	inForeign, err := svc.ListBooks(ctx, grpForeign.ID)
	if err != nil || len(inForeign) != 2 {
		t.Fatalf("expected 2 books in foreign group after batch move, got %d (err=%v)", len(inForeign), err)
	}

	// 3. 真实长按书封直接进入全局多选整理模式（不弹单书弹窗、原地不跳屏、轻点续选第二本）
	appUI.selectedGrp = ""
	tester := ui.NewTester(appUI.Render, 390, 844)
	tester.Frame()
	beforeRect, ok := tester.Find("海子诗集")
	if !ok {
		t.Fatalf("expected book title 海子诗集 on shelf")
	}
	longPressText(t, tester, "海子诗集")
	if !appUI.shelfOrganizing || !appUI.shelfSelectedBooks[b1.ID] || appUI.showBatchGroupModal || appUI.showBatchMoreModal {
		t.Fatalf("expected long press to enter multi-select with b1 checked and no modal, organizing=%v sel=%v",
			appUI.shelfOrganizing, appUI.shelfSelectedBooks)
	}
	afterRect, ok := tester.Find("海子诗集")
	if !ok || math.Abs(float64(afterRect.Y-beforeRect.Y)) > 4 {
		t.Fatalf("expected shelf cover to stay in place on long press: beforeY=%.1f afterY=%.1f", beforeRect.Y, afterRect.Y)
	}
	if err := tester.Click("恶之花"); err != nil {
		t.Fatalf("click second book 恶之花 in organize mode: %v", err)
	}
	tester.Frame()
	if len(appUI.selectedShelfBookIDs()) != 2 {
		t.Fatalf("expected 2 selected books after tapping second cover, got %v", appUI.selectedShelfBookIDs())
	}

	// 4. 移入分组 / 更多弹窗渲染与切 Tab 自动退出整理态
	appUI.showBatchGroupModal = true
	if img := ui.Render(appUI.Render, 390, 844, 1.0); img == nil {
		t.Fatalf("batch group modal render returned nil")
	}
	appUI.showBatchGroupModal = false
	appUI.showBatchMoreModal = true
	if img := ui.Render(appUI.Render, 390, 844, 1.0); img == nil {
		t.Fatalf("batch more modal render returned nil")
	}
	appUI.selectShelfSubTab(components.SubTabQuotes)
	if appUI.shelfOrganizing || len(appUI.shelfSelectedBooks) != 0 || appUI.showBatchMoreModal {
		t.Fatalf("expected switching to quotes subtab to exit organize mode and close modals")
	}
}
