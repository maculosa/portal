# Portal UI 设计规范 v2 · Graphite

> 版本：2.0（2026-11-17）
> 适用产品：Portal 桌面工作台（macOS / Linux / Windows）
> 设计方向：**深色石墨 + 青绿信号色**
> 配套原型：[portal-main-graphite.html](prototypes/portal-main-graphite.html) ·
> [渲染图](prototypes/portal-main-graphite.png) ·
> [设置窗口](prototypes/portal-settings-graphite.html)

---

## 1. 设计定位

### 1.1 一句话

**像一台精密的仪器，而不是一块会发光的玻璃。**

Portal 是长时间驻留的开发者工具：项目、命令、部署、凭据都在同一个窗口里。
v2 的方向是**降低装饰噪音、提高信息密度、让状态一眼可读**：

| 原则 | 落地方式 |
| --- | --- |
| 内容优先 | 内容区使用近实底石墨面板，玻璃只保留在图标栏这一处 |
| 一个信号色 | 青绿只用于「可操作 / 正在运行 / 已选中」，不做大面积装饰 |
| 细线分割 | 用 1px 发丝线建立层级，而不是重阴影与厚卡片 |
| 状态可读 | 状态 = 圆点 + 文本 + 语义色，绝不只靠颜色 |
| 操作克制 | 每页最多 1 个主按钮、2 个次按钮、1 个溢出菜单 |
| 键盘平等 | 所有可点击元素可 Tab 到达，焦点环只在键盘操作时出现 |

### 1.2 与 v1（Liquid Glass）的关系

v1 的极光玻璃保留为**品牌记忆点**，但收敛到图标栏与弹层；内容区改为实底，
解决长时间阅读时的背景干扰与文字对比度不足。

---

## 2. 颜色系统

### 2.1 深色主题（默认，canonical）

| Token | 值 | 用途 |
| --- | --- | --- |
| `canvas` | `#050708` | 窗口外画布、原型展示底 |
| `bg/base` | `#0A0D10` | 窗口根背景 |
| `bg/content` | `#0C1014` | 内容区底色 |
| `bg/panel` | `#11161B` | 卡片、面板 |
| `bg/raised` | `#161D23` | 悬停、次级浮层 |
| `bg/active` | `#1B242B` | 选中、按下 |
| `bg/inset` | `#080B0E` | 输入框、代码块、输出区 |
| `bg/rail` | `rgba(14, 18, 22, 0.78)` | 图标栏玻璃 |
| `border/hairline` | `#1F272E` | 常规分割线、卡片描边 |
| `border/strong` | `#2C3842` | 悬停描边、输入框激活前 |
| `text/primary` | `#E8F0F5` | 标题、正文主信息 |
| `text/secondary` | `#A3B1BC` | 说明、副标题、表格次列 |
| `text/tertiary` | `#6E7D89` | 元信息、路径、时间 |
| `text/disabled` | `#47545F` | 禁用 |
| `accent` | `#35D6A8` | 主按钮、选中、运行中 |
| `accent/hover` | `#52E6BC` | 主按钮悬停 |
| `accent/pressed` | `#23B98D` | 主按钮按下 |
| `accent/soft` | `rgba(53, 214, 168, 0.10)` | 选中行底色、强调块 |
| `accent/line` | `rgba(53, 214, 168, 0.28)` | 选中条、图表主线 |
| `on/accent` | `#04120D` | 青绿底上的文字/图标 |
| `success` | `#45D483` | 成功、健康 |
| `warning` | `#F2B84B` | 警告、维护中 |
| `danger` | `#F06A6A` | 失败、危险操作 |
| `info` | `#63A9FF` | 中性信息、链接 |
| `focus` | `rgba(53, 214, 168, 0.55)` | 键盘焦点环 |
| `overlay` | `rgba(4, 6, 8, 0.66)` | 模态遮罩 |

### 2.2 浅色主题映射

| Token | 深色 | 浅色 |
| --- | --- | --- |
| `bg/base` | `#0A0D10` | `#F6F8F9` |
| `bg/content` | `#0C1014` | `#F1F4F6` |
| `bg/panel` | `#11161B` | `#FFFFFF` |
| `bg/raised` | `#161D23` | `#EDF1F3` |
| `bg/active` | `#1B242B` | `#E3E9EC` |
| `bg/inset` | `#080B0E` | `#E9EEF1` |
| `border/hairline` | `#1F272E` | `#DCE3E8` |
| `text/primary` | `#E8F0F5` | `#0E151A` |
| `text/secondary` | `#A3B1BC` | `#4F5F6B` |
| `text/tertiary` | `#6E7D89` | `#7C8B96` |
| `accent` | `#35D6A8` | `#0C8F6F` |
| `on/accent` | `#04120D` | `#FFFFFF` |

