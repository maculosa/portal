// 文件：internal/storage/bookmark.go
// 功能：书签数据的读写与索引：书签增删改查、分类清单、隐藏书签的敏感字段密文读写、
//       限时分享 token 的创建 / 校验 / 撤销 / 计数、每日推荐缓存。
//       所有方法只改内存，落盘由调用方在合适时机调用 Save / Persist。
// 作者：Portal
// 日期：2026-12-31

package storage

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// Secrets 是隐藏书签密文与推荐 API Key 需要的最小密钥存取接口；
// keychain.SecretStore 与 SecretRouter 天然满足它（在 storage 侧声明，避免反向依赖平台包）。
type Secrets interface {
	Get(ref string) (string, error)
	Set(ref, password string) error
	Has(ref string) bool
	Delete(ref string) error
}

// bookmarkShareTokenBytes 是分享令牌的随机字节数（base64url 编码后 43 字符）。
const bookmarkShareTokenBytes = 32

// Bookmarks 返回书签模块数据的只读视图（切片为内部数据，调用方只读、不得修改）。
func (s *Store) Bookmarks() domain.BookmarkData { return s.doc.Bookmarks }

// BookmarkCategories 返回分类名清单（内部切片，调用方只读、不得修改）。
func (s *Store) BookmarkCategories() []string { return s.doc.Bookmarks.Categories }

// AddBookmarkCategory 追加一个分类名：归一化后为空或重名时返回 false。
//
// 参数：
//   - name：分类名。
//
// 返回：是否真的追加了。
func (s *Store) AddBookmarkCategory(name string) bool {
	name = domain.NormalizeCategoryName(name)
	if name == "" || slices.Contains(s.doc.Bookmarks.Categories, name) {
		return false
	}
	s.doc.Bookmarks.Categories = append(s.doc.Bookmarks.Categories, name)
	return true
}

// RemoveBookmarkCategory 移除一个分类名；不存在返回 false。
// 属于该分类的书签把分类置空（保留书签本身）。
//
// 参数：
//   - name：分类名。
//
// 返回：是否找到并移除。
func (s *Store) RemoveBookmarkCategory(name string) bool {
	i := slices.Index(s.doc.Bookmarks.Categories, name)
	if i < 0 {
		return false
	}
	s.doc.Bookmarks.Categories = slices.Delete(s.doc.Bookmarks.Categories, i, i+1)
	for j := range s.doc.Bookmarks.Bookmarks {
		if s.doc.Bookmarks.Bookmarks[j].Category == name {
			s.doc.Bookmarks.Bookmarks[j].Category = ""
		}
	}
	return true
}

// RenameBookmarkCategory 重命名分类；新名为空、重名或旧名不存在时返回 false。
// 属于旧分类的书签同步改名。
//
// 参数：
//   - oldName：旧分类名；
//   - newName：新分类名。
//
// 返回：是否成功改名。
func (s *Store) RenameBookmarkCategory(oldName, newName string) bool {
	newName = domain.NormalizeCategoryName(newName)
	if newName == "" || newName == oldName {
		return false
	}
	i := slices.Index(s.doc.Bookmarks.Categories, oldName)
	if i < 0 || slices.Contains(s.doc.Bookmarks.Categories, newName) {
		return false
	}
	s.doc.Bookmarks.Categories[i] = newName
	for j := range s.doc.Bookmarks.Bookmarks {
		if s.doc.Bookmarks.Bookmarks[j].Category == oldName {
			s.doc.Bookmarks.Bookmarks[j].Category = newName
		}
	}
	return true
}

// EnsureBookmarkCategories 把分类名补进清单（不存在才追加），用于导入或保存书签时自动登记。
//
// 参数：
//   - names：分类名。
func (s *Store) EnsureBookmarkCategories(names ...string) {
	for _, name := range names {
		s.AddBookmarkCategory(name)
	}
}

// BookmarkList 返回全部书签（内部切片，调用方只读、不得修改）。
// 含隐藏书签的元数据记录：未解锁时其敏感字段为空。
//
// 返回：书签切片。
func (s *Store) BookmarkList() []domain.Bookmark { return s.doc.Bookmarks.Bookmarks }

