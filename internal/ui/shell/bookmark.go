// 文件：internal/ui/shell/bookmark.go
// 功能：书签模块的 shell 适配层：路由与落地页、控制器接线、增删改查与分类管理、
//       隐藏书签的密码库封存与解锁、限时分享服务、海报渲染与导出、首页每日推荐。
//       视图在同目录的 bookmarkview.go / bookmark_sidebar.go / bookmark_modal.go 里。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/platform/llm"
	"cc.banmao.portal/portal/internal/platform/poster"
	sharepkg "cc.banmao.portal/portal/internal/platform/share"
	"cc.banmao.portal/portal/internal/platform/systemauth"
	"cc.banmao.portal/portal/internal/service/bookmark"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// 书签模块的路由。
const (
	pathBookmarks = "/b/all"   // 全部书签（模块落地页）
	pathBookmark  = "/b/item/" // 单条书签详情前缀：/b/item/<id>
)

// bookmarkViewRoute 返回某个视图 / 分类筛选的列表路由：视图参数拼在 /b/{view}。
//
// 参数：
//   - view：domain.BookmarkView*；空按 all。
//
// 返回：列表路由。
func bookmarkViewRoute(view string) string {
	if view == "" {
		view = domain.BookmarkViewAll
	}
	return "/b/" + view
}

// bookmarkRoute 返回单条书签详情的路由。
//
// 参数：
//   - id：书签 ID。
//
// 返回：详情路由 /b/item/<id>。
func bookmarkRoute(id string) string { return pathBookmark + id }

// currentBookmarkID 返回当前路由所在的书签 ID；不在书签详情页时返回空串。
func (a *App) currentBookmarkID() string {
	rest, ok := strings.CutPrefix(a.router.Path(), pathBookmark)
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return ""
	}
	return rest
}

// currentBookmarkView 返回当前路由对应的列表视图；不在书签列表页时返回空串。
//
// 返回：domain.BookmarkView* 或空串。
func (a *App) currentBookmarkView() string {
	rest, ok := strings.CutPrefix(a.router.Path(), "/b/")
	if !ok || rest == "" || rest == "item" || strings.HasPrefix(rest, "item/") {
		return ""
	}
	if strings.Contains(rest, "/") {
		return ""
	}
	switch rest {
	case domain.BookmarkViewAll, domain.BookmarkViewFrequent,
		domain.BookmarkViewFavorite, domain.BookmarkViewHidden:
		return rest
	}
	return ""
}

// syncBookmarkView 把路由里的视图同步进控制器：进入 /b/{view} 时切换列表视图，
// 进入 /b/item/<id> 时保持当前视图并记住选中项。
func (a *App) syncBookmarkView() {
	ctl := a.bookmarkCtl
	if ctl == nil {
		return
	}
	if view := a.currentBookmarkView(); view != "" {
		ctl.List.View = view
		if view == domain.BookmarkViewHidden {
			a.ensureBookmarkGate()
		}
	}
	if id := a.currentBookmarkID(); id != "" {
		ctl.List.Selected = id
	}
	ctl.EnsureView()
}

// ensureBookmarkGate 在进入隐藏视图时检查门禁：已验证且未超时则直接展示；
// 否则回到未验证态，等待输入电脑密码。
func (a *App) ensureBookmarkGate() {
	g := &a.bookmarkCtl.Gate
	if g.Status == bookmarkstate.GateOpen && a.bookmarkCtl.GateExpired(time.Now()) {
		a.lockBookmarkGate("")
	}
	if g.Status == bookmarkstate.GateOpen {
		// 已验证：把已存在的隐藏书签从密码库读回，缺失的补读。
		a.openHiddenBookmarks()
		return
	}
	if g.Status != bookmarkstate.GateChecking {
		g.Status = bookmarkstate.GateIdle
	}
}

// checkBookmarkGate 在每帧检查门禁是否超时；超时则自动上锁并提示。
func (a *App) checkBookmarkGate() {
	if a.bookmarkCtl.Gate.Status == bookmarkstate.GateOpen && a.bookmarkCtl.GateExpired(time.Now()) {
		a.lockBookmarkGate("闲置超过 5 分钟，隐藏书签已重新上锁")
	}
}

// lockBookmarkGate 重新上锁隐藏视图：清空内存里的隐藏书签明文与门禁状态。
//
// 参数：
//   - reason：非空时给出提示。
func (a *App) lockBookmarkGate(reason string) {
	if a.bookmarkCtl != nil {
		a.bookmarkCtl.LockGate()
	}
	if a.store != nil {
		a.store.SealAllHiddenBookmarks()
	}
	if reason != "" {
		a.notify("隐藏书签已重新上锁（" + reason + "）")
	}
}

