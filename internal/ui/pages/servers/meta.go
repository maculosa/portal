// 文件：meta.go
// 功能：服务器库页的展示辅助：厂商 / 地区建议与归属下拉的值转换。
//       状态与规格的纯逻辑在 ui/serverstate。
// 作者：Portal
// 日期：2026-11-15

package servers

// ownerUnsetLabel 是归属下拉里表示「未指定 / 未填」的占位文本。
const ownerUnsetLabel = "未指定"

// cloudVendors 是「云厂商」的下拉选项（以国内厂商为主，含「自建机房」「其他厂商」兜底）。
var cloudVendors = []string{
	"阿里云", "腾讯云", "华为云", "百度智能云", "京东云", "金山云",
	"天翼云", "移动云", "联通云", "火山引擎", "UCloud", "青云",
	"七牛云", "又拍云", "浪潮云", "华云数据", "自建机房", "其他厂商",
}

// commonRegions 是「地区」的输入建议（仅建议，允许自由填写）。
var commonRegions = []string{
	"华北（北京）", "华东（上海）", "华东（杭州）", "华东（南京）",
	"华南（广州）", "华南（深圳）", "西南（成都）", "西南（重庆）",
	"华中（武汉）", "西北（西安）", "香港", "新加坡", "东京", "首尔",
	"硅谷", "法兰克福", "其他地区",
}

// ownerChoiceLabel 把归属值转成下拉显示值：空值显示为空占位。
//
// 参数：
//   - owner：归属值。
//
// 返回：下拉显示值。
func ownerChoiceLabel(owner string) string {
	if owner == "" {
		return ownerUnsetLabel
	}
	return owner
}

// ownerChoiceValue 把下拉显示值转回归属值：空占位还原为空串。
//
// 参数：
//   - choice：下拉显示值。
//
// 返回：归属值。
func ownerChoiceValue(choice string) string {
	if choice == ownerUnsetLabel {
		return ""
	}
	return choice
}
