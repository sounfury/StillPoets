package views

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"stillpoets/internal/domain"
	"stillpoets/internal/ui/components"
	"stillpoets/internal/ui/theme"
)

// --- 书架原地批量整理状态机 ---

func (a *AppUI) enterShelfOrganize(preselectBookID string) {
	a.shelfOrganizing = true
	a.shelfTargetGroupID = ""
	a.shelfSelectedBooks = map[string]bool{}
	a.showBatchGroupModal = false
	a.showBatchMoreModal = false
	a.confirmBatchDelete = false
	if preselectBookID != "" {
		a.shelfSelectedBooks[preselectBookID] = true
	}
}

// enterShelfOrganizeForGroup 从某个分组（尤其是空分组）直接进入全书架「定向选入」模式：
// 切到全部书架网格看封面挑书，确认后批量收入该分组并自动返回该分组视图。
func (a *AppUI) enterShelfOrganizeForGroup(groupID string) {
	if groupID == "" || groupID == unassignedGroupFilter {
		a.enterShelfOrganize("")
		return
	}
	a.shelfOrganizing = true
	a.shelfTargetGroupID = groupID
	a.selectedGrp = ""
	a.shelfSelectedBooks = map[string]bool{}
	a.showBatchGroupModal = false
	a.showBatchMoreModal = false
	a.confirmBatchDelete = false
}

func (a *AppUI) exitShelfOrganize() {
	if !a.shelfOrganizing && len(a.shelfSelectedBooks) == 0 && a.shelfTargetGroupID == "" {
		return
	}
	a.shelfOrganizing = false
	a.shelfTargetGroupID = ""
	a.shelfSelectedBooks = map[string]bool{}
	a.showBatchGroupModal = false
	a.batchNewGroupName = ""
	a.batchGroupError = ""
	a.showBatchMoreModal = false
	a.confirmBatchDelete = false
}

func (a *AppUI) toggleShelfBookSelected(bookID string) {
	if bookID == "" {
		return
	}
	if a.shelfSelectedBooks == nil {
		a.shelfSelectedBooks = map[string]bool{}
	}
	if a.shelfSelectedBooks[bookID] {
		delete(a.shelfSelectedBooks, bookID)
	} else {
		a.shelfSelectedBooks[bookID] = true
	}
}

func (a *AppUI) selectedShelfBooks() []domain.Book {
	if len(a.shelfSelectedBooks) == 0 {
		return nil
	}
	books := make([]domain.Book, 0, len(a.shelfSelectedBooks))
	for _, b := range a.books {
		if a.shelfSelectedBooks[b.ID] {
			books = append(books, b)
		}
	}
	return books
}

func (a *AppUI) selectedShelfBookIDs() []string {
	books := a.selectedShelfBooks()
	if len(books) == 0 {
		return nil
	}
	ids := make([]string, 0, len(books))
	for _, b := range books {
		ids = append(ids, b.ID)
	}
	return ids
}

func (a *AppUI) allFilteredBooksSelected(books []domain.Book) bool {
	if len(books) == 0 {
		return false
	}
	for _, b := range books {
		if !a.shelfSelectedBooks[b.ID] {
			return false
		}
	}
	return true
}

func (a *AppUI) toggleSelectAllFilteredBooks(books []domain.Book) {
	if a.shelfSelectedBooks == nil {
		a.shelfSelectedBooks = map[string]bool{}
	}
	if a.allFilteredBooksSelected(books) {
		for _, b := range books {
			delete(a.shelfSelectedBooks, b.ID)
		}
		return
	}
	for _, b := range books {
		a.shelfSelectedBooks[b.ID] = true
	}
}

func (a *AppUI) groupNameByID(groupID string) string {
	if groupID == "" {
		return ""
	}
	for _, g := range a.groups {
		if g.ID == groupID {
			return g.Name
		}
	}
	return ""
}

func (a *AppUI) bookCountInGroup(groupID string) int {
	n := 0
	for _, b := range a.books {
		if b.GroupID == groupID {
			n++
		}
	}
	return n
}

func commonSelectedGroupID(books []domain.Book) (string, bool) {
	if len(books) == 0 {
		return "", false
	}
	first := books[0].GroupID
	for _, b := range books[1:] {
		if b.GroupID != first {
			return "", false
		}
	}
	return first, true
}

// --- 异步批量操作 ---