// submitBookmarkGate 提交电脑密码验证：后台调用 systemauth.Verify，
// 成功后读回隐藏书签密文并放行；失败把原因写回门禁状态。
func (a *App) submitBookmarkGate() {
	g := &a.bookmarkCtl.Gate
	if g.Status == bookmarkstate.GateChecking {
		return
	}
	password := g.Password
	if password == "" {
		g.Err = "请输入电脑密码"
		return
	}
	if a.systemAuth == nil || !a.systemAuth.Available() {
		g.Err = "当前平台不支持校验电脑密码"
		return
	}
	g.Status = bookmarkstate.GateChecking
	g.Err = ""
	a.invalidate()
	a.asyncRun(func() error {
		return a.systemAuth.Verify(password)
	}, func(err error) {
		after := &a.bookmarkCtl.Gate
		after.Password = ""
		if err != nil {
			after.Status = bookmarkstate.GateIdle
			switch {
			case errors.Is(err, systemauth.ErrWrongPassword):
				after.Err = "电脑密码不正确"
			case errors.Is(err, systemauth.ErrUnsupported):
				after.Err = "当前平台不支持校验电脑密码"
			default:
				after.Err = "暂时无法校验电脑密码，请重试"
			}
			a.invalidate()
			return
		}
		after.Status = bookmarkstate.GateOpen
		after.UnlockedAt = time.Now()
		after.Err = ""
		a.openHiddenBookmarks()
		a.invalidate()
	})
}

// openHiddenBookmarks 把全部隐藏书签的密文从密码库读回内存（解锁隐藏视图后调用）。
// 密码库未创建时隐藏书签直接存内存（无密文可读），这里跳过。
func (a *App) openHiddenBookmarks() {
	if a.store == nil {
		return
	}
	for _, b := range a.store.BookmarkList() {
		if !b.Hidden || b.URL != "" {
			continue // 非隐藏，或已经解密在内存里
		}
		raw, err := a.secrets.Get(storage.HiddenBookmarkRef(b.ID))
		if err != nil {
			continue // 密码库条目缺失：保留占位，列表里显示「无法读取」
		}
		sec, err := storage.DecodeBookmarkSecret(raw)
		if err != nil {
			continue
		}
		a.store.OpenHiddenBookmark(b.ID, sec)
	}
}

// persistBookmarks 把书签数据落盘；隐藏书签先封存敏感字段，保证磁盘永远没有明文。
// 若隐藏视图门禁仍处于已验证状态，落盘后把密文重新读回内存，界面继续显示已解锁内容。
func (a *App) persistBookmarks() bool {
	a.store.SealAllHiddenBookmarks()
	ok := a.persist()
	if a.bookmarkCtl != nil && a.bookmarkCtl.Gate.Status == bookmarkstate.GateOpen {
		a.openHiddenBookmarks()
	}
	return ok
}

// bookmarkBookmarksForView 返回当前视图下应显示的书签（已按视图 / 分类 / 搜索过滤）。
//
// 参数：
//   - hiddenOpen：隐藏视图门禁是否已通过。
//
// 返回：过滤后的书签副本。
func (a *App) bookmarkBookmarksForView(hiddenOpen bool) []domain.Bookmark {
	ctl := a.bookmarkCtl
	ctl.EnsureView()
	out := make([]domain.Bookmark, 0, len(a.store.BookmarkList()))
	for _, b := range a.store.BookmarkList() {
		if ctl.Matches(b, hiddenOpen) {
			out = append(out, b)
		}
	}
	return out
}

// bookmarkCounts 返回各视图与分类下的书签计数（侧栏徽标与概览用）。
//
// 返回：全部 / 常用 / 收藏 / 隐藏四个计数。
func (a *App) bookmarkCounts() (all, frequent, favorite, hidden int) {
	for _, b := range a.store.BookmarkList() {
		if b.Hidden {
			hidden++
			continue
		}
		all++
		if b.Frequent {
			frequent++
		}
		if b.Favorite {
			favorite++
		}
	}
	return
}

// activateBookmark 选中一条书签并打开它：卡片左键单击与各处的「打开」动作共用。
//
// 参数：
//   - id：书签 ID。
func (a *App) activateBookmark(id string) {
	a.bookmarkCtl.List.Selected = id
	a.openBookmark(id)
	a.invalidate()
}

// openBookmark 在应用内网页窗口打开一条书签，并记录访问次数与时间。
// 地址只放行 http/https（书签可能来自导入或备份恢复的数据）。
//
// 参数：
//   - id：书签 ID。
func (a *App) openBookmark(id string) {
	b, ok := a.store.BookmarkByID(id)
	if !ok {
		return
	}
	if b.Hidden && b.URL == "" {
		a.notifyError("隐藏书签尚未解锁，无法打开")
		return
	}
	url := b.URL
	if url == "" {
		return
	}
	if !isWebURL(url) {
		a.notifyError("只能打开 http/https 链接")
		return
	}
	a.openBookmarkWindow(*b, url)
	a.store.RecordBookmarkVisit(id, time.Now())
	a.persistBookmarks()
}