浅色主题不是简单反色：强调色加深以保证白底对比度，阴影更轻，发丝线更明显。

### 2.3 使用规则

- 青绿面积不超过单屏的 **8%**：主按钮、选中条、运行状态、图表高亮
- 状态色只出现在圆点、图标、细边框与短文本上，不做整块彩色背景
- 大面积背景只用石墨阶，不用彩色渐变
- 图表允许青绿→深青的线性渐变，其他图形保持单色
- 正文对比度 ≥ 7:1；次要文字 ≥ 4.5:1；禁用文字可不满足但不得承载信息

---

## 3. 字体系统

### 3.1 字体族

| 用途 | 字体栈 |
| --- | --- |
| 显示/品牌 | `"Avenir Next", "SF Pro Display", -apple-system, "PingFang SC", sans-serif` |
| 正文/界面 | `"SF Pro Text", -apple-system, "PingFang SC", "Segoe UI", sans-serif` |
| 等宽/数据 | `"SF Mono", "JetBrains Mono", Menlo, Consolas, monospace` |

- 中文标题使用 PingFang SC Semibold，避免伪粗体
- 路径、命令、版本号、耗时一律等宽，并开启 `font-variant-numeric: tabular-nums`
- 标题字距 `-0.01em`，正文 `0`，全大写标签 `0.08em`

### 3.2 字号阶梯

| Token | 字号/行高 | 用途 |
| --- | --- | --- |
| `text/micro` | 10 / 14 | 徽标、极密表格 |
| `text/caption` | 11 / 16 | 元信息、副标题、快捷键 |
| `text/small` | 12 / 18 | 表单值、列表副行 |
| `text/body` | 13 / 20 | 正文默认、按钮、列表主行 |
| `text/title` | 15 / 22 | 面板标题、选中项 |
| `text/heading` | 18 / 26 | 页面标题 |
| `text/display` | 21 / 28 | 项目名、欢迎页 |
| `text/hero` | 30 / 38 | 引导页首屏 |

字重只用 400 / 500 / 600；不使用 700 以上，避免界面显得吵。

---

## 4. 空间、圆角与层级

### 4.1 间距（4 基准）

| Token | 值 | 典型用途 |
| --- | --- | --- |
| `space/2` | 2 | 图标与文字间隙 |
| `space/4` | 4 | 紧凑内边距 |
| `space/8` | 8 | 行内间距、控件间距 |
| `space/12` | 12 | 卡片紧凑内边距 |
| `space/16` | 16 | 卡片标准内边距、卡片间距 |
| `space/20` | 20 | 区块间距 |
| `space/24` | 24 | 页面左右外边距 |
| `space/32` | 32 | 页面大区块 |
| `space/40` | 40 | 空态、引导页留白 |

### 4.2 圆角

| Token | 值 | 用途 |
| --- | --- | --- |
| `radius/xs` | 4 | 标签、行内 code |
| `radius/sm` | 6 | 小输入框、徽标 |
| `radius/md` | 8 | 按钮、列表行 |
| `radius/lg` | 12 | 卡片、面板 |
| `radius/xl` | 16 | 大面板、弹层 |
| `radius/2xl` | 18 | 窗口外框 |
| `radius/full` | 999 | 状态点、胶囊、头像 |

### 4.3 高度与布局

| Token | 值 | 用途 |
| --- | --- | --- |
| `layout/rail` | 64 | 模块图标栏 |
| `layout/sidebar` | 248 | 侧栏默认宽度（可拖 208–320） |
| `layout/toolbar` | 52 | 页头工具栏 |
| `layout/tabs` | 44 | 页签行 |
| `layout/statusbar` | 30 | 底部状态栏 |
| `row/compact` | 28 | 表格表头、紧凑列表 |
| `row/default` | 32 | 单行列表、设置项 |
| `row/task` | 38 | 任务清单、部署记录 |
| `row/comfortable` | 36 | 侧栏单行项 |
| `row/project` | 40 | 侧栏双行项目（名称 + 路径） |
| `row/toolbar` | 44 | 动作条 |

### 4.4 层级与阴影

- **静态卡片不加阴影**：使用 `1px border/hairline` + 顶部 1px 内高光
- 浮层（下拉、气泡）：`0 8px 24px rgba(0,0,0,0.45)`
- 模态：`0 16px 48px rgba(0,0,0,0.55)` + overlay
- 窗口：`0 30px 80px rgba(0,0,0,0.6)`（仅原型/独立窗口）

---

## 5. 组件规范

### 5.1 窗口框架（无标题栏）