func (a *AppUI) applyBatchGroupMoveAsync(bookIDs []string, targetGroupID, targetGroupName string, switchToTarget bool) {
	if len(bookIDs) == 0 {
		return
	}
	count := len(bookIDs)
	a.exitShelfOrganize()
	if switchToTarget {
		a.selectedGrp = targetGroupID
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.svc.SetBooksGroup(ctx, bookIDs, targetGroupID); err != nil {
			a.showTransientToast("更新分组失败：" + err.Error())
			return
		}
		a.reloadSync(nil)
		if targetGroupID == "" {
			a.showTransientToast(fmt.Sprintf("已将 %d 本诗集移出分组", count))
		} else {
			a.showTransientToast(fmt.Sprintf("已将 %d 本诗集收入「%s」", count, targetGroupName))
		}
	}()
}

func (a *AppUI) createGroupAndAssignBooksAsync(name string, bookIDs []string) {
	moveIDs := append([]string(nil), bookIDs...)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		grp, err := a.svc.CreateGroup(ctx, name)
		if err != nil {
			a.showTransientToast("新建分组失败：" + err.Error())
			return
		}
		if err := a.svc.SetBooksGroup(ctx, moveIDs, grp.ID); err != nil {
			a.showTransientToast("移入分组失败：" + err.Error())
			return
		}
		a.reloadSync(nil)
		a.showTransientToast(fmt.Sprintf("已新建「%s」并收入 %d 本诗集", grp.Name, len(moveIDs)))
	}()
}

func (a *AppUI) applyBatchFinishedAsync(bookIDs []string, finished bool) {
	if len(bookIDs) == 0 {
		return
	}
	ids := append([]string(nil), bookIDs...)
	a.exitShelfOrganize()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		updated, err := a.svc.MarkBooksFinished(ctx, ids, finished)
		if err != nil {
			a.showTransientToast("更新完读状态失败：" + err.Error())
			return
		}
		a.reloadSync(nil)
		if finished {
			a.showTransientToast(fmt.Sprintf("已将 %d 本诗集标为完读", updated))
		} else {
			a.showTransientToast(fmt.Sprintf("已取消 %d 本诗集的完读标记", updated))
		}
	}()
}

func (a *AppUI) applyBatchClearCacheAsync(bookIDs []string) {
	if len(bookIDs) == 0 {
		return
	}
	ids := append([]string(nil), bookIDs...)
	a.exitShelfOrganize()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cleared, skippedPending, err := a.svc.ClearBooksCache(ctx, ids)
		if err != nil {
			a.showTransientToast("清理缓存失败：" + err.Error())
			return
		}
		a.reloadSync(nil)
		switch {
		case cleared > 0 && skippedPending > 0:
			a.showTransientToast(fmt.Sprintf("已清理 %d 本离线缓存，跳过 %d 本未上传诗集", cleared, skippedPending))
		case cleared > 0:
			a.showTransientToast(fmt.Sprintf("已清理 %d 本诗集的离线正文", cleared))
		case skippedPending > 0:
			a.showTransientToast("所选诗集尚未完成云端上传，暂不可清理")
		default:
			a.showTransientToast("所选诗集无本地离线正文")
		}
	}()
}

func (a *AppUI) applyBatchDeleteBooksAsync(bookIDs []string) {
	if len(bookIDs) == 0 {
		return
	}
	ids := append([]string(nil), bookIDs...)
	a.resetActiveBookIfDeleted(ids...)
	a.exitShelfOrganize()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		deleted, err := a.svc.DeleteBooks(ctx, ids)
		if err != nil {
			a.showTransientToast("删除诗集失败：" + err.Error())
			return
		}
		a.reloadSync(nil)
		a.showTransientToast(fmt.Sprintf("已删除 %d 本诗集（相关诗歌节选已保留文字）", deleted))
	}()
}

// --- 书架底部原地整理操作条 ---

func (a *AppUI) renderShelfOrganizeBar(c *ui.Context, pal theme.Palette, isTablet bool) {
	if !a.shelfOrganizing {
		return
	}
	ids := a.selectedShelfBookIDs()
	// 手机端启用液态玻璃悬浮底栏时，为底栏胶囊留出安全间距，避免操作栏与底栏重叠
	bottomPad := float32(10)
	if !isTablet && a.useFloatingBottomNav() {
		bottomPad = 86
	}

	ui.Column(c.Key("shelf-org-bar")).
		FillWidth().
		Background(pal.Surface).
		Children(func() {
			ui.Box(c).FillWidth().Height(1).Background(pal.Border)
			ui.Column(c).
				FillWidth().
				Padding(10, 14, bottomPad, 14).
				Gap(8).
				Children(func() {
					if a.shelfTargetGroupID != "" {
						a.renderTargetGroupOrganizeBar(c, pal, ids)
						return
					}
					a.renderStandardOrganizeBar(c, ids)
				})
		})
}

