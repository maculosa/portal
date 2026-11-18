---
name: portal-ui-design
description: Build or review Portal desktop UI against Graphite v2 tokens and component rules. Use for window, page, component, color, layout, or accessibility work, including 设计规范 requests. Do not use for backend or storage work.
---

# Portal UI Design (Graphite v2)

用这套规则产出或审查 Portal 的界面。规范全文在 `docs/ui-design-system.md`，
可交互参考在 `docs/prototypes/`。动手前先读相关页面原型，不要凭记忆改样式。

## 视觉方向

像一台精密的仪器，而不是一块会发光的玻璃。

- 内容优先：内容区近实底石墨面板；玻璃只允许出现在图标栏与浮层
- 一个信号色：青绿只表达「可操作 / 运行中 / 已选中」
- 细线分割：1px 发丝线建立层级，静态卡片不加阴影
- 状态可读：圆点 + 文本 + 语义色，绝不只靠颜色
- 操作克制：每页 1 个主按钮、2 个次按钮、1 个溢出菜单
- 键盘平等：可点元素可 Tab 到达，焦点环只在 `:focus-visible` 出现

## 令牌速查

| 用途 | 令牌 | 值 |
| --- | --- | --- |
| 窗口底 | `bg/base` | `#0A0D10` |
| 内容区 | `bg/content` | `#0C1014` |
| 卡片/面板 | `bg/panel` | `#11161B` |
| 悬停/浮层 | `bg/raised` | `#161D23` |
| 选中/按下 | `bg/active` | `#1B242B` |
| 输入/代码 | `bg/inset` | `#080B0E` |
| 发丝线 | `border/hairline` | `#1F272E` |
| 强描边 | `border/strong` | `#2C3842` |
| 主文字 | `text/primary` | `#E8F0F5` |
| 次文字 | `text/secondary` | `#A3B1BC` |
| 弱文字 | `text/tertiary` | `#6E7D89` |
| 强调 | `accent` | `#35D6A8` |
| 强调悬停 | `accent/hover` | `#52E6BC` |
| 强调底 | `accent/soft` | `rgba(53,214,168,.10)` |
| 成功 / 警告 / 危险 | `success` / `warning` / `danger` | `#45D483` / `#F2B84B` / `#F06A6A` |

字号：micro 10、caption 11、small 12、body 13、title 15、heading 18、display 21、hero 30。
字重只用 400 / 500 / 600。路径、命令、版本、耗时一律等宽并开 `tabular-nums`。

## 布局常量

- 图标栏 64；侧栏 248（可拖 208–320）；页头 52；页签 44；状态栏 30
- 行高：紧凑 28、单行 32、任务 38、双行项目 40、工具栏 44
- 页面内边距 24；卡片间距 16；卡片内边距 16

主窗口不设系统标题栏：红绿灯在图标栏顶部；窗口底部固定 30px 状态栏。
设置窗口默认 780×600，引导窗口固定 860×600，二者各自独立。

## 组件规则

- 按钮：Primary 绿底深字 34 高；Secondary 透明 + `border/strong`；Ghost 无边框；
  危险按钮透明底 + `danger` 文字；按下 `scale(0.98)` 90ms；禁用 `opacity .45`
- 输入：34 高、`bg/inset`、聚焦青绿边框 + 2px `accent/soft` 外环；错误用 `danger` 边框
- 卡片：`bg/panel` + 1px 发丝线 + 12 圆角 + 顶部 1px 内高光；可点卡片才做悬停
- 列表：悬停 `bg/raised`，选中 `accent/soft` + 左 2px 青绿条；行尾操作默认隐藏
- 状态徽标：6px 圆点 + 11/500 文本；运行中呼吸，成功绿，维护黄，失败红，停止灰
- Toast：右下角、状态栏上方；成功 2.4s、警告/错误 6s
- 模态：`rgba(4,6,8,.66)` 遮罩 + 6px 模糊；最大宽 560；Esc 关闭；焦点限制在弹层内
- 空态：线性图标 28 + 标题 15 + 说明 12 + 一个动作；加载超过 300ms 才显示

## 动效

90ms 按下、120ms 悬停、160ms 页签与页面切换、200ms 模态与 Toast。
曲线 `cubic-bezier(0.2,0.8,0.2,1)`，退出用 `cubic-bezier(0.4,0,1,1)`。
开启「减少动态效果」时位移与时序归零，只保留即时状态。

## 新增或修改页面

1. 先在 `docs/prototypes/portal-main-graphite.html` 找到对应屏幕，确认布局与信息层级
2. 沿用页面骨架：页头（标题 + 元信息 + 动作）→ 页签（仅项目页）→ 内容 → 状态栏
3. 动作区按页配置，不要所有页面共用「运行任务」
4. 内容区优先用列表或卡片承载，避免嵌套超过两层
5. 补齐空态、加载、错误与禁用状态
6. 用原型文件与截图验证，再改 `internal/ui` 实现
7. 同步 `docs/ui-design-system.md` 第 10 节的页面清单

## 实现映射

Go 界面按 `internal/ui/design`（令牌）→ `internal/ui/widget`（组件）→
`internal/ui/pages`（页面）分层。改真实界面时从主题取色，不硬编码十六进制；
需要新组件先看 `widget` 是否已有同类实现。原型只作视觉参照，不直接搬 HTML。

## 禁止

- 新增规范外的颜色或渐变；彩色只出现在状态与图表
- 在内容区使用玻璃、毛玻璃或大面积投影
- 整块彩色背景、彩色徽标、只用颜色区分状态
- 700 以上字重、全大写中文、超过 120 字符的行宽
- 一个页面出现两个主按钮，或给静态卡片加悬停变色
- 自创图标风格；统一线性图标、线宽 1.6

## 自检

- 青绿面积是否 ≤ 单屏 8%
- 标题 / 正文 / 次要文字对比度是否 ≥ 7:1 / 4.5:1
- 每个可点元素是否有 hover、pressed、focus-visible
- 状态是否同时有圆点与文本
- 滚动条是否 8px，hover 是否变亮
- 长列表是否保留滚动位置与行尾操作隐藏