- **不设独立标题栏**：窗口顶部直接进入图标栏、侧栏与内容区
- macOS 红绿灯悬浮在图标栏顶部，距顶 12，点径 11，间距 7
- 窗口顶部保留 12px 透明拖拽区，双击最大化；不新增视觉横条
- 窗口底部固定 **30px 状态栏**，横跨整个窗口
- 状态栏左侧：保存状态（圆点 + 时间）、当前分支、技术栈
- 状态栏右侧：运行中任务、部署健康、自动备份、密码库、通知，使用 12px 图标 + 可选数字
- 状态栏图标按钮 22×24，悬停 `bg/raised`，焦点环 2px；有活动时右上角 4px 青绿圆点
- 状态栏与内容区之间用 1px 发丝线分隔，不使用大面积背景色
- 图标按钮悬停显示气泡，气泡内容包含名称与当前状态

**为什么去掉标题栏**

- 消除「窗口标题 / 页签名 / 页内大标题」的三层重复
- 把垂直空间还给内容；窗口身份由项目页头承担
- 常驻系统状态统一收进底部状态栏，不再挤占页头动作区

### 5.2 图标栏（Rail）

- 宽 64，玻璃背景 `bg/rail` + `backdrop-filter: blur(24px)`
- 顶部放置窗口控制（红绿灯），其下为品牌标识
- 图标按钮 40×40，圆角 10
- 默认：`text/tertiary`；悬停：`bg/raised` + `text/primary`
- 选中：`accent/soft` 底 + 左侧 2px 青绿条 + 图标 `accent`
- 底部固定设置与帮助；图标按钮悬停显示气泡（名称 + 快捷键）
- 图标统一 lucide 线性风格，线宽 1.6

### 5.3 侧栏

- 宽 248，背景与内容区同卡，但用发丝线分隔
- 顶部：标题「项目」+ 数量 + 新建按钮
- 搜索框高 32，占位「搜索项目」+ 右侧 `⌘F`
- 分组标题 11/600，`text/tertiary`，全大写不适用于中文，改为字距 0.04em
- 项目行高 40：状态点、名称、路径/分支副行
- 悬停：`bg/raised`；选中：`accent/soft` + 左 2px 条 + 名称 `text/primary`
- 运行中状态点带 1.8s 呼吸动画；静止状态点为 `text/disabled`
- 侧栏底部固定统计行：`8 个项目 · 3 个运行中`

### 5.4 页头与页签

- 页头高 52：左侧标题与元信息，右侧动作区
- 动作区顺序：次按钮 → 主按钮 → 溢出菜单
- 主按钮最多 1 个；没有主操作时留空，不放灰按钮
- 页签高 44：文字 13/500，默认 `text/secondary`
- 激活页签：`text/primary` + 2px 青绿下划线（160ms 滑动）
- 页签计数使用 11px 等宽数字，`text/tertiary`

### 5.5 按钮

| 类型 | 背景 | 文字 | 边框 | 高度 |
| --- | --- | --- | --- | --- |
| Primary | `accent` | `on/accent` | 无 | 34 |
| Secondary | 透明 | `text/primary` | `border/strong` | 34 |
| Ghost | 透明 | `text/secondary` | 无 | 32 |
| Danger | 透明 | `danger` | `rgba(240,106,106,.35)` | 34 |
| Icon only | 透明 | `text/secondary` | 无 | 32×32 |

状态：

- Hover：主按钮变 `accent/hover`；次/幽灵按钮底色 `bg/raised`
- Pressed：`transform: scale(0.98)`，90ms
- Disabled：`opacity: .45`，`cursor: not-allowed`，不改变布局
- Focus-visible：2px `focus` 环，offset 2
- 加载中：按钮内图标替换为 14px 旋转环，文字保留，宽度不变

### 5.6 输入框与表单

- 高度 34；`bg/inset`；1px `border/hairline`；圆角 8
- 聚焦：边框 `accent` + 2px `accent/soft` 外环
- 错误：边框 `danger`，下方 12px 错误文案
- Label 在上（12/500 `text/secondary`），输入框在下，间距 6
- 12 列栅格：短字段 5 列，成对字段 5+5，长字段 12 列
- 禁止固定 360/480 宽度

### 5.7 卡片与面板

- 背景 `bg/panel`，1px `border/hairline`，圆角 12
- 内边距 16；卡片间距 16
- 标题行：15/600 + 右侧操作；副说明 11 `text/tertiary`
- 顶部内高光：`inset 0 1px 0 rgba(255,255,255,0.04)`
- 悬停（可点击卡片）：边框 `border/strong`，背景 `bg/raised`，120ms
- 静态信息卡不整块悬停变色，避免误以为可点

### 5.8 指标与图表