func (a *AppUI) renderTargetGroupOrganizeBar(c *ui.Context, pal theme.Palette, ids []string) {
	targetName := a.groupNameByID(a.shelfTargetGroupID)
	if targetName == "" {
		a.exitShelfOrganize()
		return
	}
	count := len(ids)
	label := fmt.Sprintf("已选 %d 本", count)
	if count == 0 {
		label = "点选诗集封面"
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, label).
			Font(theme.FontSans).FontFeatures("tnum").FontSize(12.5).TextColor(pal.TextSecondary).Grow(1)
		if ui.Button(c, "取消").Clicked() {
			prevTarget := a.shelfTargetGroupID
			a.exitShelfOrganize()
			a.selectedGrp = prevTarget
		}
		confirm := ui.PrimaryButton(c, fmt.Sprintf("收入「%s」", targetName)).Disabled(count == 0)
		if count > 0 && confirm.Clicked() {
			a.applyBatchGroupMoveAsync(ids, a.shelfTargetGroupID, targetName, true)
		}
	})
}

func (a *AppUI) renderStandardOrganizeBar(c *ui.Context, ids []string) {
	count := len(ids)
	inCustomGroup := a.selectedGrp != "" && a.selectedGrp != unassignedGroupFilter
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		moreBtn := ui.Button(c, "更多").Disabled(count == 0)
		if count > 0 && moreBtn.Clicked() {
			a.confirmBatchDelete = false
			a.showBatchMoreModal = true
		}

		ui.Spacer(c)

		if inCustomGroup {
			removeBtn := ui.Button(c, "移出本组").Disabled(count == 0)
			if count > 0 && removeBtn.Clicked() {
				a.applyBatchGroupMoveAsync(ids, "", "", false)
			}
		}
		moveBtn := ui.PrimaryButton(c, "移入分组").Disabled(count == 0)
		if count > 0 && moveBtn.Clicked() {
			a.batchNewGroupName = ""
			a.batchGroupError = ""
			a.showBatchGroupModal = true
		}
	})
}

// --- 弹窗入口汇总 ---

func (a *AppUI) renderShelfOrganizeModals(c *ui.Context, pal theme.Palette) {
	a.renderBatchGroupModal(c, pal)
	a.renderBatchMoreModal(c, pal)
}

// renderBatchGroupModal 渲染单层极简「移入分组」选择弹窗，支持一键新建分组并直接移入。
func (a *AppUI) renderBatchGroupModal(c *ui.Context, pal theme.Palette) {
	books := a.selectedShelfBooks()
	if len(books) == 0 {
		a.showBatchGroupModal = false
		return
	}
	ids := a.selectedShelfBookIDs()
	commonGroup, hasCommon := commonSelectedGroupID(books)

	components.AnimatedDialog(c, &a.showBatchGroupModal, pal, components.DialogOptions{Key: "batch-group-pick", MaxWidth: 400, MaxHeight: 520}, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "将 %d 本诗集移入分组", len(ids)).
				Font(theme.FontSerif).FontSize(16.5).Bold().TextColor(pal.TextPrimary).Grow(1)
			closeBtn := ui.Box(c.Key("bg-close")).Padding(4).Cursor(ui.CursorPointer)
			theme.ApplyPressScale(closeBtn, 0.90)
			closeBtn.Children(func() {
				ui.Icon(c, components.IconClose).Width(16).Height(16).TextColor(pal.TextMuted)
			})
			if closeBtn.Clicked() {
				a.showBatchGroupModal = false
			}
		})

		a.renderBatchGroupOptions(c, pal, ids, commonGroup, hasCommon)

		ui.Divider(c)

		a.renderBatchGroupCreateBox(c, pal, ids)
	})
}

func (a *AppUI) renderBatchGroupOptions(c *ui.Context, pal theme.Palette, ids []string, commonGroup string, hasCommon bool) {
	ui.Scroll(c.Key("bg-list")).FillWidth().MaxHeight(280).Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			a.renderBatchGroupOptionRow(c, pal, batchGroupOption{
				key: "bg-opt-none", title: "未分组",
				count: a.bookCountInGroup(""), current: hasCommon && commonGroup == "",
				ids: ids,
			})
			for _, g := range a.groups {
				a.renderBatchGroupOptionRow(c, pal, batchGroupOption{
					key: "bg-opt-" + g.ID, title: g.Name,
					count: a.bookCountInGroup(g.ID), current: hasCommon && commonGroup == g.ID,
					targetID: g.ID, targetName: g.Name, ids: ids,
				})
			}
		})
	})
}

type batchGroupOption struct {
	key        string
	title      string
	count      int
	current    bool
	targetID   string
	targetName string
	ids        []string
}

