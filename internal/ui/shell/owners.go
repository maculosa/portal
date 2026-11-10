package shell

import "slices"

// ownerUnsetLabel 是归属下拉里表示「未指定 / 未填」的占位文本（项目与服务器共用）。
const ownerUnsetLabel = "未指定"

// ownerOptions 返回归属下拉的选项：空值占位 + 清单里的归属；
// 当前值不在清单（条目被删过）时并入，避免打开表单就丢值。
func ownerOptions(owners []string, current string) []string {
	out := make([]string, 0, len(owners)+2)
	out = append(out, ownerUnsetLabel)
	for _, name := range owners {
		if name != ownerUnsetLabel { // 与占位同名的清单条目在下拉里不可区分，忽略
			out = append(out, name)
		}
	}
	if current != "" && !slices.Contains(out, current) {
		out = append(out, current)
	}
	return out
}

// ownerChoiceLabel 把归属值转成下拉显示值：空值显示为空占位。
func ownerChoiceLabel(owner string) string {
	if owner == "" {
		return ownerUnsetLabel
	}
	return owner
}

// ownerChoiceValue 把下拉显示值转回归属值：空占位还原为空串。
func ownerChoiceValue(choice string) string {
	if choice == ownerUnsetLabel {
		return ""
	}
	return choice
}