- 指标值 21/600 等宽；单位 11 `text/tertiary`
- 变化量：正向 `success`，负向 `danger`，中性 `text/tertiary`
- 图表网格线 `rgba(255,255,255,0.04)`；柱体青绿→深青渐变
- 高亮柱使用 `accent`，其余柱 `rgba(53,214,168,0.35)`
- 柱体悬停显示数值气泡；图表不依赖颜色传达唯一信息

### 5.9 列表与表格

- 行高使用语义令牌：单行 32、任务清单 38、双行项目 40（紧凑 28）
- 悬停 `bg/raised`；选中 `accent/soft`
- 行尾操作默认隐藏，悬停/聚焦时显示，避免视觉噪音
- 主列 13/500，次列 11 `text/tertiary`
- 数字右对齐并使用等宽

### 5.10 状态徽标

- 结构：6px 圆点 + 11/500 文本
- 运行中：`accent`（呼吸）；成功/健康：`success`；维护：`warning`；失败：`danger`；停止：`text/tertiary`
- 不使用整块彩色背景；仅允许 `accent/soft` 作为选中行底色

### 5.11 Toast

- 位置：窗口右下角，距边缘 20；不遮挡页头、页签与主操作
- 背景 `bg/raised`，1px `border/strong`，圆角 10，浮动阴影
- 结构：状态图标 + 标题 + 说明 + 可选动作 + 关闭
- 成功 2.4s 自动消失；警告/错误 6s；带动作 8s
- 进入 200ms 上滑淡入；退出 160ms 下滑淡出
- 主窗口与设置窗口各自独立，不互相抢占

### 5.12 模态与解锁弹层

- Overlay `overlay` + `backdrop-filter: blur(6px)`
- 面板最大宽 560，圆角 16，内边距 24
- 危险确认：标题 + 说明 + 取消（次）+ 确认（危险）
- 打开时焦点落在首个输入/取消按钮；Esc 关闭；焦点循环限制在弹层内
- 锁定态解锁弹层挂在主窗口最上层，命令面板在其下

### 5.13 空态、加载、错误

- 空态：线性图标 28 + 标题 15 + 说明 12 + 一个主/次动作
- 加载：<300ms 不显示；超过则显示 16px 旋转环 + 12px 文案
- 错误：`danger` 图标 + 可读原因 + 重试按钮；不显示堆栈
- 骨架屏仅用于首屏列表，使用 1.2s 低对比扫光

---

## 6. 交互与动效

### 6.1 时长与曲线

| Token | 值 | 用途 |
| --- | --- | --- |
| `motion/instant` | 90ms | 按下、图标切换 |
| `motion/fast` | 120ms | 悬停、背景变化 |
| `motion/base` | 160ms | 页签、页面切换、面板展开 |
| `motion/slow` | 200ms | 模态、Toast 进入 |
| `ease/standard` | `cubic-bezier(0.2, 0.8, 0.2, 1)` | 大多数进入/移动 |
| `ease/exit` | `cubic-bezier(0.4, 0, 1, 1)` | 退出/收起 |

- 超过 200ms 的动画一律不用（Toast 停留时间除外）
- 页面切换：淡入 + 向上 4px，160ms
- 用户开启「减弱动态效果」时：所有位移与动画时长归零，仅保留即时状态变化

### 6.2 状态矩阵

| 元素 | Hover | Pressed | Focus-visible | Selected |
| --- | --- | --- | --- | --- |
| 图标栏按钮 | 底色 raised，图标变亮 | scale .98 | 焦点环 | 青绿左条 + soft 底 |
| 侧栏行 | raised | active | 焦点环 | soft 底 + 左条 |
| 主按钮 | accent/hover | accent/pressed + scale .98 | 焦点环 | — |
| 次按钮 | raised | active | 焦点环 | — |
| 页签 | 文字变亮 | — | 焦点环 | 青绿下划线 |
| 卡片（可点） | 边框变强 + raised | scale .995 | 焦点环 | — |
| 输入框 | 边框 strong | — | accent 边框 + soft 环 | — |

### 6.3 细节

- 焦点环只对 `:focus-visible` 显示，鼠标点击不显示
- 可点击整行必须有 `cursor: pointer` 与 hover 反馈
- 拖拽：被拖项 `opacity: .55`，落点显示 2px 青绿指示线
- 复制成功：Toast + 图标短暂切换为对勾 600ms
- 运行中状态点 1.8s 呼吸；停止后立即静止
- 危险操作：二次确认 → 执行中按钮禁用 → 成功/失败 Toast
- 滚动条宽 8，thumb `border/strong`，悬停 `text/disabled`

---

## 7. 信息架构与页面骨架