// BookmarkByID 返回 ID 对应的书签，便于原地读写。
// 指针指向内部切片，在下一次 AddBookmark / RemoveBookmark 之后可能失效，不要跨帧保存。
//
// 参数：
//   - id：书签 ID。
//
// 返回：命中时返回指针与 true。
func (s *Store) BookmarkByID(id string) (*domain.Bookmark, bool) {
	for i := range s.doc.Bookmarks.Bookmarks {
		if s.doc.Bookmarks.Bookmarks[i].ID == id {
			return &s.doc.Bookmarks.Bookmarks[i], true
		}
	}
	return nil, false
}

// BookmarkByURL 按判重键查找已存在的书签（忽略隐藏书签的占位记录：其 URL 未解锁时为空）。
//
// 参数：
//   - rawURL：待查的地址。
//
// 返回：命中的书签指针与 true。
func (s *Store) BookmarkByURL(rawURL string) (*domain.Bookmark, bool) {
	key := domain.BookmarkKey(rawURL)
	if key == "" {
		return nil, false
	}
	for i := range s.doc.Bookmarks.Bookmarks {
		b := &s.doc.Bookmarks.Bookmarks[i]
		if b.Hidden && b.URL == "" {
			continue
		}
		if domain.BookmarkKey(b.URL) == key {
			return b, true
		}
	}
	return nil, false
}

// AddBookmark 新增一条非隐藏书签：校验地址、去重、归一化后写入；分类不存在时自动登记。
//
// 参数：
//   - b：待写入的书签（ID 为空时自动生成）。
//
// 返回：
//   - 写入后的书签指针（不要跨变更保存）；
//   - 地址为空 / 非法 / 重复时返回对应错误。
func (s *Store) AddBookmark(b domain.Bookmark) (*domain.Bookmark, error) {
	norm, err := domain.NormalizeBookmarkURL(b.URL)
	if err != nil {
		return nil, err
	}
	if _, ok := s.BookmarkByURL(norm); ok {
		return nil, domain.ErrBookmarkDuplicate
	}
	now := time.Now()
	if b.ID == "" {
		b.ID = NewID()
	}
	b.URL = norm
	b.Hidden = false
	domain.NormalizeBookmark(&b, now)
	if b.Category != "" {
		s.AddBookmarkCategory(b.Category)
	}
	s.doc.Bookmarks.Bookmarks = append(s.doc.Bookmarks.Bookmarks, b)
	return &s.doc.Bookmarks.Bookmarks[len(s.doc.Bookmarks.Bookmarks)-1], nil
}

// AddHiddenBookmark 新增一条隐藏书签：其余书签元数据（含敏感字段暂存内存）先写入，
// 由调用方在保存时把 Sensitive 写入密码库并调用 SealHiddenBookmark。
// 地址校验与去重同 AddBookmark；与已解锁的普通书签重名同样拒绝。
//
// 参数：
//   - b：待写入的书签。
//
// 返回：写入后的书签指针与错误。
func (s *Store) AddHiddenBookmark(b domain.Bookmark) (*domain.Bookmark, error) {
	norm, err := domain.NormalizeBookmarkURL(b.URL)
	if err != nil {
		return nil, err
	}
	if _, ok := s.BookmarkByURL(norm); ok {
		return nil, domain.ErrBookmarkDuplicate
	}
	now := time.Now()
	if b.ID == "" {
		b.ID = NewID()
	}
	b.URL = norm
	b.Hidden = true
	domain.NormalizeBookmark(&b, now)
	if b.Category != "" {
		s.AddBookmarkCategory(b.Category)
	}
	s.doc.Bookmarks.Bookmarks = append(s.doc.Bookmarks.Bookmarks, b)
	return &s.doc.Bookmarks.Bookmarks[len(s.doc.Bookmarks.Bookmarks)-1], nil
}