// bookmarkWebKey 返回书签在内置浏览器里的窗口复用键：同一条书签反复打开复用同一个窗口，
// 不同书签各有自己的窗口（与 account:<ID>、panel:<服务器ID>:<面板ID> 同一套约定）。
//
// 参数：
//   - id：书签 ID。
//
// 返回：窗口复用键。
func bookmarkWebKey(id string) string { return "bookmark:" + id }

// openBookmarkWindow 在应用内网页窗口打开书签地址（窗口按书签 ID 复用，标题用书签标题）。
//
// 参数：
//   - b：书签（取 ID 与标题）；
//   - url：已校验的 http/https 地址。
func (a *App) openBookmarkWindow(b domain.Bookmark, url string) {
	a.openWebWindow(bookmarkWebKey(b.ID), bookmarkTitle(b), url, nil)
}

// toggleBookmarkFlag 翻转书签的常用 / 收藏标记并落盘。
//
// 参数：
//   - id：书签 ID；
//   - frequent：true 翻转「常用」，false 翻转「收藏」。
func (a *App) toggleBookmarkFlag(id string, frequent bool) {
	ok := a.store.UpdateBookmark(id, func(b *domain.Bookmark) {
		if frequent {
			b.Frequent = !b.Frequent
		} else {
			b.Favorite = !b.Favorite
		}
	})
	if !ok {
		return
	}
	if a.persistBookmarks() {
		a.notifySuccess("已更新标记")
	}
}

// bookmarkCategoryOptions 返回分类下拉的选项：现有分类 + 末尾的「未分类」占位。
//
// 返回：选项文案列表与对应值列表（一一对应，首项为空值表示不分类）。
func (a *App) bookmarkCategoryOptions() (names, values []string) {
	names = []string{"未分类"}
	values = []string{""}
	for _, c := range a.store.BookmarkCategories() {
		names = append(names, c)
		values = append(values, c)
	}
	return names, values
}

// openBookmarkCreate 打开新建书签弹层：草稿清空，默认选中当前分类。
func (a *App) openBookmarkCreate(hidden bool) {
	ed := &a.bookmarkCtl.Editor
	*ed = bookmarkstate.EditorState{
		Open:     true,
		Category: a.bookmarkCtl.List.Category,
		Hidden:   hidden,
	}
	a.invalidate()
}

// openBookmarkEdit 打开编辑书签弹层：把现有书签的字段复制进草稿。
//
// 参数：
//   - id：书签 ID。
func (a *App) openBookmarkEdit(id string) {
	b, ok := a.store.BookmarkByID(id)
	if !ok {
		return
	}
	if b.Hidden && b.URL == "" {
		a.notifyError("隐藏书签尚未解锁，无法编辑")
		return
	}
	ed := &a.bookmarkCtl.Editor
	*ed = bookmarkstate.EditorState{
		Open:     true,
		ID:       b.ID,
		URL:      b.URL,
		Title:    b.Title,
		Summary:  b.Summary,
		Category: b.Category,
		Frequent: b.Frequent,
		Favorite: b.Favorite,
		Hidden:   b.Hidden,
	}
	a.invalidate()
}

// closeBookmarkEditor 关闭书签编辑弹层并清空草稿。
func (a *App) closeBookmarkEditor() {
	a.bookmarkCtl.Editor = bookmarkstate.EditorState{}
	a.invalidate()
}

// bookmarkEditorCategory 把编辑草稿的分类下拉与「新建分类」输入解析成最终分类值。
//
// 返回：最终分类名（已归一化，可能为空）。
func (a *App) bookmarkEditorCategory() string {
	ed := &a.bookmarkCtl.Editor
	if name := domain.NormalizeCategoryName(ed.NewCategory); name != "" {
		return name
	}
	return domain.NormalizeCategoryName(ed.Category)
}