```text
┌──────────────────────────────────────────────────────────────┐
│ Rail 64  │ 侧栏 248 │ 页头 52：标题 + 元信息 + 动作            │
│ 红绿灯    │ 搜索     ├────────────────────────────────────────┤
│ 图标      │ 分组/项目 │ 页签 44                                │
│          │          ├────────────────────────────────────────┤
│          │          │ 内容区：卡片 / 列表 / 输出              │
│          │ 底部统计  │ padding 24，卡片间距 16                 │
├──────────┴──────────┴────────────────────────────────────────┤
│ 状态栏 30：保存 · 分支 · 技术栈 │ 运行 · 部署 · 备份 · 密码库 · 通知 │
└──────────────────────────────────────────────────────────────┘
```

约束：

- 页面不出现「窗口标题 / 页签名 / 页内大标题」三层重复
- 项目页头部合并为一行工具栏：页签靠左、操作靠右
- 每页动作区最多 1 主 + 2 次 + 1 溢出
- 保存动作只在有未保存改动时出现
- 高风险删除收进溢出菜单，危险操作放最后并保留二次确认

---

## 8. 可访问性

- 正文对比度 ≥ 7:1；次要文字 ≥ 4.5:1
- 所有交互元素可 Tab 到达，顺序与视觉顺序一致
- 焦点环 2px + 2px offset，颜色 `focus`
- 状态不能只靠颜色：圆点 + 文本/图标
- 图标按钮必须有 `aria-label`；气泡包含名称与快捷键
- 最小点击区域 28×28，图标按钮 32×32
- 支持系统「减少动态效果」与「提高对比度」
- Toast 不抢焦点；错误提示使用 `role="alert"`

---

## 9. 从 v1 迁移

| v1 | v2 | 说明 |
| --- | --- | --- |
| 极光玻璃铺满窗口 | 仅图标栏保留玻璃 | 内容区改实底 |
| 强调色紫/蓝渐变 | 单一青绿 `#35D6A8` | 减少装饰色 |
| 卡片 `RadiusXL 12` | 保持 12 | 视觉连续 |
| 大面板 `Radius2XL 20` | 16 | 更紧凑 |
| 阴影浮层 | 保持浮层阴影 | 静态卡片去阴影 |
| 字号 9–32 | 10–30 | 提高可读性下限 |
| 行高 28/32/36/40 | 保持 | 不增加迁移成本 |
| `RowToolbar 44` | 52 | 页头容纳更多动作 |
| 侧栏 208 | 248（可拖 208–320） | 容纳路径副行 |
| 状态色整块 | 圆点 + 文本 | 降低噪音 |
| 顶部标题栏 44 | 移除，红绿灯并入图标栏 | 消除三层标题，内容上移 |
| 无底部状态栏 | 30px 图标状态栏 | 集中常驻系统状态 |

开发落地时，优先替换 `internal/ui/design/tokens.go` 与 `colors.go`，
再按组件逐个调整 `internal/ui/widget`，最后校准各页面间距。

---

## 10. 原型

主窗口原型为**单文件多屏**：[portal-main-graphite.html](prototypes/portal-main-graphite.html)

- 点击页签或按 `⌘1`–`⌘7` 切换项目页面
- 点击图标栏切换全局模块：项目、服务器管理、账号管理、使用帮助
- 点击状态栏 `⌘K` 或按 `⌘K` 打开命令面板，`Esc` 关闭
- 支持 `#tasks`、`#git`、`#docs`、`#servers`、`#accounts`、`#serverlib`、`#accountlib`、`#help`、`#palette` 直接定位

![主窗口概览](prototypes/portal-main-graphite.png)

### 10.1 页面清单

| 页面 | 布局（px） | 核心内容 | 渲染图 |
| --- | --- | --- | --- |
| 概览 | 左 1fr + 右 340 | 项目信息、运行指标、最近任务、部署状态、快速操作、备注 | [PNG](prototypes/portal-main-graphite.png) |
| 任务 | 360 + 1fr | 分组任务列表、运行输出终端、停止/清空/复制、运行信息 | [PNG](prototypes/portal-tasks-graphite.png) |
| Git | 205 / 1fr / 330 | 分支、提交历史、提交详情、差异预览 | [PNG](prototypes/portal-git-graphite.png) |
| 文档 | 205 / 1fr / 1fr | 文件树、Markdown 编辑、实时预览 | [PNG](prototypes/portal-docs-graphite.png) |
| 服务器 | 245 / 1fr / 330 | 服务器列表、远端命令终端、部署参数、部署历史 | [PNG](prototypes/portal-servers-graphite.png) |
| 账号 | 270 / 1fr | 账号列表、凭据、自动填充、关联项目、最近使用 | [PNG](prototypes/portal-accounts-graphite.png) |
| 服务器管理（全局） | 1fr + 330，顶部 4 指标 | 资产概览、规格与连接、管理入口、关联项目、部署历史、连接健康、资产提醒 | [PNG](prototypes/portal-serverlib-graphite.png) |
| 账号管理（全局） | 1fr + 330，顶部 4 指标 | 凭据、自动填充、关联项目与服务器、最近使用、安全检查、密码库状态 | [PNG](prototypes/portal-accountlib-graphite.png) |
| 使用帮助 | 1fr + 310 | 搜索、快速入口卡、常用快捷键、故障排查、版本与文档入口 | [PNG](prototypes/portal-help-graphite.png) |
| 命令面板 | 560 浮层 | 动作 / 项目 / 服务器 / 账号分组、键盘提示 | [PNG](prototypes/portal-palette-graphite.png) |