func (a *AppUI) renderBatchGroupOptionRow(c *ui.Context, pal theme.Palette, opt batchGroupOption) {
	borderClr := pal.Border
	if opt.current {
		borderClr = pal.Accent.Alpha(0.65)
	}
	row := ui.Row(c.Key(opt.key)).
		FillWidth().
		Padding(10, 12).
		Gap(8).
		Radius(8).
		Background(pal.Background).
		Border(0.75, borderClr).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	theme.ApplyPressScale(row, 0.985)
	row.Children(func() {
		ui.Text(c, opt.title).Font(theme.FontSerif).FontSize(14).Bold().TextColor(pal.TextPrimary).Grow(1).MaxLines(1)
		if opt.current {
			ui.Text(c, "当前").Font(theme.FontSans).FontSize(11).TextColor(pal.Accent)
		}
		ui.Textf(c, "%d 本", opt.count).Font(theme.FontMono).FontFeatures("tnum").FontSize(11).TextColor(pal.TextMuted)
		ui.Icon(c, components.IconChevronRight).Width(13).Height(13).TextColor(pal.TextMuted)
	})
	if row.Clicked() {
		a.showBatchGroupModal = false
		if !opt.current {
			a.applyBatchGroupMoveAsync(opt.ids, opt.targetID, opt.targetName, false)
		}
	}
}

func (a *AppUI) renderBatchGroupCreateBox(c *ui.Context, pal theme.Palette, ids []string) {
	ui.Column(c.Key("bg-create-box")).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "新建分组并移入").Font(theme.FontSans).FontSize(12).TextColor(pal.TextSecondary)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("bg-new-name"), &a.batchNewGroupName).Placeholder("如：现代诗、枕边重读").Grow(1)
			if ui.PrimaryButton(c, "新建并移入").Clicked() {
				name := strings.TrimSpace(a.batchNewGroupName)
				if name == "" {
					a.batchGroupError = "请输入分组名称"
				} else {
					a.batchGroupError = ""
					a.batchNewGroupName = ""
					a.showBatchGroupModal = false
					a.exitShelfOrganize()
					a.createGroupAndAssignBooksAsync(name, ids)
				}
			}
		})
		if a.batchGroupError != "" {
			ui.Text(c, a.batchGroupError).FontSize(11.5).TextColor(pal.Accent)
		}
	})
}

// renderBatchMoreModal 渲染多选整理模式「更多」操作弹窗，统一承接单本及批量的完读、清缓存与删除。
func (a *AppUI) renderBatchMoreModal(c *ui.Context, pal theme.Palette) {
	books := a.selectedShelfBooks()
	if len(books) == 0 {
		a.showBatchMoreModal = false
		a.confirmBatchDelete = false
		return
	}
	ids := a.selectedShelfBookIDs()
	allFinished, downloadedCount := a.batchSelectionSummary(books)

	components.AnimatedDialog(c, &a.showBatchMoreModal, pal, components.DialogOptions{Key: "batch-book-more", MaxWidth: 400, MaxHeight: 500}, func() {
		a.renderBatchMoreHeader(c, pal, books, downloadedCount)

		ui.Divider(c)

		a.renderBatchMoreActions(c, pal, ids, allFinished, downloadedCount)
	})
	if !a.showBatchMoreModal {
		a.confirmBatchDelete = false
	}
}

func (a *AppUI) batchSelectionSummary(books []domain.Book) (allFinished bool, downloadedCount int) {
	allFinished = len(books) > 0
	for _, b := range books {
		if a.progressMap[b.ID].Status != domain.ReadStatusFinished {
			allFinished = false
		}
		if b.LocalState == domain.LocalStateDownloaded {
			downloadedCount++
		}
	}
	return allFinished, downloadedCount
}

func (a *AppUI) renderBatchMoreHeader(c *ui.Context, pal theme.Palette, books []domain.Book, downloadedCount int) {
	closeBtn := func() {
		btn := ui.Box(c.Key("bm-close")).Padding(4).Cursor(ui.CursorPointer)
		theme.ApplyPressScale(btn, 0.90)
		btn.Children(func() {
			ui.Icon(c, components.IconClose).Width(16).Height(16).TextColor(pal.TextMuted)
		})
		if btn.Clicked() {
			a.showBatchMoreModal = false
			a.confirmBatchDelete = false
		}
	}

	if len(books) == 1 {
		book := books[0]
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
			components.BookCoverThumbnail(c, "bm-thumb-"+book.ID, book.ID, a.coverImageFor(book), pal)
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, book.Title).Font(theme.FontSerif).FontSize(16).Bold().TextColor(pal.TextPrimary).Grow(1).MaxLines(2)
					closeBtn()
				})
				meta := singleBookActionMeta(book)
				if meta != "" {
					ui.Text(c, meta).Font(theme.FontNote).FontSize(12).TextColor(pal.TextMuted).MaxLines(1)
				}
			})
		})
		return
	}

	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Textf(c, "已选 %d 本诗集", len(books)).Font(theme.FontSerif).FontSize(16.5).Bold().TextColor(pal.TextPrimary)
			ui.Textf(c, "其中 %d 本已下载离线正文", downloadedCount).Font(theme.FontNote).FontSize(12).TextColor(pal.TextMuted)
		})
		closeBtn()
	})
}