// SealHiddenBookmark 在隐藏书签的敏感字段写入密码库后调用：清空内存里的明文并刷新更新时间。
//
// 参数：
//   - id：书签 ID。
//
// 返回：找到并处理返回 true。
func (s *Store) SealHiddenBookmark(id string) bool {
	b, ok := s.BookmarkByID(id)
	if !ok {
		return false
	}
	b.ClearSecret()
	b.UpdatedAt = time.Now()
	return true
}

// OpenHiddenBookmark 在解锁后把密码库读出的敏感字段写回隐藏书签（只改内存）。
//
// 参数：
//   - id：书签 ID；
//   - sec：敏感字段。
//
// 返回：找到并写回返回 true。
func (s *Store) OpenHiddenBookmark(id string, sec domain.BookmarkSecret) bool {
	b, ok := s.BookmarkByID(id)
	if !ok || !b.Hidden {
		return false
	}
	b.ApplySecret(sec)
	return true
}

// SealAllHiddenBookmarks 把所有隐藏书签的敏感字段从内存清空（重新上锁 / 退出 / 落盘前调用）。
//
// 返回：被清空的书签数。
func (s *Store) SealAllHiddenBookmarks() int {
	n := 0
	for i := range s.doc.Bookmarks.Bookmarks {
		b := &s.doc.Bookmarks.Bookmarks[i]
		if !b.Hidden {
			continue
		}
		if b.URL != "" || b.Title != "" || b.Summary != "" || b.Category != "" {
			b.ClearSecret()
			n++
		}
	}
	return n
}

// AddBookmarkShare 为指定书签创建一条限时分享记录。
//
// 参数：
//   - bookmarkID：被分享的书签 ID；
//   - ttl：有效期时长；≤0 表示永不过期；
//   - maxVisits：最大访问次数；≤0 表示不限。
//
// 返回：
//   - 新建的分享记录；
//   - 书签不存在时返回 domain.ErrBookmarkNotFound。
func (s *Store) AddBookmarkShare(bookmarkID string, ttl time.Duration, maxVisits int) (domain.BookmarkShare, error) {
	if _, ok := s.BookmarkByID(bookmarkID); !ok {
		return domain.BookmarkShare{}, domain.ErrBookmarkNotFound
	}
	now := time.Now()
	sh := domain.BookmarkShare{
		Token:      newShareToken(),
		BookmarkID: bookmarkID,
		MaxVisits:  maxVisits,
		CreatedAt:  now,
	}
	if maxVisits < 0 {
		sh.MaxVisits = 0
	}
	if ttl > 0 {
		sh.ExpiresAt = now.Add(ttl)
	}
	s.doc.Bookmarks.Shares = append(s.doc.Bookmarks.Shares, sh)
	return sh, nil
}

// newShareToken 生成 URL 安全的随机分享令牌（32 字节 base64url，无填充）。
func newShareToken() string {
	var b [bookmarkShareTokenBytes]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// BookmarkShareByToken 返回 token 对应的分享记录与书签。
//
// 参数：
//   - token：分享令牌。
//
// 返回：分享记录指针与书签指针；任一方不存在时返回对应错误。
func (s *Store) BookmarkShareByToken(token string) (*domain.BookmarkShare, *domain.Bookmark, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, nil, domain.ErrShareInvalid
	}
	for i := range s.doc.Bookmarks.Shares {
		if s.doc.Bookmarks.Shares[i].Token != token {
			continue
		}
		sh := &s.doc.Bookmarks.Shares[i]
		b, ok := s.BookmarkByID(sh.BookmarkID)
		if !ok {
			return nil, nil, domain.ErrShareInvalid
		}
		return sh, b, nil
	}
	return nil, nil, domain.ErrShareInvalid
}

// ResolveBookmarkShare 校验一个分享令牌在 now 时刻是否可访问；可访问时累加访问次数。
//
// 参数：
//   - token：分享令牌；
//   - now：当前时间。
//
// 返回：
//   - 分享记录与书签指针；
//   - 不存在 / 被撤销 / 已过期 / 次数用完时返回对应错误。
func (s *Store) ResolveBookmarkShare(token string, now time.Time) (*domain.BookmarkShare, *domain.Bookmark, error) {
	sh, b, err := s.BookmarkShareByToken(token)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case sh.Revoked:
		return nil, nil, domain.ErrShareInvalid
	case sh.Exhausted():
		return nil, nil, domain.ErrShareExhausted
	case sh.Expired(now):
		return nil, nil, domain.ErrShareExpired
	}
	sh.Visits++
	return sh, b, nil
}