> 项目页保留页签与页头动作区；全局模块隐藏页签，由图标栏切换侧栏与页头。

### 10.2 页面动作区

| 页面 | 次按钮 | 主按钮 | 溢出菜单 |
| --- | --- | --- | --- |
| 概览 | 打开目录 | 运行任务 | ⋯ |
| 任务 | 新建任务 | 批量运行 | ⋯ |
| Git | 刷新 | 拉取 | ⋯ |
| 文档 | 搜索 | 新建文档 | ⋯ |
| 服务器 | 连接测试 | 部署 | ⋯ |
| 账号 | 搜索 | 新建账号 | ⋯ |
| 服务器管理 | 导入 | 添加服务器 | ⋯ |
| 账号管理 | 导出 | 新建账号 | ⋯ |
| 使用帮助 | 打开文档 | 报告问题 | ⋯ |

### 10.3 设置窗口

设置是**独立窗口**，默认 780×600（最小同尺寸），可放大；原型按 920×780 展示。
窗口不设系统标题栏：顶部 38px 顶栏放红绿灯与「设置」，左侧 200px 分类栏，右侧内容滚动。
设置项**即时生效**，没有「保存 / 取消」；每个小节是一张卡片，标题与说明在上，控件在下。

| 分类 | 覆盖的功能 | 渲染图 |
| --- | --- | --- |
| 通用 | 默认终端 / 编辑器（自动识别、自定义应用、设为默认、移除、恢复自动列表、选择本机应用）；任务结束通知；账号与面板链接是否在应用内打开 | [PNG](prototypes/portal-settings-prefs-graphite.png) |
| 外观 | 主题卡（主题、主色调）；窗口背景卡（效果预览带、背景类型与模式面板、整体 / 内容区不透明度、最近使用）；Markdown 预览卡（风格预设、代码高亮、正文字号、正文行高、链接颜色、真实渲染的效果预览）；页头「恢复默认外观」（仅自定义时出现，二次确认） | [PNG](prototypes/portal-settings-appearance-graphite.png) |
| 快捷键 | 8 个分组 38 个动作；录制中状态；单条重置；恢复全部默认 | [PNG](prototypes/portal-settings-keys-graphite.png) |
| 资产归属 | 项目「所属」与服务器「所属公司」共用的清单；添加 / 移除；被引用时二次确认、旧值保留 | [PNG](prototypes/portal-settings-owners-graphite.png) |
| 密码库 | 状态与立即锁定；主密码修改与钥匙串托管；闲置自动锁定 1 / 5 / 15 / 30 分钟；自动填充开关；删除密码库（⋯ 菜单 + 二次确认） | [PNG](prototypes/portal-settings-vault-graphite.png) |
| 备份与导出 | 服务器 / 账号 / 任务历史导出，可选包含密码；坚果云 WebDAV 账号与应用密码；立即备份、每日自动备份；云端备份列表与恢复 | [PNG](prototypes/portal-settings-backup-graphite.png) |
| 关于 Portal | 版本与检查更新、本机统计、数据结构与备份格式、数据位置、更新窗口说明 | [PNG](prototypes/portal-settings-about-graphite.png) |
| 解锁密码库（弹层） | 主密码输入、错误行、取消 / 用钥匙串解锁 / 解锁 | [PNG](prototypes/portal-settings-unlock-graphite.png) |

原型文件：[portal-settings-graphite.html](prototypes/portal-settings-graphite.html)，支持
`#prefs`、`#appearance`、`#keys`、`#owners`、`#vault`、`#backup`、`#about`、`#unlock` 定位；
主窗口图标栏的「设置」按钮可直接跳转。

#### 10.3.1 外观页：三张同构卡片