// submitBookmarkEditor 提交新建 / 编辑弹层的草稿。
// 隐藏书签需要密码库可用：写入时把敏感字段以密文存进密码库，再用占位替换内存明文；
// 普通书签直接写存储。校验失败的提示写回弹层 Err。
func (a *App) submitBookmarkEditor() {
	ed := &a.bookmarkCtl.Editor
	ed.Err = ""
	rawURL := strings.TrimSpace(ed.URL)
	if rawURL == "" {
		ed.Err = "请填写书签地址"
		return
	}
	normURL, err := domain.NormalizeBookmarkURL(rawURL)
	if err != nil {
		ed.Err = bookmarkURLErrText(err)
		return
	}
	category := a.bookmarkEditorCategory()
	if runes := []rune(category); len(runes) > domain.MaxCategoryName {
		ed.Err = "分类名不能超过 32 个字符"
		return
	}
	editing := ed.ID != ""
	// 编辑隐藏书签时，若密码库尚未解锁，需先解锁密码库才能写入密文。
	if ed.Hidden {
		if err := a.hiddenBookmarkWritable(); err != nil {
			ed.Err = err.Error()
			return
		}
	}
	var saved *domain.Bookmark
	if editing {
		existing, ok := a.store.BookmarkByID(ed.ID)
		if !ok {
			ed.Err = "书签不存在或已被删除"
			return
		}
		wasHidden := existing.Hidden
		if wasHidden && !ed.Hidden {
			// 移出隐藏：解锁态下已解密，转为普通书签并清掉密码库密文。
			a.store.UpdateBookmark(ed.ID, func(b *domain.Bookmark) {
				b.Hidden = false
				b.URL, b.Title, b.Summary = normURL, strings.TrimSpace(ed.Title), strings.TrimSpace(ed.Summary)
				b.Category = category
				b.Frequent, b.Favorite = ed.Frequent, ed.Favorite
			})
			a.deleteSecrets([]string{storage.HiddenBookmarkRef(ed.ID)})
			saved, _ = a.store.BookmarkByID(ed.ID)
		} else if !wasHidden && ed.Hidden {
			// 移入隐藏：先移除普通书签再以隐藏书签重新写入，保证密文流程一致。
			title, summary := strings.TrimSpace(ed.Title), strings.TrimSpace(ed.Summary)
			frequent, favorite := ed.Frequent, ed.Favorite
			oldURL := existing.URL
			a.store.RemoveBookmark(ed.ID)
			created, addErr := a.store.AddHiddenBookmark(domain.Bookmark{
				ID: ed.ID, URL: normURL, Title: title, Summary: summary,
				Category: category, Frequent: frequent, Favorite: favorite,
			})
			if addErr != nil {
				// 回滚：把原书签按旧地址写回，避免丢数据。
				if _, rollbackErr := a.store.AddBookmark(domain.Bookmark{
					ID: ed.ID, URL: oldURL, Title: title, Summary: summary,
					Category: category, Frequent: frequent, Favorite: favorite,
				}); rollbackErr != nil {
					a.notifyError("更新书签失败：" + bookmarkURLErrText(addErr))
				}
				ed.Err = bookmarkURLErrText(addErr)
				return
			}
			if err := a.sealHiddenBookmark(created.ID); err != nil {
				ed.Err = "写入密码库失败：" + err.Error()
				return
			}
			saved = created
		} else {
			// 隐藏状态不变：普通书签走常规更新；隐藏书签同步密文后再更新内存。
			if ed.Hidden {
				if err := a.updateHiddenBookmarkSecret(ed.ID, domain.BookmarkSecret{
					URL: normURL, Title: strings.TrimSpace(ed.Title),
					Summary: strings.TrimSpace(ed.Summary), Category: category,
				}); err != nil {
					ed.Err = "写入密码库失败：" + err.Error()
					return
				}
			}
			dup := false
			if other, ok := a.store.BookmarkByURL(normURL); ok && other.ID != ed.ID {
				dup = true
			}
			if dup {
				ed.Err = bookmarkURLErrText(domain.ErrBookmarkDuplicate)
				return
			}
			if ed.Hidden {
				a.store.UpdateBookmark(ed.ID, func(b *domain.Bookmark) {
					b.Hidden = true
					b.URL, b.Title, b.Summary = normURL, strings.TrimSpace(ed.Title), strings.TrimSpace(ed.Summary)
					b.Category = category
					b.Frequent, b.Favorite = ed.Frequent, ed.Favorite
				})
				a.store.SealHiddenBookmark(ed.ID)
			} else {
				a.store.UpdateBookmark(ed.ID, func(b *domain.Bookmark) {
					b.URL = normURL
					b.Title, b.Summary, b.Category = strings.TrimSpace(ed.Title), strings.TrimSpace(ed.Summary), category
					b.Frequent, b.Favorite = ed.Frequent, ed.Favorite
				})
			}
			saved, _ = a.store.BookmarkByID(ed.ID)
		}
	} else {
		item := domain.Bookmark{
			URL: normURL, Title: strings.TrimSpace(ed.Title), Summary: strings.TrimSpace(ed.Summary),
			Category: category, Frequent: ed.Frequent, Favorite: ed.Favorite,
		}
		if ed.Hidden {
			created, addErr := a.store.AddHiddenBookmark(item)
			if addErr != nil {
				ed.Err = bookmarkURLErrText(addErr)
				return
			}
			if err := a.sealHiddenBookmark(created.ID); err != nil {
				ed.Err = "写入密码库失败：" + err.Error()
				return
			}
			saved = created
		} else {
			created, addErr := a.store.AddBookmark(item)
			if addErr != nil {
				ed.Err = bookmarkURLErrText(addErr)
				return
			}
			saved = created
		}
	}
	if saved == nil {
		ed.Err = "保存失败，请重试"
		return
	}
	a.closeBookmarkEditor()
	if a.persistBookmarks() {
		if editing {
			a.notifySuccess("已保存书签")
		} else {
			a.notifySuccess("已添加书签")
		}
	}
}