// RevokeBookmarkShare 提前让一个分享链接失效；找不到或已撤销返回 false。
//
// 参数：
//   - token：分享令牌。
//
// 返回：是否真的撤销了。
func (s *Store) RevokeBookmarkShare(token string) bool {
	for i := range s.doc.Bookmarks.Shares {
		sh := &s.doc.Bookmarks.Shares[i]
		if sh.Token == token {
			if sh.Revoked {
				return false
			}
			sh.Revoked = true
			return true
		}
	}
	return false
}

// BookmarkShares 返回全部分享记录（内部切片，调用方只读、不得修改）。
func (s *Store) BookmarkShares() []domain.BookmarkShare { return s.doc.Bookmarks.Shares }

// SharesOfBookmark 返回某条书签的全部分享记录（新切片）。
//
// 参数：
//   - bookmarkID：书签 ID。
//
// 返回：按创建顺序排列的分享记录。
func (s *Store) SharesOfBookmark(bookmarkID string) []domain.BookmarkShare {
	var out []domain.BookmarkShare
	for _, sh := range s.doc.Bookmarks.Shares {
		if sh.BookmarkID == bookmarkID {
			out = append(out, sh)
		}
	}
	return out
}

// RemoveBookmarkShares 清掉某条书签的全部分享记录（删除书签时调用）。
//
// 参数：
//   - bookmarkID：书签 ID。
func (s *Store) RemoveBookmarkShares(bookmarkID string) {
	s.doc.Bookmarks.Shares = slices.DeleteFunc(s.doc.Bookmarks.Shares, func(sh domain.BookmarkShare) bool {
		return sh.BookmarkID == bookmarkID
	})
}

// UpdateBookmark 就地修改 ID 对应的书签并刷新更新时间；写入后统一归一化。
// 隐藏书签只改元数据（Frequent / Favorite 等），不改敏感字段。
//
// 参数：
//   - id：书签 ID；
//   - fn：修改函数。
//
// 返回：找到并修改成功返回 true。
func (s *Store) UpdateBookmark(id string, fn func(*domain.Bookmark)) bool {
	b, ok := s.BookmarkByID(id)
	if !ok {
		return false
	}
	fn(b)
	now := time.Now()
	b.UpdatedAt = now
	if !b.Hidden {
		domain.NormalizeBookmark(b, now)
		if b.Category != "" {
			s.AddBookmarkCategory(b.Category)
		}
	} else if b.URL != "" {
		// 已解锁的隐藏书签：只归一化文本与地址，不覆盖隐藏标记
		domain.NormalizeBookmark(b, now)
		b.Hidden = true
		if b.Category != "" {
			s.AddBookmarkCategory(b.Category)
		}
	}
	return true
}

// RemoveBookmark 删除 ID 对应的书签及其分享记录；未找到返回 false。
//
// 参数：
//   - id：书签 ID。
//
// 返回：是否删除成功。
func (s *Store) RemoveBookmark(id string) bool {
	idx := slices.IndexFunc(s.doc.Bookmarks.Bookmarks, func(b domain.Bookmark) bool { return b.ID == id })
	if idx < 0 {
		return false
	}
	s.doc.Bookmarks.Bookmarks = slices.Delete(s.doc.Bookmarks.Bookmarks, idx, idx+1)
	s.RemoveBookmarkShares(id)
	// 推荐缓存里指向它的引用置空，避免界面显示已删除的推荐
	for i := range s.doc.Bookmarks.Recommends {
		if s.doc.Bookmarks.Recommends[i].AddedID == id {
			s.doc.Bookmarks.Recommends[i].AddedID = ""
		}
	}
	return true
}