外观页与「通用 · 默认应用」共用一套骨架：不透明 `design.CardSurface` + 1px `t.Border`、
`RadiusXL 12`、内边距 16；层级只靠字号字重与描边，不加玻璃、不加阴影、不加动效。
整页三张同构卡：**主题** / **窗口背景** / **Markdown 预览**。

**宽度换算**（`internal/ui/pages/settings/layout.go`）：

- 内容宽 = 窗口宽 − 274（2×SpaceMD 24 + 左栏 200 + 2×Space2XL 48 + 边框 2），`c.Size()` 是窗口内容尺寸
- 卡片宽 = min(内容宽, 800)，`Section.ContentMax = 800`，页头动作与卡片右缘对齐
- 卡片内宽 = 卡片宽 − 2×16 − 2；字段列宽 = (内宽 − 16) / 2，内宽 ≥ 440 时成对字段两列并排，否则单列
- 单字段块宽度上限 380（与「默认应用」单卡上限一致）

| 窗口宽 | 内容宽 | 卡片宽 | 卡片内宽 | 字段列宽 | 单字段宽 |
| --- | --- | --- | --- | --- | --- |
| 780（最小 / 默认） | 506 | 506 | 472 | 2×228 | 380 |
| 920 | 646 | 646 | 612 | 2×298 | 380 |
| 1120 | 846 | 800（右余 46） | 766 | 2×375 | 380 |
| 1600+ | 1326 | 800 | 766 | 2×375 | 380 |
| 620（伪窄窗） | 346 | 346 | 312 | 单列 312 | 312 |

**组件尺寸与写法**：

| 组件 | 规格 | 写法 |
| --- | --- | --- |
| 卡片 | FillWidth、Max 800、pad 16、r12、区块间距 12 | `sectionCard`（`Sub.Card = true`）、`widget.Tile(card, t, RadiusXL)` |
| 卡头标题行 | 标题 FontTitle 15/600；右侧动作 24 高（仅条件出现） | Row + Spacer + `cardAction` |
| 字段块 | 字段名 FontBody 13/600；主控件；说明 FontSmall 12（≤2 行）；块内 gap 8 | `fieldBlock(c, fieldOpts{Label, Caption, Hint, Action}, control)` |
| 成对字段 | 内宽 ≥ 440 → Row（Gap 16、两列等宽）；否则 Column 堆叠 | `fieldRow(c, buildA, buildB)` |
| 下拉 Select | FillWidth、MinHeight 32（`appearanceControlH`）、无障碍名 = 字段名 | `ui.Select(...).Label(name).FillWidth().MinHeight(32)` |
| 滑杆行 | Row FillWidth、MinHeight 32、Slider `Grow(1).MinWidth(0)` + 定宽右对齐读数（52% / 36° / 40%暗化 / 58px / 64倍） | `sliderWithValue(c, sliderSpec{...})`（Grow 在 Row 中实测生效） |
| 颜色入口 | 32 高、r8、t.Surface 底 + 1px t.Border；20×20 色块 + HEX + Spacer +「更改…」 | `colorPopover(c, label, color, draft, apply)` |
| 行内文字动作 | 24 高、pad 0/8、r6、12/500；常态 TextMuted、accent 变体 t.Accent | `cardAction(c, text, label, icon, accent)` |
| 缩略图（预设 / 历史） | 78×46、r6、Clip；名字 FontCaption 11 muted；选中 2px accent 描边 | `backgroundPresetRow` / `backgroundHistoryChip` |
| 当前背景图片 | 132×74、r6、clip；可拖入替换；右侧「已选择本地图片」+ 更换 / 清除 | `backgroundImageThumb` |
| 背景效果预览带 | 全卡内宽 × 84、r8、Clip；`widget.PaintBackdropPreview` + 内容面板（`design.ContentSurfaceAlpha`）+ 三行示意 | `backgroundPreview` |
| Markdown 效果预览 | 全卡内宽、`design.ContentSurface` 底 + 1px t.Border + r8 + pad 16；真实 `markdown.View` 渲染固定示例 | `widget.MarkdownSamplePreview(c, style)` |
| 页面头动作 | 「恢复默认外观」仅在自定义时渲染；二次确认后执行，历史保留 | `resetAppearanceAction` + `SettingsConfirmResetAppearance` |

**无条件可用、但当前无可见效果的三项**（产品待定，界面保持诚实展示、不做假预览）：
「主题」「主色调」在 Graphite v2 恒深色下不改变界面；「内容区不透明度」只作用于主窗口
（预览带的内容面板用 `design.ContentSurfaceAlpha` 绘制，将来恢复半透明会自动生效）。

**文案与反馈要点**：

- 每种背景类型在「背景类型」下拉下方给一句模式说明（如「默认背景：石墨底与极弱的左缘环境光。」），
  原散在模式面板里的长段说明与空状态行一律去掉