// bookmarkURLErrText 把书签校验错误映射成界面文案。
//
// 参数：
//   - err：书签校验 / 存储错误。
//
// 返回：中文提示。
func bookmarkURLErrText(err error) string {
	switch {
	case errors.Is(err, domain.ErrBookmarkURLEmpty):
		return "请填写书签地址"
	case errors.Is(err, domain.ErrBookmarkURLScheme):
		return "只支持 http / https 链接"
	case errors.Is(err, domain.ErrBookmarkDuplicate):
		return "这个地址已经在书签里了"
	case errors.Is(err, domain.ErrBookmarkNotFound):
		return "书签不存在或已被删除"
	default:
		return "操作失败：" + err.Error()
	}
}

// hiddenBookmarkWritable 检查隐藏书签能否写入密文：需要密码已保存可用。
//
// 返回：能够写入时返回 nil；否则返回给用户看的原因。
func (a *App) hiddenBookmarkWritable() error {
	if a.secrets == nil || !a.secrets.Available() {
		return errors.New("当前环境没有可用的密码存储，无法保存隐藏书签")
	}
	if a.vaultLocked() {
		return errors.New("密码库已锁定，请先在设置 → 密码库中解锁后再保存隐藏书签")
	}
	return nil
}

// sealHiddenBookmark 把隐藏书签的敏感字段写入密码存储，并清空内存明文。
//
// 参数：
//   - id：书签 ID。
//
// 返回：写入密码存储失败时的错误。
func (a *App) sealHiddenBookmark(id string) error {
	b, ok := a.store.BookmarkByID(id)
	if !ok {
		return domain.ErrBookmarkNotFound
	}
	raw, err := storage.EncodeBookmarkSecret(b.Sensitive())
	if err != nil {
		return err
	}
	if err := a.secrets.Set(storage.HiddenBookmarkRef(id), raw); err != nil {
		// 写入失败：回滚刚创建的书签，避免磁盘上残留明文占位。
		a.store.RemoveBookmark(id)
		return err
	}
	a.store.SealHiddenBookmark(id)
	return nil
}

// updateHiddenBookmarkSecret 更新隐藏书签的密文。
func (a *App) updateHiddenBookmarkSecret(id string, sec domain.BookmarkSecret) error {
	raw, err := storage.EncodeBookmarkSecret(sec)
	if err != nil {
		return err
	}
	return a.secrets.Set(storage.HiddenBookmarkRef(id), raw)
}

// askRemoveBookmark 二次确认后删除一条书签，并清理它的分享记录与密码库密文。
//
// 参数：
//   - id：书签 ID。
func (a *App) askRemoveBookmark(id string) {
	b, ok := a.store.BookmarkByID(id)
	if !ok {
		return
	}
	title := b.DisplayTitle()
	a.askConfirm("删除书签", "确定删除「"+title+"」吗？它的分享链接也会一并失效。", "删除", func() {
		if !a.removeBookmark(id) {
			return
		}
		a.notify("已删除书签")
	})
}

// removeBookmark 删除一条书签：清理分享与隐藏书签密文，落盘并重绘。
//
// 参数：
//   - id：书签 ID。
//
// 返回：找到并删除返回 true。
func (a *App) removeBookmark(id string) bool {
	b, ok := a.store.BookmarkByID(id)
	if !ok {
		return false
	}
	hidden := b.Hidden
	if !a.store.RemoveBookmark(id) {
		return false
	}
	if hidden {
		a.deleteSecrets([]string{storage.HiddenBookmarkRef(id)})
	}
	if a.bookmarkCtl.List.Selected == id {
		a.bookmarkCtl.List.Selected = ""
	}
	if a.bookmarkCtl.Poster.BookmarkID == id {
		a.bookmarkCtl.Poster = bookmarkstate.PosterState{}
	}
	if a.bookmarkCtl.Share.BookmarkID == id {
		a.bookmarkCtl.Share = bookmarkstate.ShareState{}
	}
	a.persistBookmarks()
	a.invalidate()
	return true
}