// RecordBookmarkVisit 记录书签被打开一次：VisitCount+1、VisitedAt=now。
//
// 参数：
//   - id：书签 ID；
//   - now：访问时间。
//
// 返回：找到并记录返回 true。
func (s *Store) RecordBookmarkVisit(id string, now time.Time) bool {
	b, ok := s.BookmarkByID(id)
	if !ok {
		return false
	}
	b.VisitCount++
	b.VisitedAt = now
	return true
}

// DailyRecommend 返回指定日期的推荐缓存。
//
// 参数：
//   - date：YYYY-MM-DD。
//
// 返回：命中的推荐与 true。
func (s *Store) DailyRecommend(date string) (domain.DailyRecommend, bool) {
	for _, r := range s.doc.Bookmarks.Recommends {
		if r.Date == date {
			return r, true
		}
	}
	return domain.DailyRecommend{}, false
}

// SaveDailyRecommend 保存某天的推荐：同日整条覆盖，只保留最近 MaxDailyRecommends 条。
//
// 参数：
//   - rec：推荐记录（Date 为空时用 GeneratedAt 或当前日期补齐）。
func (s *Store) SaveDailyRecommend(rec domain.DailyRecommend) {
	now := time.Now()
	if rec.GeneratedAt.IsZero() {
		rec.GeneratedAt = now
	}
	if rec.Date == "" {
		rec.Date = rec.GeneratedAt.Format("2006-01-02")
	}
	// 同日覆盖
	replaced := false
	for i := range s.doc.Bookmarks.Recommends {
		if s.doc.Bookmarks.Recommends[i].Date == rec.Date {
			s.doc.Bookmarks.Recommends[i] = rec
			replaced = true
			break
		}
	}
	if !replaced {
		s.doc.Bookmarks.Recommends = append(s.doc.Bookmarks.Recommends, rec)
	}
	// 保留最近 MaxDailyRecommends 条（按生成时间升序裁剪最旧的）
	list := s.doc.Bookmarks.Recommends
	if len(list) > domain.MaxDailyRecommends {
		slices.SortStableFunc(list, func(a, b domain.DailyRecommend) int {
			return a.GeneratedAt.Compare(b.GeneratedAt)
		})
		list = list[len(list)-domain.MaxDailyRecommends:]
		s.doc.Bookmarks.Recommends = list
	}
}

// RemoveDailyRecommend 删除指定日期的推荐缓存（「换一批」时先清掉旧记录再重算）。
//
// 参数：
//   - date：YYYY-MM-DD。
//
// 返回：确有记录被删除时返回 true。
func (s *Store) RemoveDailyRecommend(date string) bool {
	list := s.doc.Bookmarks.Recommends
	for i := range list {
		if list[i].Date == date {
			s.doc.Bookmarks.Recommends = append(list[:i], list[i+1:]...)
			return true
		}
	}
	return false
}

// HiddenBookmarkRef 返回隐藏书签对应的密码库引用名。
//
// 参数：
//   - bookmarkID：书签 ID。
//
// 返回：引用名（形如 bookmark:<id>）。
func HiddenBookmarkRef(bookmarkID string) string { return domain.BookmarkSecretRef(bookmarkID) }

// EncodeBookmarkSecret 把隐藏书签的敏感字段序列化为密文值（写进密码库前调用）。
//
// 参数：
//   - sec：敏感字段集合。
//
// 返回：JSON 字符串；序列化失败（正常不会发生）返回空串与错误。
func EncodeBookmarkSecret(sec domain.BookmarkSecret) (string, error) {
	data, err := json.Marshal(sec)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// DecodeBookmarkSecret 把密码库读出的密文值反序列化为敏感字段。
//
// 参数：
//   - raw：密码库里的值。
//
// 返回：敏感字段；内容损坏时返回错误。
func DecodeBookmarkSecret(raw string) (domain.BookmarkSecret, error) {
	var sec domain.BookmarkSecret
	if strings.TrimSpace(raw) == "" {
		return sec, errors.New("storage: empty bookmark secret")
	}
	if err := json.Unmarshal([]byte(raw), &sec); err != nil {
		return domain.BookmarkSecret{}, err
	}
	return sec, nil
}