- 图片模式三态：空态只有拖放区（整区可点、可聚焦、可拖入，无障碍名「拖入或选择背景图片」）；
  已选显示当前图 + 更换 / 清除 + 填充方式 / 图片暗化；缺失只留警告行 + 清除 + 拖放区
- 恢复入口分层：页头「恢复默认外观」（仅自定义，二次确认）→ 卡头「恢复默认风格」（仅 Markdown 自定义）
  → 字段行内「恢复默认」（无障碍名「恢复默认主色调」/「恢复默认链接颜色」，即时生效不加确认）
- 破坏性动作「清空背景历史」先二次确认（默认按钮为取消）；「清除背景图片」不加确认
- 选色器去掉重复的面板标题与「色块 + HEX」预览行，常用色加当前色 2px accent 选中态

### 10.4 首次引导

首次启动（或在「设置 → 首次引导」重播）打开独立引导窗口：**860×600 固定尺寸**，
不可缩放、最小化、最大化；无系统标题栏，只保留红绿灯；关闭窗口视为完成引导。

- 两栏布局：左栏 380（强调色染面板）放步骤圆点、320×320 插图与 `n / 5`；右栏 442 放标题、说明与要点
- 五步：欢迎（四张能力卡）、项目、服务器、账号、完成
- 底部导航：左侧「跳过」（最后一步隐藏）、右侧「上一步」（首步隐藏）与「下一步」，最后一步变为「开始使用」
- 插图用线性风格：强调色描边 + 低透明度色块，不使用照片或彩色渐变背景
- 引导不修改已有数据；完成后写入 `onboarded` 标记，下次启动不再自动弹出

| 步骤 | 内容 | 渲染图 |
| --- | --- | --- |
| 01 欢迎 | Portal 品牌、副标题与四张能力卡（本地项目 / 远端服务器 / 账号凭据 / 云端备份） | [PNG](prototypes/portal-onboard-welcome-graphite.png) |
| 02 项目 | 添加文件夹、运行任务、Git 与文档，3 条要点 | [PNG](prototypes/portal-onboard-projects-graphite.png) |
| 03 服务器 | SSH、部署、面板、规格与到期，4 条要点 | [PNG](prototypes/portal-onboard-servers-graphite.png) |
| 04 账号 | 域名与凭据、钥匙串存储、按项目引用，3 条要点 | [PNG](prototypes/portal-onboard-accounts-graphite.png) |
| 05 完成 | 4 条可立即上手的事项与「开始使用」 | [PNG](prototypes/portal-onboard-finish-graphite.png) |

原型文件：[portal-onboard-graphite.html](prototypes/portal-onboard-graphite.html)，支持
`#welcome`、`#projects`、`#servers`、`#accounts`、`#finish` 定位；← / → 切换步骤，`Esc` 等同于跳过。
设置窗口左栏底部的「首次引导」可直接跳转。

### 10.5 交互

- 页签切换内容与页头动作区；动作区随页面变化，不共用「运行任务」
- 图标栏切换项目 / 服务器管理 / 账号管理 / 使用帮助；全局模块隐藏项目页签，侧栏、页头与图标选中态同步切换
- 状态栏图标：运行任务数、部署健康、自动备份、密码库、通知；`⌘K` 打开命令面板
- 命令面板按「动作 → 项目 → 服务器 → 账号」分组，当前项有青绿左条
- 列表行/分支/文件/服务器/账号点击后有选中态，行尾操作在悬停时显现
- 任务页运行输出支持自动滚动、停止、清空、复制；终端光标 1.1s 闪烁
- Toast 由操作触发，位于状态栏上方，不遮挡页头与页签
- 设置窗口：左侧分类切换右侧内容；键位录制期间暂停其它快捷键，`Esc` 取消；危险动作收进 ⋯ 并二次确认
- 开启「减少动态效果」后，入场、呼吸、光标闪烁全部降级

---

## 11. 设计检查清单

发布前逐项确认：

- [ ] 是否只使用 token，没有硬编码颜色/字号/圆角
- [ ] 青绿面积是否克制（不超过单屏 8%）
- [ ] 内容区是否实底，玻璃是否只在图标栏/浮层
- [ ] 每页动作区是否 ≤ 1 主 + 2 次 + 1 溢出
- [ ] 危险操作是否收进溢出菜单并二次确认
- [ ] 所有状态是否同时有颜色与文本
- [ ] 所有可点击元素是否有 hover、focus-visible、disabled
- [ ] 键盘能否完成主要流程
- [ ] 深色与浅色主题对比度是否达标
- [ ] 开启「减少动态效果」后是否仍然可用
- [ ] 空态/加载/错误是否都有明确下一步