// addBookmarkCategoryFromDraft 提交侧栏「新建分类」输入框：空名或重名时不追加。
func (a *App) addBookmarkCategoryFromDraft() {
	name := domain.NormalizeCategoryName(a.bookmarkCtl.Special.CategoryDraft)
	if name == "" {
		return
	}
	if !a.store.AddBookmarkCategory(name) {
		a.notifyWarn("分类已存在，换个名字试试")
		return
	}
	a.bookmarkCtl.Special.CategoryDraft = ""
	a.bookmarkCtl.Special.NewCategory = false
	a.persistBookmarks()
	a.invalidate()
}

// askRemoveBookmarkCategory 二次确认后移除分类：该分类下的书签回到「未分类」。
//
// 参数：
//   - name：分类名。
func (a *App) askRemoveBookmarkCategory(name string) {
	n := 0
	for _, b := range a.store.BookmarkList() {
		if b.Category == name {
			n++
		}
	}
	msg := "确定移除分类「" + name + "」吗？"
	if n > 0 {
		msg = "确定移除分类「" + name + "」吗？其中 " + strconvItoa(n) + " 条书签会回到「未分类」，书签本身不会删除。"
	}
	a.askConfirm("移除分类", msg, "移除", func() {
		if !a.store.RemoveBookmarkCategory(name) {
			return
		}
		if a.bookmarkCtl.List.Category == name {
			a.bookmarkCtl.List.Category = ""
		}
		a.persistBookmarks()
		a.invalidate()
	})
}

// strconvItoa 是 strconv.Itoa 的短别名，避免本文件重复导入 strconv 只为一处使用。
func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// ensureShareServer 确保内置分享服务已启动并返回它的指针。
// 未启动时按设置里的端口（0 表示随机空闲端口）在 127.0.0.1 上监听。
//
// 返回：分享服务实例与错误。
func (a *App) ensureShareServer() (*sharepkg.Server, error) {
	if a.shareSrv == nil {
		a.shareSrv = sharepkg.New(shareResolver{app: a})
	}
	if a.shareSrv.Running() {
		return a.shareSrv, nil
	}
	port := a.store.Settings().Bookmarks.SharePort
	if _, err := a.shareSrv.Start("", port); err != nil {
		return nil, err
	}
	return a.shareSrv, nil
}

// stopShareServer 停止内置分享服务；未启动时是空操作。
func (a *App) stopShareServer() {
	if a.shareSrv != nil {
		a.shareSrv.Stop()
	}
}

// shareResolver 把分享 token 的解析接到存储的限时分享记录上。
type shareResolver struct {
	app *App
}

// Resolve 按 token 查分享记录并校验撤销 / 次数 / 过期；通过则返回展示内容。
//
// 参数：
//   - token：分享令牌；
//   - now：当前时间。
//
// 返回：展示内容；无效 / 失效时返回 share.ErrNotFound / share.ErrGone。
func (r shareResolver) Resolve(token string, now time.Time) (sharepkg.Target, error) {
	sh, b, err := r.app.store.ResolveBookmarkShare(token, now)
	if err != nil {
		if errors.Is(err, domain.ErrShareInvalid) {
			return sharepkg.Target{}, sharepkg.ErrNotFound
		}
		return sharepkg.Target{}, sharepkg.ErrGone
	}
	t := sharepkg.Target{
		Title:     b.DisplayTitle(),
		Summary:   b.Summary,
		Category:  b.Category,
		URL:       b.URL,
		ExpiresAt: sh.ExpiresAt,
		Visits:    sh.Visits,
		MaxVisits: sh.MaxVisits,
	}
	// 分享访问也算一次书签访问：记下访问时间与次数并落盘（不改敏感字段，可安全写盘）。
	r.app.store.RecordBookmarkVisit(b.ID, now)
	// 落盘失败不影响本次访问的页面展示。
	_ = r.app.svc.Persist()
	return t, nil
}

// openShareModal 打开限时分享弹层：默认有效期与次数取自设置。
//
// 参数：
//   - id：要分享的书签 ID。
func (a *App) openShareModal(id string) {
	if _, ok := a.store.BookmarkByID(id); !ok {
		return
	}
	s := a.store.Settings().Bookmarks
	*a.shareCtl() = bookmarkstate.ShareState{
		Open:       true,
		BookmarkID: id,
		TTLMinutes: s.EffectiveShareTTL(),
		MaxVisits:  s.EffectiveShareMaxVisits(),
	}
	a.invalidate()
}

// shareCtl 返回书签控制器里的分享状态指针。
func (a *App) shareCtl() *bookmarkstate.ShareState { return &a.bookmarkCtl.Share }