func singleBookActionMeta(book domain.Book) string {
	parts := make([]string, 0, 3)
	if author := strings.TrimSpace(book.Author); author != "" {
		parts = append(parts, author)
	}
	if book.PoemCount > 0 {
		parts = append(parts, fmt.Sprintf("%d 首", book.PoemCount))
	}
	if book.LocalState != domain.LocalStateDownloaded {
		parts = append(parts, "云端按需下载")
	}
	return strings.Join(parts, " · ")
}

type batchMoreAction struct {
	key      string
	title    string
	desc     string
	titleClr ui.Color
	onClick  func()
}

func (a *AppUI) renderBatchMoreActions(c *ui.Context, pal theme.Palette, ids []string, allFinished bool, downloadedCount int) {
	ui.Column(c.Key("bm-actions")).FillWidth().Gap(8).Children(func() {
		finTitle, finDesc := "标为已完读", "将所选诗集计入完读诗集墙"
		if allFinished {
			finTitle, finDesc = "取消已完读", "恢复所选诗集的在读状态"
		}
		a.renderBatchMoreRow(c, pal, batchMoreAction{
			key: "bm-finish", title: finTitle, desc: finDesc, titleClr: pal.TextPrimary,
			onClick: func() { a.applyBatchFinishedAsync(ids, !allFinished) },
		})

		if downloadedCount > 0 {
			a.renderBatchMoreRow(c, pal, batchMoreAction{
				key: "bm-clear", title: "清理离线正文",
				desc:     fmt.Sprintf("释放 %d 本诗集的本地离线正文，保留云端元数据", downloadedCount),
				titleClr: pal.TextPrimary,
				onClick:  func() { a.applyBatchClearCacheAsync(ids) },
			})
		}

		if a.confirmBatchDelete {
			a.renderBatchDeleteConfirm(c, pal, ids)
			return
		}
		a.renderBatchMoreRow(c, pal, batchMoreAction{
			key: "bm-del", title: "删除诗集",
			desc: "从书架移除所选诗集（保留已摘录散页文字）", titleClr: pal.Accent,
			onClick: func() { a.confirmBatchDelete = true },
		})
	})
}

func (a *AppUI) renderBatchMoreRow(c *ui.Context, pal theme.Palette, act batchMoreAction) {
	row := ui.Column(c.Key(act.key)).
		FillWidth().
		Padding(11, 13).
		Gap(3).
		Radius(9).
		Background(pal.Background).
		Border(0.75, pal.Border).
		Cursor(ui.CursorPointer)
	theme.ApplyPressScale(row, 0.985)
	row.Children(func() {
		ui.Text(c, act.title).Font(theme.FontSans).FontSize(13.5).Bold().TextColor(act.titleClr)
		ui.Text(c, act.desc).Font(theme.FontNote).FontSize(11.5).TextColor(pal.TextMuted)
	})
	if row.Clicked() {
		act.onClick()
	}
}

func (a *AppUI) renderBatchDeleteConfirm(c *ui.Context, pal theme.Palette, ids []string) {
	ui.Column(c.Key("bm-del-confirm")).
		FillWidth().
		Padding(11, 13).
		Gap(8).
		Radius(9).
		Background(pal.SurfaceMuted).
		Border(1, pal.Accent.Alpha(0.55)).
		Children(func() {
			ui.Textf(c, "确认删除这 %d 本诗集？", len(ids)).
				Font(theme.FontSans).FontSize(13).Bold().TextColor(pal.Accent)
			ui.Text(c, "已收藏的散页文字会保留；网盘原件可在桌面管理台或回收流程处理。").
				Font(theme.FontNote).FontSize(11.5).TextColor(pal.TextSecondary)
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.confirmBatchDelete = false
				}
				if ui.PrimaryButton(c, "确认删除").Clicked() {
					a.applyBatchDeleteBooksAsync(ids)
				}
			})
		})
}
