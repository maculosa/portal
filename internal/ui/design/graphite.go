// 文件：graphite.go
// 功能：定义「Graphite v2」扁平深色主题的调色板令牌，取自原型
//       docs/prototypes/portal-main-graphite.html 的 :root。所有值都是不透明
//       分层表面（除强调柔和底 / 描边 / 焦点外），供主题、材质与后续阶段引用。
//       这里只定义颜色，不持有状态，也不依赖界面外壳。
// 作者：Portal
// 日期：2026-11-16

package design

import "github.com/egoist/mygo/ui"

// 背景层级：从最底的 canvas 到最亮的 active，再到内凹的 inset。
// 每一档都是不透明实底，靠 1px 描边分层，而不是磨砂玻璃折射。

// GraphiteCanvas 返回窗口最底层的近黑画布色 #050708。
func GraphiteCanvas() ui.Color { return ui.Hex("#050708") }

// GraphiteBase 返回结构面板（图标栏 / 侧栏）的底色 #0A0D10。
func GraphiteBase() ui.Color { return ui.Hex("#0A0D10") }

// GraphiteContent 返回内容面板的不透明底色 #0C1014。
func GraphiteContent() ui.Color { return ui.Hex("#0C1014") }

// GraphitePanel 返回内容区卡片的底色 #11161B。
func GraphitePanel() ui.Color { return ui.Hex("#11161B") }

// GraphiteRaised 返回控件常态面（按钮 / 输入框）的底色 #161D23。
func GraphiteRaised() ui.Color { return ui.Hex("#161D23") }

// GraphiteActive 返回控件悬停 / 选中面的底色 #1B242B。
func GraphiteActive() ui.Color { return ui.Hex("#1B242B") }

// GraphiteInset 返回内凹轨道 / 空槽的底色 #080B0E。
func GraphiteInset() ui.Color { return ui.Hex("#080B0E") }

// 描边：line 是常规 1px 分层描边，line-strong 更亮，用于滚动条等需要辨识的边。

// GraphiteLine 返回常规分层描边色 #1F272E。
func GraphiteLine() ui.Color { return ui.Hex("#1F272E") }

// GraphiteLineStrong 返回更亮的描边色 #2C3842（滚动条等）。
func GraphiteLineStrong() ui.Color { return ui.Hex("#2C3842") }

// 文字：text 主正文、text2 次要、text3 更弱、disabled 禁用。

// GraphiteText 返回主正文色 #E8F0F5。
func GraphiteText() ui.Color { return ui.Hex("#E8F0F5") }

// GraphiteText2 返回次要文字色 #A3B1BC。
func GraphiteText2() ui.Color { return ui.Hex("#A3B1BC") }

// GraphiteText3 返回更弱的辅助文字色 #6E7D89。
func GraphiteText3() ui.Color { return ui.Hex("#6E7D89") }

// GraphiteDisabled 返回禁用态文字色 #47545F。
func GraphiteDisabled() ui.Color { return ui.Hex("#47545F") }

// 强调：青绿主操作色及其悬停 / 按下派生，柔和底与描边用低透明度。

// GraphiteAccent 返回青绿强调色 #35D6A8。
func GraphiteAccent() ui.Color { return ui.Hex("#35D6A8") }

// GraphiteAccentHover 返回强调悬停色 #52E6BC。
func GraphiteAccentHover() ui.Color { return ui.Hex("#52E6BC") }

// GraphiteAccentPressed 返回强调按下色 #23B98D。
func GraphiteAccentPressed() ui.Color { return ui.Hex("#23B98D") }

// GraphiteAccentSoft 返回柔和强调底 rgba(53,214,168,0.10)（列表选中、置顶卡片底）。
func GraphiteAccentSoft() ui.Color { return ui.RGBA(53, 214, 168, 0.10) }

// GraphiteAccentLine 返回强调描边 rgba(53,214,168,0.28)。
func GraphiteAccentLine() ui.Color { return ui.RGBA(53, 214, 168, 0.28) }

// GraphiteOnAccent 返回强调实底上的文字色 #04120D。
func GraphiteOnAccent() ui.Color { return ui.Hex("#04120D") }

// 语义色：成功 / 警告 / 危险 / 信息。主题结构没有 Info，这里单独定义供后续阶段引用。

// GraphiteSuccess 返回成功语义色 #45D483。
func GraphiteSuccess() ui.Color { return ui.Hex("#45D483") }

// GraphiteWarning 返回警告语义色 #F2B84B。
func GraphiteWarning() ui.Color { return ui.Hex("#F2B84B") }

// GraphiteDanger 返回危险语义色 #F06A6A。
func GraphiteDanger() ui.Color { return ui.Hex("#F06A6A") }

// GraphiteInfo 返回信息语义色 #63A9FF（主题结构里没有 Info 字段）。
func GraphiteInfo() ui.Color { return ui.Hex("#63A9FF") }

// GraphiteFocus 返回键盘焦点环色 rgba(53,214,168,0.55)。
func GraphiteFocus() ui.Color { return ui.RGBA(53, 214, 168, 0.55) }
