// 文件：internal/storage/bookmark_test.go
// 功能：书签存储测试：分类维护、书签增删改查与去重、隐藏书签密文封存 / 解锁、
//       分享 token 校验 / 撤销 / 次数、每日推荐缓存覆盖与裁剪、密码引用清点。
// 作者：Portal
// 日期：2026-12-31

package storage

import (
	"errors"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// newBookmarkStore 构造带书签能力的临时存储。
func newBookmarkStore(t *testing.T) *Store {
	t.Helper()
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

// TestBookmarkCategories 验证分类的新增、重名拒绝、改名与移除（书签分类被清空）。
func TestBookmarkCategories(t *testing.T) {
	s := newBookmarkStore(t)
	if !s.AddBookmarkCategory(" 工作 ") || s.AddBookmarkCategory("工作") || s.AddBookmarkCategory("  ") {
		t.Fatalf("分类新增与重名校验异常：%v", s.BookmarkCategories())
	}
	s.AddBookmarkCategory("工具")
	b, err := s.AddBookmark(domain.Bookmark{URL: "https://go.dev", Category: "工具", Title: "Go"})
	if err != nil {
		t.Fatalf("AddBookmark: %v", err)
	}
	if !s.RenameBookmarkCategory("工具", "开发") {
		t.Fatal("改名应成功")
	}
	if got, _ := s.BookmarkByID(b.ID); got.Category != "开发" {
		t.Errorf("改名应同步书签分类，得到 %q", got.Category)
	}
	if s.RenameBookmarkCategory("开发", "工作") || s.RenameBookmarkCategory("不存在", "x") {
		t.Error("重名或旧名不存在应拒绝")
	}
	if !s.RemoveBookmarkCategory("开发") {
		t.Fatal("移除应成功")
	}
	if got, _ := s.BookmarkByID(b.ID); got.Category != "" {
		t.Errorf("移除分类应清空书签分类，得到 %q", got.Category)
	}
	if s.RemoveBookmarkCategory("开发") {
		t.Error("重复移除应返回 false")
	}
	s.EnsureBookmarkCategories("阅读", "工作", "")
	if len(s.BookmarkCategories()) != 2 {
		t.Errorf("Ensure 后应有 2 个分类：%v", s.BookmarkCategories())
	}
}

// TestBookmarkCRUD 验证书签增删改查、地址校验、去重与访问记录。
func TestBookmarkCRUD(t *testing.T) {
	s := newBookmarkStore(t)
	if _, err := s.AddBookmark(domain.Bookmark{URL: "javascript:alert(1)"}); !errors.Is(err, domain.ErrBookmarkURLScheme) {
		t.Errorf("非法协议应报错：%v", err)
	}
	b, err := s.AddBookmark(domain.Bookmark{URL: "example.com/a", Title: "示例"})
	if err != nil {
		t.Fatalf("AddBookmark: %v", err)
	}
	if b.ID == "" || b.URL != "https://example.com/a" || b.Title != "示例" {
		t.Errorf("写入结果异常：%+v", b)
	}
	if _, err := s.AddBookmark(domain.Bookmark{URL: "https://EXAMPLE.com/a/#x"}); !errors.Is(err, domain.ErrBookmarkDuplicate) {
		t.Errorf("重复地址应报错：%v", err)
	}
	if !s.UpdateBookmark(b.ID, func(x *domain.Bookmark) { x.Favorite = true; x.Category = "新分类" }) {
		t.Fatal("UpdateBookmark 应成功")
	}
	if got, _ := s.BookmarkByID(b.ID); !got.Favorite || got.Category != "新分类" {
		t.Errorf("更新未生效：%+v", got)
	}
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	if !s.RecordBookmarkVisit(b.ID, now) {
		t.Fatal("访问记录应成功")
	}
	got, _ := s.BookmarkByID(b.ID)
	if got.VisitCount != 1 || !got.VisitedAt.Equal(now) {
		t.Errorf("访问记录异常：%+v", got)
	}
	if s.RecordBookmarkVisit("nope", now) || s.UpdateBookmark("nope", func(*domain.Bookmark) {}) {
		t.Error("未知 ID 应返回 false")
	}
	if !s.RemoveBookmark(b.ID) || s.RemoveBookmark(b.ID) {
		t.Error("删除应成功一次")
	}
	if len(s.BookmarkList()) != 0 {
		t.Errorf("删除后列表应为空：%+v", s.BookmarkList())
	}
}

// TestHiddenBookmarkSealOpen 验证隐藏书签的封存（清空明文）、解锁写回与批量封存。
func TestHiddenBookmarkSealOpen(t *testing.T) {
	s := newBookmarkStore(t)
	hb, err := s.AddHiddenBookmark(domain.Bookmark{
		URL: "https://secret.example.com", Title: "秘密", Summary: "摘要", Category: "私密",
	})
	if err != nil {
		t.Fatalf("AddHiddenBookmark: %v", err)
	}
	if !hb.Hidden || hb.URL == "" {
		t.Fatalf("新增时敏感字段应暂存内存：%+v", hb)
	}
	sec := hb.Sensitive()
	raw, err := EncodeBookmarkSecret(sec)
	if err != nil || raw == "" {
		t.Fatalf("EncodeBookmarkSecret: %v", err)
	}
	if !s.SealHiddenBookmark(hb.ID) {
		t.Fatal("封存应成功")
	}
	got, _ := s.BookmarkByID(hb.ID)
	if got.URL != "" || got.Title != "" || !got.Hidden {
		t.Errorf("封存后敏感字段应为空：%+v", got)
	}
	// 未解锁的占位记录不带 URL，不会误判为重复（可在解锁后由界面另行提示）
	plain, err := s.AddBookmark(domain.Bookmark{URL: "https://secret.example.com"})
	if err != nil {
		t.Fatalf("封存后的隐藏占位不应阻断普通书签：%v", err)
	}
	if !s.RemoveBookmark(plain.ID) {
		t.Fatal("清理临时书签失败")
	}
	dec, err := DecodeBookmarkSecret(raw)
	if err != nil || dec.Title != "秘密" {
		t.Fatalf("DecodeBookmarkSecret: %+v %v", dec, err)
	}
	if !s.OpenHiddenBookmark(hb.ID, dec) {
		t.Fatal("解锁写回应成功")
	}
	got, _ = s.BookmarkByID(hb.ID)
	if got.URL != "https://secret.example.com" || got.Title != "秘密" || !got.Hidden {
		t.Errorf("写回后应还原且保持隐藏标记：%+v", got)
	}
	// 已解锁的隐藏书签参与 URL 去重；新增同名隐藏书签应拒绝
	if _, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com"}); !errors.Is(err, domain.ErrBookmarkDuplicate) {
		t.Errorf("同地址隐藏书签应判重：%v", err)
	}
	if n := s.SealAllHiddenBookmarks(); n != 1 {
		t.Errorf("应封存 1 条，得到 %d", n)
	}
	if got, _ := s.BookmarkByID(hb.ID); got.URL != "" {
		t.Errorf("批量封存后应为空：%+v", got)
	}
	if s.SealAllHiddenBookmarks() != 0 {
		t.Error("重复封存应为 0")
	}
	if _, err := DecodeBookmarkSecret(" "); err == nil {
		t.Error("空密文应报错")
	}
	if _, err := DecodeBookmarkSecret("{"); err == nil {
		t.Error("损坏密文应报错")
	}
	if s.OpenHiddenBookmark("nope", dec) || s.SealHiddenBookmark("nope") {
		t.Error("未知 ID 应返回 false")
	}
}

// TestBookmarkShares 验证分享 token 创建、校验、过期、次数与撤销。
func TestBookmarkShares(t *testing.T) {
	s := newBookmarkStore(t)
	b, _ := s.AddBookmark(domain.Bookmark{URL: "https://a.com"})
	now := time.Now()

	if _, err := s.AddBookmarkShare("nope", time.Hour, 0); !errors.Is(err, domain.ErrBookmarkNotFound) {
		t.Errorf("书签不存在应报错：%v", err)
	}
	sh, err := s.AddBookmarkShare(b.ID, time.Hour, 2)
	if err != nil || len(sh.Token) < 32 {
		t.Fatalf("AddBookmarkShare: %+v %v", sh, err)
	}
	if sh.ExpiresAt.IsZero() || sh.MaxVisits != 2 {
		t.Errorf("分享参数异常：%+v", sh)
	}
	// 首次访问成功并计数
	got, gotB, err := s.ResolveBookmarkShare(sh.Token, now)
	if err != nil || got.Visits != 1 || gotB.ID != b.ID {
		t.Fatalf("首次访问异常：%+v %v", got, err)
	}
	if _, _, err := s.ResolveBookmarkShare(sh.Token, now); err != nil {
		t.Fatalf("第二次访问异常：%v", err)
	}
	if _, _, err := s.ResolveBookmarkShare(sh.Token, now); !errors.Is(err, domain.ErrShareExhausted) {
		t.Errorf("次数用完应报 ErrShareExhausted：%v", err)
	}
	// 过期
	sh2, _ := s.AddBookmarkShare(b.ID, time.Minute, 0)
	if _, _, err := s.ResolveBookmarkShare(sh2.Token, now.Add(48*time.Hour)); !errors.Is(err, domain.ErrShareExpired) {
		t.Errorf("过期应报 ErrShareExpired：%v", err)
	}
	// 撤销
	sh3, _ := s.AddBookmarkShare(b.ID, 0, 0)
	if !s.RevokeBookmarkShare(sh3.Token) || s.RevokeBookmarkShare(sh3.Token) {
		t.Error("撤销应成功一次")
	}
	if _, _, err := s.ResolveBookmarkShare(sh3.Token, now); !errors.Is(err, domain.ErrShareInvalid) {
		t.Errorf("撤销后应报 ErrShareInvalid：%v", err)
	}
	if _, _, err := s.ResolveBookmarkShare("nope", now); !errors.Is(err, domain.ErrShareInvalid) {
		t.Errorf("未知 token 应报 ErrShareInvalid：%v", err)
	}
	if len(s.SharesOfBookmark(b.ID)) != 3 {
		t.Errorf("应有 3 条分享：%+v", s.SharesOfBookmark(b.ID))
	}
	if len(s.BookmarkShares()) != 3 {
		t.Errorf("全部分享应为 3 条")
	}
	// 删除书签一并清掉分享
	if !s.RemoveBookmark(b.ID) {
		t.Fatal("删除失败")
	}
	if len(s.BookmarkShares()) != 0 {
		t.Errorf("删除书签应清掉分享：%+v", s.BookmarkShares())
	}
}

// TestDailyRecommendCache 验证每日推荐缓存：同日覆盖、按日命中、超出上限裁剪。
func TestDailyRecommendCache(t *testing.T) {
	s := newBookmarkStore(t)
	base := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for i := 0; i < domain.MaxDailyRecommends+5; i++ {
		day := base.AddDate(0, 0, i)
		s.SaveDailyRecommend(domain.DailyRecommend{
			Date: day.Format("2006-01-02"), AddedTitle: "A", NewTitle: "N",
			GeneratedAt: day,
		})
	}
	if got := len(s.Bookmarks().Recommends); got != domain.MaxDailyRecommends {
		t.Fatalf("应只保留最近 %d 条，得到 %d", domain.MaxDailyRecommends, got)
	}
	// 最旧的应被裁掉，最新的仍在
	if _, ok := s.DailyRecommend(base.Format("2006-01-02")); ok {
		t.Error("最旧的一条应被裁掉")
	}
	last := base.AddDate(0, 0, domain.MaxDailyRecommends+4).Format("2006-01-02")
	if _, ok := s.DailyRecommend(last); !ok {
		t.Error("最新的一条应保留")
	}
	// 同日覆盖
	s.SaveDailyRecommend(domain.DailyRecommend{Date: last, AddedTitle: "改过", GeneratedAt: base})
	if got, ok := s.DailyRecommend(last); !ok || got.AddedTitle != "改过" {
		t.Errorf("同日应整条覆盖：%+v", got)
	}
	// 日期为空时按 GeneratedAt 补齐
	at := base.AddDate(0, 0, 100)
	s.SaveDailyRecommend(domain.DailyRecommend{GeneratedAt: at, AddedTitle: "补日期"})
	if _, ok := s.DailyRecommend(at.Format("2006-01-02")); !ok {
		t.Error("空日期应按 GeneratedAt 补齐")
	}
	// 删除书签时清理推荐里指向它的引用
	b, _ := s.AddBookmark(domain.Bookmark{URL: "https://b.com"})
	s.SaveDailyRecommend(domain.DailyRecommend{Date: "2026-12-31", AddedID: b.ID, GeneratedAt: at})
	s.RemoveBookmark(b.ID)
	if got, _ := s.DailyRecommend("2026-12-31"); got.AddedID != "" {
		t.Errorf("删除书签应清空推荐引用：%+v", got)
	}
}

// TestSecretRefsIncludeBookmarks 验证密码引用清点包含大模型 Key 与隐藏书签。
func TestSecretRefsIncludeBookmarks(t *testing.T) {
	s := newBookmarkStore(t)
	b, _ := s.AddHiddenBookmark(domain.Bookmark{URL: "https://h.com", Title: "H"})
	refs := s.SecretRefs()
	foundKey, foundBookmark := false, false
	for _, r := range refs {
		if r == domain.LLMSecretRef {
			foundKey = true
		}
		if r == domain.BookmarkSecretRef(b.ID) {
			foundBookmark = true
		}
	}
	if !foundKey || !foundBookmark {
		t.Errorf("应包含 %s 与 %s：%v", domain.LLMSecretRef, domain.BookmarkSecretRef(b.ID), refs)
	}
}