// createBookmarkShare 为弹层里的书签生成一条新的限时分享，并填入可复制链接。
func (a *App) createBookmarkShare() {
	sh := a.shareCtl()
	if !sh.Open || sh.BookmarkID == "" {
		return
	}
	b, ok := a.store.BookmarkByID(sh.BookmarkID)
	if !ok {
		sh.Err = "书签不存在或已被删除"
		return
	}
	if b.Hidden && b.URL == "" {
		sh.Err = "隐藏书签尚未解锁，无法分享"
		return
	}
	srv, err := a.ensureShareServer()
	if err != nil {
		sh.Err = "启动分享服务失败：" + err.Error()
		return
	}
	ttl := time.Duration(sh.TTLMinutes) * time.Minute
	created, err := a.store.AddBookmarkShare(sh.BookmarkID, ttl, sh.MaxVisits)
	if err != nil {
		sh.Err = bookmarkURLErrText(err)
		return
	}
	urls := srv.URLs(created.Token)
	sh.Token = created.Token
	sh.Err = ""
	sh.Link = ""
	if len(urls) > 0 {
		sh.Link = urls[0]
	}
	a.persistBookmarks()
	a.notifySuccess("已生成分享链接")
}

// revokeBookmarkShare 让指定分享链接提前失效。
//
// 参数：
//   - token：分享令牌。
func (a *App) revokeBookmarkShare(token string) {
	if !a.store.RevokeBookmarkShare(token) {
		return
	}
	if a.shareCtl().Token == token {
		a.shareCtl().Link = ""
	}
	a.persistBookmarks()
	a.notify("分享链接已提前失效")
}

// shareURLs 返回某个分享令牌当前可用的全部链接（本机 + 局域网）。
//
// 参数：
//   - token：分享令牌。
//
// 返回：链接列表；服务未启动时为空。
func (a *App) shareURLs(token string) []string {
	if a.shareSrv == nil || !a.shareSrv.Running() {
		return nil
	}
	return a.shareSrv.URLs(token)
}

// shareLink 返回某个分享令牌的主链接（第一个可用链接）；没有时返回空串。
func (a *App) shareLink(token string) string {
	if urls := a.shareURLs(token); len(urls) > 0 {
		return urls[0]
	}
	return ""
}

// openPosterModal 打开海报预览弹层并异步渲染 PNG。
//
// 参数：
//   - id：书签 ID；
//   - copyText：海报里引用的推荐文案（可空）。
func (a *App) openPosterModal(id, copyText string) {
	b, ok := a.store.BookmarkByID(id)
	if !ok {
		return
	}
	if b.Hidden && b.URL == "" {
		a.notifyError("隐藏书签尚未解锁，无法生成海报")
		return
	}
	p := &a.bookmarkCtl.Poster
	p.Seq++
	seq := p.Seq
	*p = bookmarkstate.PosterState{
		Open: true, BookmarkID: id, CopyWith: copyText, Rendering: true, Seq: seq,
	}
	card := bookmark.PosterCard(*b, copyText, time.Now())
	a.invalidate()
	a.asyncRun(func() error {
		data, err := poster.Render(card)
		if err != nil {
			return err
		}
		p.Data = data
		bm, decErr := ui.DecodeBitmap(data)
		if decErr != nil {
			return decErr
		}
		p.Bitmap = bm
		return nil
	}, func(err error) {
		if a.bookmarkCtl.Poster.Seq != seq {
			return // 已关闭或已被新请求取代
		}
		a.bookmarkCtl.Poster.Rendering = false
		if err != nil {
			a.bookmarkCtl.Poster.Err = "生成海报失败：" + err.Error()
		}
		a.invalidate()
	})
}

// closePosterModal 关闭海报预览弹层并丢弃缓存。
func (a *App) closePosterModal() {
	a.bookmarkCtl.Poster.Seq++
	a.bookmarkCtl.Poster = bookmarkstate.PosterState{Seq: a.bookmarkCtl.Poster.Seq}
	a.invalidate()
}

// exportBookmarkPoster 把当前海报图片另存为 PNG 文件（默认保存在导出目录下）。
// 主线程取快照 → 后台弹另存为并写文件 → 成功后提示并提供「打开所在文件夹」。
func (a *App) exportBookmarkPoster() {
	p := &a.bookmarkCtl.Poster
	if len(p.Data) == 0 || p.BookmarkID == "" {
		return
	}
	data := append([]byte(nil), p.Data...)
	name := "bookmark"
	if b, ok := a.store.BookmarkByID(p.BookmarkID); ok {
		name = posterFileSlug(b.DisplayTitle())
	}
	saver := a.fileSaver
	a.asyncRun(func() error {
		path, err := saver.SaveFile("导出书签海报", name+".png")
		if err != nil {
			return err
		}
		if path == "" {
			return nil // 用户取消
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return err
		}
		dir := filepath.Dir(path)
		a.postMain(func() {
			a.notifyAction("海报已导出："+filepath.Base(path), "打开所在文件夹", func() { a.openIn(dock.KindFinder, dir) })
		})
		return nil
	}, func(err error) {
		if err != nil {
			a.notifyError("导出海报失败：" + err.Error())
		}
	})
}

