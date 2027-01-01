// 文件：internal/ui/settingsstate/bookmark.go
// 功能：书签列表展示方式的取值映射与显示名；纯函数，不持有界面、不读写存储。
// 作者：Portal
// 日期：2026-12-31

package settingsstate

import "cc.banmao.portal/portal/internal/domain"

// 书签列表展示方式在下拉与切换控件里的显示名。
const (
	BookmarkLayoutCardsLabel = "卡片视图" // 多列卡片网格（默认）
	BookmarkLayoutListLabel  = "列显示"  // 紧凑单列行
)

// BookmarkLayoutOptions 返回书签展示方式下拉的全部选项（默认项在前）。
//
// 返回：卡片视图、列显示。
func BookmarkLayoutOptions() []string {
	return []string{BookmarkLayoutCardsLabel, BookmarkLayoutListLabel}
}

// BookmarkLayoutLabel 返回存储取值对应的显示名；空串与未知值都按默认卡片视图。
//
// 参数：
//   - layout：domain.BookmarkSettings.Layout 的存储值。
//
// 返回：卡片视图 / 列显示。
func BookmarkLayoutLabel(layout string) string {
	if layout == domain.BookmarkLayoutList {
		return BookmarkLayoutListLabel
	}
	return BookmarkLayoutCardsLabel
}

// BookmarkLayoutChoiceOfLabel 把显示名反解成生效的展示方式；未知显示名回落默认卡片视图。
//
// 参数：
//   - label：下拉 / 切换控件里选中的显示名。
//
// 返回：domain.BookmarkLayoutCards 或 domain.BookmarkLayoutList。
func BookmarkLayoutChoiceOfLabel(label string) string {
	if label == BookmarkLayoutListLabel {
		return domain.BookmarkLayoutList
	}
	return domain.BookmarkLayoutCards
}

// BookmarkLayoutSetting 返回应落盘的取值：默认卡片视图存空串（不写盘），列显示原样保存。
//
// 参数：
//   - choice：已归一的展示方式。
//
// 返回：list / 空串。
func BookmarkLayoutSetting(choice string) string {
	if choice == domain.BookmarkLayoutList {
		return domain.BookmarkLayoutList
	}
	return ""
}