// posterFileSlug 把书签标题转成适合文件名的安全片段（去掉路径分隔符与空白）。
func posterFileSlug(title string) string {
	title = strings.TrimSpace(title)
	var b strings.Builder
	for _, r := range title {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', '\n', '\r', '\t':
			continue
		}
		b.WriteRune(r)
		if b.Len() >= 40 {
			break
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "bookmark"
	}
	return out
}

// todayBookmarkRecommend 生成 / 读取今日书签推荐：当天已有缓存直接返回；
// 否则在后台调用推荐服务（大模型优先、失败降级离线），完成后写回缓存并重绘。
//
// 返回：当天已有的推荐缓存与 true；正在生成或尚无缓存时返回零值与 false。
func (a *App) todayBookmarkRecommend() (domain.DailyRecommend, bool) {
	date := workstate.TodayStr()
	if rec, ok := a.store.DailyRecommend(date); ok {
		return rec, true
	}
	r := &a.bookmarkCtl.Recommend
	if r.Generating && r.Date == date {
		return domain.DailyRecommend{}, false
	}
	// 采集快照（主线程），后台生成。数据库里的隐藏书签通常是封存占位（URL 为空），
	// 不参与推荐；已解锁时内存里有明文，可在后台安全读取副本。
	existing := make([]domain.Bookmark, 0, len(a.store.BookmarkList()))
	for _, b := range a.store.BookmarkList() {
		if b.URL == "" {
			continue // 未解锁的隐藏占位不参与推荐
		}
		existing = append(existing, b)
	}
	cats := append([]string(nil), a.store.BookmarkCategories()...)
	in := bookmark.Input{Date: date, Existing: existing, Categories: cats}
	rec := a.newRecommender()
	r.Generating = true
	r.Date = date
	r.Seq++
	seq := r.Seq
	r.Error = ""
	var result domain.DailyRecommend
	a.asyncRun(func() error {
		result = rec.Generate(context.Background(), in)
		return nil
	}, func(error) {
		state := &a.bookmarkCtl.Recommend
		if state.Seq != seq {
			return // 已有更新的请求
		}
		state.Generating = false
		a.store.SaveDailyRecommend(result)
		if err := a.svc.Persist(); err != nil {
			state.Error = "推荐已生成，但保存失败：" + err.Error()
		}
		a.invalidate()
	})
	return domain.DailyRecommend{}, false
}

// newLLMClient 根据当前大模型设置构造 OpenAI 兼容客户端：仅当已启用、地址与模型名
// 齐全、密码存储可用且未锁定、且保存了非空 API Key 时返回客户端，否则返回 nil。
// 每日推荐与书签自动识别共用同一门槛，保证「是否真的调用大模型」只有一处判定。
func (a *App) newLLMClient() *llm.Client {
	settings := a.store.Settings().LLM.Normalize()
	if !settings.Configured() || a.secrets == nil || !a.secrets.Available() {
		return nil
	}
	if a.vaultLocked() {
		return nil
	}
	key, err := a.secrets.Get(domain.LLMSecretRef)
	if err != nil || strings.TrimSpace(key) == "" {
		return nil
	}
	return llm.New(settings.Endpoint, settings.Model, key, a.llmHTTP, 20*time.Second)
}

// newRecommender 根据当前大模型设置构造推荐生成器：未启用 / 未配置 / 无 Key 时返回
// 不带客户端的离线生成器；配置齐全时用同一门槛构造的客户端。
func (a *App) newRecommender() *bookmark.Recommender {
	return bookmark.NewRecommender(a.newLLMClient())
}

// refreshTodayRecommend 手动触发一次今日推荐的重新生成（忽略已有缓存）。
func (a *App) refreshTodayRecommend() {
	date := workstate.TodayStr()
	a.store.RemoveDailyRecommend(date)
	a.bookmarkCtl.Recommend.Generating = false // 允许强制重跑；旧请求由 Seq 丢弃
	a.todayBookmarkRecommend()
	a.invalidate()
}

// recommendByDate 返回指定日期的推荐缓存；没有时返回零值与 false。
func (a *App) recommendByDate(date string) (domain.DailyRecommend, bool) {
	return a.store.DailyRecommend(date)
}
