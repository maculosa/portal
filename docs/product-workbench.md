# Portal 个人工作台 · 产品简报 v1（Phase 1 信息架构）

> 作者：龚作台（workbench-product-designer）
> 日期：2026-12-28
> 范围：只定定位、信息架构、模块优先级、数据模型、验收标准。视觉落地交给 `liquid-glass-designer`，实现交给 `mygo-engineer`。
> 依据：`internal/domain/{model,project,task}.go`、`internal/storage/{store,model}.go`、`internal/ui/shell/{shell,rail,sidebar,pages,shellroute,shortcuts,palettehost,statusbar,contracts}.go`、`internal/ui/palettestate/*`、`internal/ui/shell/shortcut/actions.go`、`docs/ui-design-system.md`。

---

## 0. 一页纸定位

**产品一句话**：Portal 现在是一个「项目 / 服务器 / 账号」的工具箱；改造后它是一个**本地优先的个人工作台**——念头、待办、笔记和开发资产住在同一个窗口，捕捉、整理、执行、回顾都不离开键盘。

**目标用户**：
- 主用户：一人多线的自驱型知识工作者与独立开发者（就是现有 Portal 用户本人）：白天写代码、晚上处理杂事，任务在脑子里、便签里、聊天里三处飘。
- 使用节奏：早上打开一次（决定今天做什么）→ 白天碎片化捕捉 3–10 条 → 傍晚整理一次收件箱 → 睡前 2 分钟回顾。
- 前置约束：不想再装第二个 App、不想注册账号、不想把私人记录交给云端。

**要解决的 3 个核心痛点**（按强度排序）：

| # | 痛点 | 现状 | 工作台的回应 |
|---|---|---|---|
| 1 | **念头没有落点** | Portal 只收「物」（项目/服务器/账号），不收「事」。想到一件事时要么开备忘录 App，要么忘掉。 | 任何页面 `⌘N` / `⌘K` 直接打字回车 → 进收件箱；本机 `portal.json`，零网络、零账号。 |
| 2 | **收进来的东西没有出口** | 备忘录类工具只进不出，三个月后没人打开。 | 收件箱每条必须有归属：安排到今天 / 以后再说 / 转成笔记 / 归档。今日页只呈现「今天真正要做的」。 |
| 3 | **一天结束不知道自己做了什么** | Portal 有运行历史，但没有「我」的历史。 | 回顾页从真实数据（完成项、捕捉数、新笔记）算出每日记录，不手填、不漏记。 |

**与旧 Portal 的关系（一句话价值主张）**：**工作台管「事」，工具箱管「物」**——旧能力（项目七页签、服务器、账号、帮助、部署、备份、密码库）一个不删、路由不变，整体退到图标栏下半段「工具箱」；上半段是新增的「工作台」四页。两者通过工作项上的 `projectId` 弱关联，不复制彼此的数据。

**MVP 边界**：纯本地，无云同步、无 AI、无协作、无多窗口、无系统级全局快捷键。全部交互在单窗口内，只用 `ui` 包现有控件（按钮 / 输入框 / 列表 / 分段 / 复选 / 弹层）实现，可被 `ui.Tester` 驱动。

---

## 1. 核心任务流

> 每条 ≤ 6 步；「失败回退」写的是退化路径，不允许出现死路。

### T1 早晨启动（冷启动 → 知道今天做什么）

| 项 | 内容 |
|---|---|
| 触发 | 打开 Portal 窗口 |
| 页面 | `/w/today`（今日） |
| 步骤 | ① 启动落在今日（见 §3.3 决策）→ ② 侧栏显示「12月28日 周日 / 今日 0 / 3 完成」→ ③ 主区顶部就是捕捉框，光标已可输入 → ④ 看「今日」分组 → ⑤ 看「已过期」分组（若有）→ ⑥ 直接勾掉第一条 |
| 反馈 | 勾选即落盘，状态栏「已保存 09:12」刷新；行变灰并移到已完成区（或直接消失，见 §6.1） |
| 结束状态 | 至少完成 1 条，或从收件箱挑出 3 条安排到今天 |
| 失败回退 | 数据文件损坏 → `storage.Load` 已备份为 `portal.json.bak` 并以空库启动，首帧 toast 沿用现文案；工作台显示首次引导空态 |

### T2 捕捉（贯穿全天，≤ 3 次操作）

| 项 | 内容 |
|---|---|
| 触发 | 任何页面的 `⌘N`；或 `⌘K` 命令面板直接打字回车；或今日页捕捉框 |
| 页面 | 浮于当前页（不切页）／今日页顶部输入框 |
| 步骤 | ① `⌘N`（非项目任务页）→ ② 今日页捕捉框获得焦点 → ③ 输入文字 → ④ 回车 |
| 反馈 | 输入框清空并保持焦点（可连续捕捉）；toast「已存入收件箱」；图标栏「收件箱」徽标 +1；状态栏「收件箱 N」更新 |
| 结束状态 | `Items` 新增一条 `status=inbox`，已写盘 |
| 失败回退 | 空输入回车 → 无操作、无 toast；写盘失败 → toast 错误「保存失败：…」且条目保留在内存，下一次任意变更重试 `persist()` |

### T3 整理（收件箱清空，单条 ≤ 6 步）

| 项 | 内容 |
|---|---|
| 触发 | 图标栏「收件箱」徽标非零时点进去 |
| 页面 | `/w/inbox` |
| 步骤 | ① 左侧列表默认选中第一条（最老）→ ② 右侧详情看/改标题 → ③ 点「今天」/「以后再说」/「转为笔记」三选一 → ④ 该条离开收件箱 → ⑤ 自动选中下一条 → ⑥ 重复直到空 |
| 反馈 | 列表实时缩短；分组计数递减；清空后主区变空态「收件箱清空了」，并给「继续捕捉」主按钮 |
| 结束状态 | `inbox` 计数 = 0；被处理的条目全部有归属（`open` + 有 `dueOn` / `open` 无 `dueOn` / 变成 `Note` / `archived`） |
| 失败回退 | 标题清空后提交 → 拒绝并保持原值（标题必填）；项目被删导致的悬空 `projectId` → 行内显示「项目已移除」，一键清除关联，不阻断整理 |

### T4 执行（今日页把事做掉）

| 项 | 内容 |
|---|---|
| 触发 | 在今日页 |
| 页面 | `/w/today` |
| 步骤 | ① 勾选复选框 → ② `status=done` + `completedAt=now` → ③ 进度文本「今日 2 / 3 完成」→ ④ （可选）点行的项目徽标跳到 `/p/{id}/overview` |
| 反馈 | 复选框即时打勾；进度条与计数更新；状态栏保存时间刷新 |
| 结束状态 | 今日分组内全部 `done`（或明确剩几条） |
| 失败回退 | 误勾 → 再点一次取消（`done` → `open`，清空 `completedAt`）；跨天后未完成条目自动进入「已过期」分组，可「顺延到今天」或「归档」 |

### T5 记录（把过程沉淀成笔记）

| 项 | 内容 |
|---|---|
| 触发 | 笔记页「新建笔记」，或收件箱某条「转为笔记」 |
| 页面 | `/w/notes`（新建/编辑）；来源为收件箱时 `/w/inbox` → `/w/notes` |
| 步骤 | ① 收件箱点「转为笔记」→ ② 跳笔记页并选中新笔记 → ③ 标题（可空）+ 正文（`ui.TextArea`，Markdown 原文）→ ④ 停止输入 500ms 或失焦 → ⑤ 自动保存 → ⑥ （可选）点「预览」或 `⌘E` 看只读渲染，再点「编辑」/ `⌘E` 回到编辑 |
| 反馈 | 页头显示「已保存 21:40」/「未保存…」；侧栏列表顺序按 `updatedAt` 重排到顶部；切进预览前先落盘（草稿不丢），切回编辑后光标回到正文末尾；预览支持 `data:` 内嵌图片、原始 HTML 块的安全子集渲染、`#标题` 页内跳转与 `mailto:` 链接，正文编辑过时按光标所在块滚到对应位置（没聚焦过正文则从顶部看起） |
| 结束状态 | `Notes` 新增/更新一条，`itemId` 记录来源 |
| 失败回退 | 保存失败 → 页头「未保存」+ toast 错误，离开页面前（`FlushIfHidden`）再试一次；原收件箱条目保留为 `archived`（可回溯），不会丢 |

### T6 回顾（2 分钟看自己做过什么）

| 项 | 内容 |
|---|---|
| 触发 | 图标栏「回顾」，或 `⌘4` |
| 页面 | `/w/review` |
| 步骤 | ① 默认「本周」→ ② 读摘要「本周完成 12 · 捕捉 9 · 新笔记 3 · 收件箱剩 2」→ ③ 看 7 日条形与按天完成清单 → ④ 写一句小结（可选）→ ⑤ 点「完成本次回顾」 |
| 反馈 | 按钮变「已回顾 · 今天」，`Reviews` 写入当天一条（同日重复则覆盖）；「连续回顾 N 天」更新 |
| 结束状态 | 当天 `Review` 存在（`date` = 今天） |
| 失败回退 | 无数据 → 空态「这周还没有记录」+ 主按钮「去今日页」；区间切换无数据时显示对应空态，不显示 0 值图表 |

---

## 2. 信息架构

### 2.1 图标栏（Rail）两段结构

```text
Rail 80 DIP
├── 品牌标记（现有 logo，不变）
├── ── 工作台（新增，上段） ──
│   ├── 今日        label「切换到今日」      /w/today
│   ├── 收件箱      label「切换到收件箱」    /w/inbox     ← 徽标：待整理条数（>0 才显示）
│   ├── 笔记        label「切换到笔记」      /w/notes
│   └── 回顾        label「切换到回顾」      /w/review
├── ── 分隔线（1 DIP，不参与焦点） ──
├── ── 工具箱（现有三项，位置下移，id / label / 行为全部不变） ──
│   ├── 项目        label「切换到项目」      /p/...
│   ├── 服务器      label「切换到服务器」    /s/...
│   └── 账号        label「切换到账号」      /accounts/...
├── Spacer
├── 搜索（命令面板，不变）
├── 帮助（不变）
└── 设置（不变）
```

**为什么这样切**（而不是新建一个「工具箱」页面把三项装进去）：
- 现有 30+ 个测试用 `tt.Click("切换到项目")` / `tt.Click("切换到服务器")` 直接点图标栏。合并成一个「工具箱」入口会让 `rail_test.go`、`serverpage_test.go`、`accountlib_test.go` 大面积重写。
- 「工具箱」在语义上是**次级入口**，在界面上就是分隔线之下的那一段——不需要再多一层页面。
- 结果：**旧测试零改动**，`moduleOf(path)`、`navModules`（拆成 `workbenchModules` + `toolboxModules` 两个切片，或者一个带 `Group` 字段的切片，见 §8 工程清单）的行为对旧三项完全不变。

**关于「帮助」**：留在底部，不进工具箱段。理由：它本来就在底部且被 `help_test.go` / `rail_test.go` 按位置与 label 断言。

### 2.2 页面地图（一级 / 二级 / 浮层）

```text
工作台（新）
├── /w/today      今日      侧栏=日期导航+今日统计；主区=捕捉框 + 今日/已过期/以后再说三段列表
├── /w/inbox      收件箱    侧栏=搜索+分段(待整理/已归档)+计数；主区=列表(40%) + 详情编辑(60%)
├── /w/notes      笔记      侧栏=搜索+笔记列表+新建按钮；主区=标题 + 正文编辑器（编辑 / Markdown 预览，⌘E）
└── /w/review     回顾      侧栏=分段(本周/本月)+指标清单；主区=摘要 + 日条形 + 按天清单 + 小结 + 确认按钮
工具箱（旧，不变）
├── /p/{id}/{tab} 项目七页签（概览/任务/Git/文档/服务器/账号/设置）
├── /s/{id}       服务器（含 /s/new）
├── /accounts/{id} 账号（含 /accounts/new）
└── /help         使用帮助
欢迎页（旧，微调）
└── /            空库引导：主 CTA 改为「进入工作台」，保留「添加项目」按钮与全部原有文案
浮层（不变 + 扩展）
├── 命令面板 ⌘K   新增：工作项/笔记候选、「捕捉…」动作、空结果时「捕捉到收件箱：<输入>」
└── toast / 解锁弹层 / 账号分组输入弹层（均不变）
```

### 2.3 每页的「唯一主任务 / 主操作 / 空态」

| 页面 | 唯一主任务 | 主操作（最多 1 主 + 1 次 + 1 溢出） | 空态文案 | 空态主操作 |
|---|---|---|---|---|
| 今日 `/w/today` | 把今天的事做完 | 主「写下一个念头」（聚焦捕捉框）／次「去收件箱挑事」 | 「今天还没有安排。用上面的输入框记一件要做的事，或从收件箱挑三件安排到今天。」 | 「写下一个念头」 |
| 收件箱 `/w/inbox` | 清空收件箱（每条都有归属） | 主（详情内）「转为今日待办」／次「归档」／溢出「删除」 | 「收件箱清空了。最近 7 天你整理了 N 条。」 | 「继续捕捉」 |
| 笔记 `/w/notes` | 把想法写成能再找到的文字 | 主「新建笔记」 | 「还没有笔记。按 ⌘N 记一条，或在收件箱把一条念头转为笔记。」 | 「新建笔记」 |
| 回顾 `/w/review` | 2 分钟看清自己做过什么 | 主「完成本次回顾」 | 「这周还没有记录。先去完成一件今天的事。」 | 「去今日页」 |
| 欢迎页 `/` | 把新人送进工作台 | 主「进入工作台」／次「添加项目」（label 必须保留「添加项目」） | 已是空态 | — |

### 2.4 模块 → 侧栏 → 主区 的结构表

| 模块 | 侧栏内容 | 侧栏默认选中项 | 主区 |
|---|---|---|---|
| 今日 | 日期标题（`12月28日 周日`）／`前一天` `后一天` `回到今天` 三个按钮／进度「今日 2 / 3 完成」／「去整理收件箱 N」按钮／`已过期 N · 以后再说 N` 两行只读统计 | 无（侧栏不是列表） | 捕捉框 + 三段列表（今日 / 已过期 / 以后再说折叠） |
| 收件箱 | 搜索框（label「搜索收件箱」）／`ui.Segmented`「待整理 / 已归档」／底部计数「待整理 N · 最久 N 天」 | 待整理 | 左列表（40%）+ 右详情（60%）：标题输入 / 备注 textarea / 归属项目 `ui.Select` / 安排按钮组 / 转为今日待办、转为笔记、归档、删除 |
| 笔记 | 搜索框（label「搜索笔记」）／笔记列表（`ui.List`，按 `updatedAt` 倒序，标题回落正文首行时剥 Markdown 记号）／底部「新建笔记」 | 当前编辑笔记 | 标题 `ui.TextInput` + 正文 `ui.TextArea`（Grow 1）/ 只读 Markdown 预览（两态互斥）+ 页头保存状态 + 归属项目 `ui.Select` + 来源行「来自收件箱 · 12-26」+ 归属项目行右端的「预览 / 编辑」切换按钮（`⌘E`、溢出菜单同款入口） |
| 回顾 | `ui.Segmented`「本周 / 本月」／四项指标（完成 / 捕捉 / 新笔记 / 收件箱剩余） | 本周 | 摘要行 + 7 日条形（纯 `ui.Box` 绘制）+ 按天分组清单（`ui.Collapsible`）+ 小结输入 + 「完成本次回顾」 |

> 侧栏与主区同处一张卡片、中间可拖动分栏线 —— 沿用 `shellCard` / `sideSplit` 现状，宽度仍走 `Settings.SidebarWidth`，**不新增**布局宽度字段。

### 2.5 路由表（新增 / 保留）

| 路由 | 模块 | 说明 |
|---|---|---|
| `/w/today` | workbench | 默认首页（见 §3.3） |
| `/w/inbox` | workbench | 收件箱 |
| `/w/notes` | workbench | 笔记（选中态不放路由，放内存 state） |
| `/w/review` | workbench | 回顾 |
| `/p/{id}/{tab}` `/p/{id}` | projects | 不变 |
| `/s/{id}` | servers | 不变 |
| `/accounts/{id}` `/accounts/new` | accounts | 不变 |
| `/help` | —（底部入口） | 不变 |
| `/` | —（欢迎页） | 保留，仅空库/未引导时使用 |

`moduleOf(path)` 增加一条：`strings.HasPrefix(path, "/w/")` → `moduleWorkbench`。`currentModule()`、`switchModule`、`navCtl.RememberPath` 机制完全复用（工作台四页互切会记住上次停留的子页）。

### 2.6 默认首页：冲突与决策（**需要主理人确认**）

**冲突**：`rail_test.go` 有两条断言把「启动 = 最近项目页（或无项目 = 欢迎页）」写死了：
- `TestModuleRailProjectsDefault`：空库启动断言 `app.currentModule() == moduleProjects`，并要求侧栏是「搜索项目」；
- `TestModuleRailSwitch`：有项目启动断言 `app.router.Path() == projectRoute(pid, "overview")`。

**推荐方案（测试零改动）**：把「是否进工作台」挂在**已有的 `Settings.Onboarded`** 上，不新增字段。

```go
// shellroute.go
func startPath(s *storage.Store) string {
    if s.Settings().Onboarded {           // 老用户（完成过引导）与新用户引导后 → 工作台
        return pathToday
    }
    // 未完成引导：保持原行为（最近项目页 / 欢迎页），首帧由引导窗口接管
    ...原有逻辑...
}
```

- 真实用户：`Onboarded=true`（老版本已写过）→ 迁移后启动直接进工作台 ✅
- 全新用户：先走现有引导窗口 → 结束调用 `store.SetOnboarded()` → 下次启动进工作台；引导窗口关闭后主动 `a.router.Replace(pathToday)` 一次，首次体验也不落空。
- 现有测试：`testApp` 用空 `tempDir` 的 `storage.Load`，`Onboarded=false` → 走原逻辑 → **`rail_test` / `shell_test` / `backup_restore_test` 全绿，一条都不用改**。

**备选方案 B**（不推荐）：无条件 `startPath = pathToday`，同时把上面两条断言改成新期望。代价：改 2 个测试文件 3 条断言 + 复盘「测试是否掩盖回归」；收益只是省掉一次 `Onboarded` 判断。若主理人认为「默认首页必须是工作台而且与引导状态无关」，选 B，但请在评审记录里显式标注这 3 条断言是**有意的行为变更**。

### 2.7 旧路由与旧入口如何继续可用

- 所有旧路径字符串、`projectRoute/serverRoute/accountRoute`、`tabNames/tabLabels` **一字不改**。
- 旧图标栏三项仍在同一位置区域（只整体下移，`rail_test` 里的 `rail.X+rail.W > cardLeft` 等几何断言只比较横坐标，不受纵向位置影响）。
- `welcome` 页继续保留全部文案与「添加项目」按钮（`pages_test.TestWelcomeCopyMentionsVault`、`shell_test.TestWelcomeAddAndSelect` 依赖），只在它上方加一个主 CTA「进入工作台」。
- 命令面板原有动作/候选/分组顺序不变，只在 `groupOrder` 里**插入**两个新分组（工作项、笔记）并把新动作追加到动作列表尾部——`palette_test` 里 `groups[0]==GroupAction`、`groups[1]==GroupProject` 的断言针对的是自造候选集，不受影响。

---

## 3. 模块与优先级

### 3.1 P0（五个模块，PR 拆 5 步，每步可独立合并）

| # | 模块 | 解决什么 | 依赖 | 风险 |
|---|---|---|---|---|
| **P0-1** | 工作台骨架与 IA 重组 | 图标栏两段、`/w/*` 路由、`moduleWorkbench`、侧栏分派、`startPath` 切换、欢迎页主 CTA | 无 | 中：`navModules` 结构改动会牵动 `rail.go` 的 `cur` 高亮逻辑与 `rail_test` 的 "切换到项目" 断言 → 必须保持 label 逐字一致 |
| **P0-2** | 快速捕捉（含命令面板动作） | 念头有落点（痛点 1）。今日页捕捉框 + `⌘N` + `⌘K` 直启 + 空结果 CreateHit | P0-1、P0-5 数据层 | 低：只是一个输入框 + 一条 `AddItem` |
| **P0-3** | 今日 | 「现在要做什么」。三段列表、勾选完成、日期前后翻、顺延过期项、收件箱入口 | P0-1、P0-5 | 中：列表是混合行（分组头 + 工作项），需照 `domain.GroupEntries` 的模式写纯函数并可单测 |
| **P0-4** | 收件箱 | 有出口（痛点 2）。列表 + 详情编辑 + 四个去向动作 + 批量勾选归档 | P0-1、P0-5 | 中：详情草稿与列表选中态同步（换选中项时草稿要重载） |
| **P0-5** | 工作台数据层 + 回顾 + 笔记 | 也可拆为「数据层（storage/domain）」先落，再上「笔记」「回顾」两个页面 | 无 | 中：`domain.Version` 2→3 必须同时改 `migrateV1` 守卫（见 §4.3，**这是本轮唯一的数据损坏风险点**） |

> 计数口径：P0-1..P0-5 正好 5 个模块，其中 5 涵盖笔记页与回顾页两个页面（它们共享同一份派生数据与同一次落盘路径，拆开会让 P0 变 6 个）。

### 3.2 P0 功能点逐条清单（每条都能被 `ui.Tester` 验证）

**P0-1 骨架**
1. `navModules` 拆两段：上段 4 项（今日/收件箱/笔记/回顾），下段 3 项（项目/服务器/账号），中间一条 1 DIP 分隔线（装饰，不参与焦点，不加 label）。
2. 四项 label 分别为「切换到今日」「切换到收件箱」「切换到笔记」「切换到回顾」，并带 `action` 供 `buttonTip` 拼快捷键。
3. 新增常量 `pathToday="/w/today"`、`pathInbox="/w/inbox"`、`pathNotes="/w/notes"`、`pathReview="/w/review"`、`moduleWorkbench="workbench"`。
4. `moduleOf` 识别 `/w/`；`defaultModulePath("workbench")` → `pathToday`。
5. `router` 的 `contentPage` switch 增加四条 `/w/*` 分支，落 `a.workbenchPage(c, r)`。
6. 侧栏分派：`sidebar()` 在 `moduleWorkbench` 时调 `a.workbenchSidebar(c)`，再按 `router.Path()` 分到今日/收件箱/笔记/回顾四个侧栏构建函数。
7. 欢迎页新增主按钮「进入工作台」→ `router.Replace(pathToday)`；原有「添加项目」按钮与四张卡片文案不动。
8. 页标题 `setPageTitle` 在四个工作台页面分别设为「今日」「收件箱」「笔记」「回顾」。

**P0-2 快速捕捉**
9. 今日页顶部 `ui.TextInput`，`Placeholder`/`Label` 均为「快速捕捉」，`Placeholder` 文案「记一件要做的事，回车存入收件箱」。
10. 回车提交：`TrimSpace` 非空才建条；成功后清空输入、保持焦点、toast「已存入收件箱」（`notifySuccess`）。
11. 提交超长：`Title` 截断到 120 个 rune，不报错，不静默丢字（截断后在 toast 里附带「已截断」）。
12. `⌘N`（动作 `wb.capture`）在**非**项目任务页生效：切到 `/w/today` 并把焦点交给捕捉框（`Field.Focus()`）。项目任务页的 `⌘N` 仍是「新建任务」（`actTaskNew`）。
13. 图标栏「收件箱」项显示待整理数徽标；`待整理 = 0` 时不显示任何数字文本。
14. 命令面板新增动作「捕捉到收件箱…」（ID `action:capture`，Detail「打开今日页并把光标放到捕捉框」）。
15. 命令面板**无结果**时，`CreateHits` 在首位插入一条「捕捉到收件箱：「<输入>」」（ID `capture`）；回车 → 直接建条（不跳页），面板关闭 + toast。`新建项目…` 保留（`palette_test` 依赖该文案）。

**P0-3 今日**
16. 列表行由纯函数 `workstate.TodayEntries(items, date) []TodayEntry` 生成：三段头（`今日 N` / `已过期 N` / `以后再说 N`）+ 工作项行；与 `domain.GroupEntries` 同构（`Header bool`，头行不可选中）。
17. 排序：今日段按 `createdAt` 升序；已过期段按 `dueOn` 升序再 `createdAt` 升序；以后再说段按 `createdAt` 降序（最新的冲动排前）。
18. 每行一个 `ui.Checkbox`（label 为该项标题，供 `Tester` 点中）；勾选 → `status=done`、`completedAt=now`、落盘。
19. 已完成项**留在列表**但移到「今日」段末尾并置灰（可再点取消）。理由：勾掉时行不位移，避免鼠标误点下一行；「移出列表」留给归档。
20. 侧栏「前一天」「后一天」「回到今天」三个按钮切换 `Today.Date`（字符串日期，`YYYY-MM-DD`）；非今天时页头显示该日期且主按钮变「回到今天」。
21. 已过期段的头行右侧提供「全部顺延到今天」按钮：把该段所有项 `dueOn` 改为今天。
22. 侧栏「去整理收件箱 N」按钮 → `router.Push(pathInbox)`；N 为 0 时该行不渲染。
23. 空态：无任何 `open` 项且无已完成项时显示空态文案 + 主按钮「写下一个念头」（点击聚焦捕捉框）。

**P0-4 收件箱**
24. 左侧列表用 `ui.List` + `ListState.Selected`；默认选中第一条；处理完一条后选中下一条（用 `workstate.NextInboxID` 纯函数，可单测）。
25. `ui.Segmented`「待整理 / 已归档」切换：已归档段显示 `status=archived`，按 `archivedAt` 降序，只读（可「放回收件箱」）。
26. 详情面板字段：标题（`ui.TextInput`，必填）、备注（`ui.TextArea`）、归属项目（`ui.Select`，选项 = 「不关联」+ 全部项目名，重名时后缀路径末段）、安排按钮组三个按钮：「今天」「明天」「以后再说」。
27. 四个去向动作：`转为今日待办`（`status=open, dueOn=today`）、`以后再说`（`status=open, dueOn=""`）、`转为笔记`（建 `Note`，原项 `status=archived` 且记 `noteId`）、`归档`（`status=archived, archivedAt=now`）、`删除`（进溢出菜单 + 二次确认，用现有 `askConfirm`）。
28. 批量：列表多选（`ListState.Selection`）后，页头出现「归档所选（N）」，一次把选中项归档。
29. 年龄提示：`createdAt` 超过 7 天的条目在列表行显示「已搁置 N 天」，行内用语义色圆点 + 文本（不只靠颜色，遵守设计规范 §8）。
30. 搜索：过滤 `title+body`，忽略大小写；搜索框 label「搜索收件箱」，`⌘F` 聚焦（复用 `navCtl.RequestSearchFocus`）。
31. 空态与计数：`待整理 0` 时主区显示空态文案（含最近 7 天整理条数）。

**P0-5 数据层 + 笔记 + 回顾**
32. `domain`：新增 `Workbench`/`WorkItem`/`Note`/`Review` 四个类型与状态常量（见 §4.1）。
33. `domain`：`NormalizeWorkItem(*WorkItem, now time.Time)`（清空白、校验 status 合法、inbox 项不允许带 `dueOn`）、`NormalizeTitle`（截断 120 rune）、`NormalizeNote`（正文 ≤ 20000 rune）。
34. `storage`：`Workbench()`、`Items()`、`ItemByID`、`AddItem`、`UpdateItem`、`RemoveItem`、`Notes()`、`NoteByID`、`AddNote`、`UpdateNote`、`RemoveNote`、`Reviews()`、`SaveReview`（同日覆盖）。
35. `storage`：`Remove(projectID)` 时同步清掉工作项上的 `projectId`/`taskId`（保留条目），并清掉笔记上的 `projectId`。
36. 笔记页：侧栏列表 + 标题 + 正文；输入 500ms 防抖自动保存 + 失焦立即保存 + 离开模块时 `FlushIfHidden`；页头显示「已保存 hh:mm」/「未保存…」。
36b. 笔记 Markdown：正文仍以 Markdown 原文保存在 `Note.Body`（不新增字段）；编辑 / 只读预览两态互斥（`NotesState.Mode`），入口为归属项目行右端切换按钮、`⌘E`（`wb.noteToggle`）与笔记溢出菜单首项；预览用 mygo `ui/markdown`（`parser.GFM`：表格、任务列表、删除线、自动链接），共享能力集中在 `internal/ui/widget/markdown.go`（`NewMarkdownOptions` / `DecodeDataImage` / `HTMLToMarkdown` / `MarkdownCaretBlock`），笔记页与概览页备注共用。链接规则：`http://` / `https://` 走 `openIn` 交系统浏览器；`mailto:` 经 `opener.Open(dock.KindURL, …)` 交系统邮件（失败 toast「打开失败：…」）；`#标题` 在预览内按标题 slug 滚动；`javascript:` / `file:` / 相对路径等其它协议一律忽略。`data:` 内嵌图片仅接受 `;base64` 的 `image/*`：URI 长度 ≤ 8 MiB、位图像素 ≤ 2^25、SVG 字节 ≤ 2 MiB，损坏或超限保持 alt 占位文本、不发起网络请求。原始 HTML 块经 `richtext.ParseHTML` 转为安全 Markdown 再渲染（剥除 `script`/`style` 等、丢弃样式属性、清洗危险链接）；解析不出内容的块（如只含 `<script>`）回退为等宽灰字原文、不执行。`Table`/`<hr>` 等按 Markdown 对应语法渲染（`<hr>` → 分隔线）。列表标题回落正文首行时剥除 Markdown 结构记号（`workstate.firstMarkdownLine`）。
37. 笔记来源行：`itemId` 存在时显示「来自收件箱 · 12-26」，点它跳回收件箱并选中该条（已是 archived 则落在已归档段）。
38. 回顾页：`ui.Segmented`「本周 / 本月」；摘要四项；7 日（或 30 日）条形用 `ui.Box` 高度百分比绘制（不引图表库）；按天清单用 `ui.Collapsible`；小结 `ui.TextInput`；「完成本次回顾」按钮 → `SaveReview`。
39. 回顾派生数据走纯函数：`workstate.Stats(items, notes, from, to) workstate.Summary`（完成数/捕捉数/新笔记数/每日明细），可单测。
40. 连续回顾天数：`workstate.ReviewStreak(reviews, today)` 纯函数；侧栏显示「连续 N 天」（N=0 不显示）。

### 3.3 P1（本轮不做，但字段/结构预留）

| 项 | 为什么现在不做 | 预留 |
|---|---|---|
| 工作项标签（tag） | 又一个分类维度，MVP 用「归属项目」已经够；多级标签是失控点 | `WorkItem` 预留 `Tags []string` 字段但不上 UI，P1 再加（加字段不破坏往返测试） |
| 笔记置顶 | 列表按 `updatedAt` 倒序足够 | 沿用 `PinnedAt time.Time` 惯例，P1 再加 |
| 工作项拖拽排序 | `ui.List` 无拖拽重排能力，代价高、收益低 | 不改顺序即可（今日按创建时间） |
| 首次引导加「工作台」屏 | `onboard_view_test.go` 逐屏断言 5 屏文案与按钮，加屏要改测试 | P1 单独一轮，连同测试更新 |
| 从项目任务批量导入为工作项 | 会造成双份真相（见 §4.4） | 只保留「引用单个任务」的手动入口 |
| 归档浏览/恢复 UI | 已归档段已能「放回收件箱」，够用 | P1 做「已归档」独立页 |
| 每周自动生成回顾草稿 | 需要定时器 + 文案生成 | P1 |

### 3.4 明确不做（MVP 范围外）

- 云同步、账号体系、多设备冲突合并（`NutstoreBackup` 只备份 `portal.json`，天然带上工作台数据，不需要额外处理）。
- AI 摘要/自动归类/语义搜索。
- 协作、共享、评论、@人。
- 富文本编辑器（WYSIWYG）、分栏实时预览、图片粘贴（笔记正文是纯文本 / Markdown 原文，预览是只读的整块渲染；v1.3 起编辑态与预览态可一键切换）。预览只做「整块只读」：不支持分栏实时预览，不抓取远程图片（仅 `data:` 内嵌），HTML 只处理安全子集、混排行内图片仍显示 `[alt]` 文本、不自动跟随输入位置滚动（只在切进预览时按光标所在块定位一次）。
- 重复任务（recurring item）、番茄钟、计时器。
- 系统级全局快捷键（`globalShortcut`）、托盘快速捕捉窗口、多窗口。
- 看板视图、时间线视图、日历月视图、拖拽排序。
- 通知红点体系：**只有图标栏收件箱徽标一个数字**，不做多级徽章、不做未读红点；提醒策略默认为「无系统通知」（`Settings.TaskNotifyOff` 语义不动）。

---

## 4. 数据模型

### 4.1 新增到 `domain.Document`

```go
// domain/model.go
const Version = 3 // 由 2 升到 3；理由见 §4.3

type Document struct {
    Version  int       `json:"version"`
    Settings Settings  `json:"settings"`
    Projects []Project `json:"projects"`
    Servers  []Server  `json:"servers,omitempty"`
    Accounts []Account `json:"accounts,omitempty"`
    // Workbench 是个人工作台的数据（收件箱 / 待办 / 笔记 / 回顾日志）。
    // 全部字段可空：旧文件没有这个对象时按零值处理（空工作台），无需迁移搬运。
    Workbench Workbench `json:"workbench,omitzero"`
}
```

```go
// domain/workbench.go（新文件）

// 工作项状态：一条实体从「捕捉」走到「完成/归档」，不拆成多张表。
const (
    ItemInbox    = "inbox"    // 收件箱待整理
    ItemOpen     = "open"     // 已整理待做；DueOn 决定它出现在今日/已过期/以后再说
    ItemDone     = "done"     // 已完成
    ItemArchived = "archived" // 归档（不再出现在今日与收件箱）
)

// 工作项来源：只用于展示与统计，不影响状态机。
const (
    SourceCapture = "capture" // 捕捉框 / 命令面板
    SourceInbox   = "inbox"   // 收件箱里手动新建
)

// 上限（rune 计数），避免输入框塞进整篇文章。
const (
    MaxItemTitle = 120
    MaxItemBody  = 4000
    MaxNoteTitle = 120
    MaxNoteBody  = 20000
)

// Workbench 是工作台的根容器：三个切片，全部按追加顺序保存。
type Workbench struct {
    Items   []WorkItem `json:"items,omitempty"`
    Notes   []Note     `json:"notes,omitempty"`
    Reviews []Review   `json:"reviews,omitempty"`
}

// WorkItem 是一条工作项：捕捉进收件箱、整理成待办、做完、归档都用同一条记录。
type WorkItem struct {
    ID          string    `json:"id"`                     // NewID()；一经创建不变
    Title       string    `json:"title"`                  // 必填，≤120 rune
    Body        string    `json:"body,omitempty"`         // 备注，纯文本
    Status      string    `json:"status"`                 // ItemInbox / ItemOpen / ItemDone / ItemArchived
    DueOn       string    `json:"dueOn,omitempty"`        // YYYY-MM-DD（本地日期）；仅 ItemOpen 允许非空
    ProjectID   string    `json:"projectId,omitempty"`    // 关联项目；空 = 不关联
    TaskID      string    `json:"taskId,omitempty"`       // 关联项目任务（与 ProjectID 成对）
    NoteID      string    `json:"noteId,omitempty"`       // 由本条转出的笔记（ItemArchived 时保留回溯）
    Source      string    `json:"source,omitempty"`       // SourceCapture / SourceInbox
    Tags        []string  `json:"tags,omitempty"`         // P1 预留：本轮不上 UI
    CreatedAt   time.Time `json:"createdAt"`
    UpdatedAt   time.Time `json:"updatedAt,omitzero"`
    CompletedAt time.Time `json:"completedAt,omitzero"`
    ArchivedAt  time.Time `json:"archivedAt,omitzero"`
}

// Note 是工作台笔记：标题可空，正文是纯文本 / Markdown 原文。
type Note struct {
    ID        string    `json:"id"`
    Title     string    `json:"title"`              // 可空；列表显示时回落到正文首行
    Body      string    `json:"body"`               // ≤20000 rune
    ProjectID string    `json:"projectId,omitempty"`
    ItemID    string    `json:"itemId,omitempty"`   // 来源工作项（收件箱「转为笔记」）
    CreatedAt time.Time `json:"createdAt"`
    UpdatedAt time.Time `json:"updatedAt,omitzero"`
}

// Review 是一次回顾确认：一天最多一条，同日重复确认覆盖。
// DoneCount / Captured / NoteCount 是「当时的快照」——历史条目以后被归档或删除，
// 不应改写当时看到的事实，因此这里是刻意的冗余，与「同一事实只存一份」不冲突。
type Review struct {
    Date      string    `json:"date"`      // YYYY-MM-DD，唯一键
    DoneCount int       `json:"doneCount"` // 当天 completedAt 落在该日的工作项数
    Captured  int       `json:"captured"`  // 当天 createdAt 落在该日的工作项数
    NoteCount int       `json:"noteCount"` // 当天新建/更新的笔记数
    Note      string    `json:"note,omitempty"` // 一句话小结，可空
    At        time.Time `json:"at"`            // 确认时间
}
```

**为什么 `DueOn` 用字符串不用 `time.Time`**：日期是「本地日历上的哪一天」，不是时刻。`time.Time` 带时区与时、分、秒，比较与序列化都会引入「今天算哪天」的歧义（仓库里 `ScheduleDailyAt` 已用字符串的同类先例）。`YYYY-MM-DD` 在同年内可直接字符串比较；跨年场景下请用 `workstate.DateBefore(a, b)`（先比长度再字典序，或解析后比较）——建议直接实现 `DateCmp`，**不要**在业务代码里裸用 `<`。

### 4.2 排序 / 索引规则

| 场景 | 规则 | 实现位置 |
|---|---|---|
| 收件箱待整理 | `status==inbox`，按 `createdAt` 升序（最老的最上面，先清老的） | `workstate.InboxItems` |
| 收件箱已归档 | `status==archived`，按 `archivedAt` 降序 | 同上 |
| 今日「今日」段 | `status==open && dueOn==date`，`createdAt` 升序；已完成的排在段末 | `workstate.TodayEntries` |
| 今日「已过期」段 | `status==open && dueOn!="" && dueOn < date`，`dueOn` 升序再 `createdAt` 升序 | 同上 |
| 今日「以后再说」段 | `status==open && dueOn==""`，`createdAt` 降序 | 同上 |
| 笔记列表 | `updatedAt` 降序（零值排最后） | `workstate.NoteEntries` |
| 回顾按天清单 | 日期倒序；日内按 `completedAt` 升序 | `workstate.Summary` |
| 搜索 | 内存过滤（`title+body` 归一化后 `strings.Contains`），不走 `docstate` 文档索引 | `workstate.Filter*` |

不建新索引文件、不加缓存：工作项量级预计 ≤ 5000 条，`portal.json` 全量落在 1 MB 内；全量 `json.MarshalIndent` + 原子写（现有 `Save`）在毫秒级。**若未来条目破万再考虑分文件**（P1 记录，不在本轮）。

### 4.3 版本与兼容：升到 `Version = 3`（含一个必须修的数据损坏点）

**决定**：升到 3。

**理由**：
1. 本次不是给既有实体加可选字段，而是新增**三类实体 + 状态机**。版本号是「文件语义」的锚点，未来若要做同步 ID、归档策略调整，需要能判断「这份文件有没有工作台」。
2. `Workbench` 用 `omitzero`，零值时不出现在 JSON 里——旧文件写回来不会凭空多出一个空对象，往返测试（`Load → Save → 逐字节对比`）不需要改。
3. 成本只有两处改动（下面 1 和 2），可测。

**必须同时做的两件事（不改会静默损坏用户数据）**：

1. 改 `storage.migrateV1` 的守卫与落版本号（现在写死成 `domain.Version`，一旦 `Version` 变 3 就会把 v2 文件当成 v1 迁移）：
   ```go
   func (s *Store) migrateV1(data []byte) {
       if s.doc.Version >= 2 { // 原来是 >= domain.Version
           return
       }
       ...
       s.doc.Version = 2 // 原来是 = domain.Version
   }
   ```
   不加这一行改动，任何 `version:2` 的文件都会走进 v1 分支：`legacyDocV1` 把 `projects[].accounts` 里的**引用**（`{accountId, dir}`）当成 v1 账号解析 → 因为字段名不匹配，`id`/`name` 为空 → 会追加若干 ID 为空的全局账号，并用空 `accountId` 的引用**整表替换** `Projects[i].Accounts`。即：**用户的项目账号关联会全部丢失**。

2. 新增 `migrateV2`，串在 `migrateLinkSettings` 之后：
   ```go
   // applyLoadedDocument 的顺序：migrateV1 → migrateLinkSettings → migrateV2
   func (s *Store) migrateV2(data []byte) {
       if s.doc.Version >= 3 {
           return
       }
       // v3 只新增可空字段（workbench），没有需要搬运的数据；这里只把版本号写实。
       s.doc.Version = 3
   }
   ```
   `applyDefaults` 不动：`Workbench` 是值类型，零值即「空工作台」，无需 `nil` 判空。

**往返与兼容的 4 个测试（P0 验收项）**：
- `TestLoadV2DocumentKeepsAccounts`：写入一份带 `version:2`、含 1 个项目 + 1 条账号引用的 JSON → `Load` 后 `Accounts` 不新增、`Projects[0].Accounts` 保持原引用，`Version == 3`。
- `TestWorkbenchRoundTrip`：`AddItem`/`AddNote`/`SaveReview` → `Save` → 重新 `Load` → 字段逐项相等（含 `omitzero` 字段的零值不落盘）。
- `TestOldDocumentLoadsWithEmptyWorkbench`：`version:2` 且无 `workbench` 字段 → 加载后 `Workbench.Items/Notes/Reviews` 长度为 0，不 panic。
- `TestSaveDropsEmptyWorkbench`：空工作台保存后 JSON 文本里不含 `"workbench"`。

### 4.4 与现有 `Project` / `Task` 的关系（不做双份真相）

| 问题 | 结论 | 理由 |
|---|---|---|
| 工作项能否指向项目？ | 能，`ProjectID` 弱引用 | 展示一个项目名徽标 + 可点时跳 `/p/{id}/overview`；不复制项目名称字段（避免改名后不一致） |
| 工作项能否指向任务？ | 能，`TaskID`（必须与 `ProjectID` 成对） | 只作为「去跑这个任务」的跳转，不把 `command/dir/env` 复制进工作项 |
| 项目任务要不要自动映射成工作项？ | **不做**。(a) 任务有 `ScheduleMode` 与运行历史，进收件箱语义错误；(b) 任务改名/改命令后工作项会成为过期快照；(c) 启动时批量插入会污染现有围绕 `p.Tasks` 顺序与分组的测试 | 需要时由用户手动「转为今日待办」，生成一条 `open` 项并用 `TaskID` 指回去 |
| 项目被删除时？ | `store.Remove(projectID)` 追加：清空所有工作项的 `projectId`/`taskId`、清空笔记的 `projectId`（**不删条目**） | 用户写下的字比项目元数据更值钱；悬空引用会变成「项目已移除」徽标 |
| 任务被删除时？ | `Project.Tasks` 里删除任务时同步清 `TaskID`（保留工作项） | 同上。若怕漏改，UI 侧统一用 `workstate.ResolveProject/ResolveTask` 兜底显示「已移除」 |
| 工作台要不要反向写 `Project.Notes`？ | 不写 | 项目备注（`notesCtl`）是项目字段，工作台笔记是独立实体；两者只在 UI 上提供跳转，不做双向同步 |

**一句话**：`Project.Tasks` 仍然是「可执行命令」的唯一真相；`Workbench.Items` 是「我决定要做的事」的唯一真相；两者之间是引用，不是复制。

---

## 5. 状态与交互

### 5.1 状态归属：新增 `internal/ui/workstate` 包（与 `taskstate` / `docstate` 同构）

```go
package workstate

// Controller 持有工作台四页的全部会话状态（内存，不落盘）。
type Controller struct {
    Today  TodayState
    Inbox  InboxState
    Notes  NotesState
    Review ReviewState
}

type TodayState struct {
    Date        string       // YYYY-MM-DD；默认今天
    Capture     string       // 捕捉输入框草稿
    CaptureFocus bool        // 下一帧把焦点交给捕捉框
    List        ui.ListState // 三段列表（Key = 行 ID，Header 行用 "h:today" 之类）
    Selected    string       // 选中的工作项 ID
    Collapsed   map[string]bool // 段折叠：overdue / someday
}

type InboxState struct {
    Filter   int    // 0=待整理 1=已归档（ui.Segmented 下标）
    Query    string // 搜索词
    Selected string // 选中项 ID
    List     ui.ListState
    // 详情草稿：进入选中项时装载，改动即写草稿，点动作时整条提交
    Draft    ItemDraft
    DraftFor string // 草稿对应的条目 ID；与 Selected 不一致时下一帧重载
    Checked  map[string]bool // 批量勾选
}

type ItemDraft struct { Title, Body, ProjectID string; DuePreset int } // 0=今天 1=明天 2=以后再说

type NotesState struct {
    Query     string
    Selected  string
    Title     string
    Body      string
    ProjectID string
    DraftFor  string    // 当前编辑器装载的笔记 ID（"" = 新建）
    Dirty     bool
    SaveAt    time.Time // 最近一次成功保存时间
    Mode      int       // 0=编辑 1=Markdown 预览（跨笔记沿用；新建/删除/清空回编辑）
    ModeFocus bool      // 下一帧把焦点交给切换后的目标（一次性）
    List      ui.ListState
}

type ReviewState struct {
    Range int    // 0=本周 1=本月
    Note  string // 小结草稿
}
```

**要点**：
- **草稿与选中项的同步规则（最容易出 bug 的地方）**：`InboxState.DraftFor != Selected` 时，在构建详情面板的**同一帧**把 `Draft` 重新装载为选中项的值，并把 `DraftFor` 置成 `Selected`。禁止在列表的点击回调里改草稿——回调发生在上一帧，列表构建在本帧，顺序会错。
- **保存时机**：捕捉、勾选、整理动作 → 立刻 `persist()`（不防抖，丢一条捕捉的代价远大于写一次 1 MB 文件）；笔记正文 → 500ms 防抖 + 失焦立即 + `FlushIfHidden()`（复用 `notesctl` 那套模式，但**必须是独立 Controller**，不能和项目备注的 `a.notesCtl` 共用，否则切换模块会互相冲掉）。
- `FlushIfHidden` 挂到 `View` 末尾（现已有 `a.notesCtl.FlushIfHidden()`），再加一行 `a.workCtl.FlushIfHidden()`。

### 5.2 各页面的必需状态清单（实现检查表）

| 页面 | 选中项 | 草稿 | 过滤 | 输入框 | 折叠 | 列表状态 |
|---|---|---|---|---|---|---|
| 今日 | `Today.Selected` | `Today.Capture` | — | 捕捉框（+ 焦点请求） | `Collapsed{overdue,someday}` | `Today.List`（含 Key） |
| 收件箱 | `Inbox.Selected` + `Checked` | `Inbox.Draft` + `DraftFor` | `Inbox.Filter` + `Query` | 搜索框 / 标题 / 备注 | —（已归档段平铺） | `Inbox.List`（Selected + Selection） |
| 笔记 | `Notes.Selected`、`DraftFor` | `Notes.Title/Body/ProjectID` + `Dirty` + `Notes.Mode` / `ModeFocus` | `Notes.Query` | 搜索框 / 标题 / 正文 | — | `Notes.List` |
| 回顾 | `Review.Range` | `Review.Note` | — | 小结输入框 | 按天 `ui.Collapsible`（各组状态可用 `map[string]bool`） | — |

### 5.3 空态 / 错误态 / 首次使用引导

| 情形 | 界面 | 文案（可直接用） |
|---|---|---|
| 工作台全空（`Items`/`Notes`/`Reviews` 都空） | 今日页：捕捉框 + 三行引导卡（1 捕捉 2 整理 3 回顾） | 「工作台是空的。先记下三件要做的事——按 ⌘N 或在下面输入框回车。」 |
| 今日为空但有收件箱条目 | 今日主区：空态 + 次按钮 | 「今天还没有安排。收件箱里有 N 条待整理，挑几件安排到今天。」 |
| 收件箱空 | 主区空态 | 「收件箱清空了。最近 7 天你整理了 N 条。」 |
| 收件箱为空过 7 天 | 同上，副文案「休息一下，或者记一条新想法」 | — |
| 笔记空 | 主区空态 | 「还没有笔记。按 ⌘N 记一条，或在收件箱把一条念头转为笔记。」 |
| 笔记预览态正文为空 | 预览区一行占位文本（不进空态块，仍可切回编辑） | 「这条笔记还没有正文，切回编辑写点什么」 |
| 概览备注预览态为空 | 备注卡片预览区一行占位文本（不写数据） | 「还没有备注，切回编辑写点什么」 |
| 回顾区间无数据 | 主区空态（**不画 0 值条形**） | 「这周还没有记录。先去完成一件今天的事。」 |
| 无项目 | 收件箱详情的项目选择器只有「不关联」 | 选择器下方一行提示「还没有项目，可在工具箱 → 项目 里添加」（纯文本，不做按钮） |
| 悬空项目引用 | 行内徽标「项目已移除」+ 详情里一个「清除关联」按钮 | — |
| 保存失败 | toast 错误 + 页头「未保存」 | 「保存失败：<err>。数据仍在内存，下次改动会重试。」 |
| 数据文件损坏 | 沿用现有流程（备份 `.bak` + 空库启动 + 首帧 toast） | 现有文案不变 |
| 标题为空提交 | 详情标题框回填原值 + 顶部一行警告 | 「标题不能为空」 |
| 首次进入工作台 | **不做**独立引导流；用空态承载（加引导屏会撞 `onboard_view_test.go` 的 5 屏断言） | — |

### 5.4 命令面板（`palettestate`）要新增的动作与候选

新增分组（插入到 `groupOrder` 的「动作」之后、「项目」之前）：
```go
GroupItem = "工作项"
GroupNote = "笔记"
var groupOrder = []string{GroupAction, GroupItem, GroupNote, GroupProject, GroupServer, GroupAccount}
```

新增动作（追加在 `Actions()` 现有 5 条之后，顺序稳定）：

| ID | Title | Detail | 行为 |
|---|---|---|---|
| `action:capture` | 捕捉到收件箱… | 打开今日页并把光标放到捕捉框 | `SwitchToToday()` + `FocusCapture()` |
| `action:goto-today` | 打开「今日」 | — | `SwitchToToday()` |
| `action:goto-inbox` | 打开「收件箱」 | 显示「待整理 N 条」 | `SwitchToInbox()` |
| `action:goto-notes` | 打开「笔记」 | — | `SwitchToNotes()` |
| `action:goto-review` | 打开「回顾」 | — | `SwitchToReview()` |

新增实体候选：

| ID | Category | Title | Detail | Body（可搜） | Run |
|---|---|---|---|---|---|
| `item:<id>` | 工作项 | `Title` | 「待整理 · 12-26」／「今天到期」／「已完成」 | `Body` + 项目名 | 跳到所在页面并选中 |
| `note:<id>` | 笔记 | 标题（空则正文首行 40 字，先剥 Markdown 记号并跳过代码围栏 / 表格分隔行 / 水平线） | 「笔记 · 12-26」 | `Body` | 跳 `/w/notes` 并选中 |

新增无结果创建入口（`CreateHits`，插到首位）：`capture`（`捕捉到收件箱：「<query>」`，Detail「直接存入收件箱，回车不跳页」）。
`Host` 接口新增：`Workbench() domain.Workbench`、`SwitchToToday/Inbox/Notes/Review()`、`CaptureItem(text string)`、`OpenItem(id string)`、`OpenNote(id string)`。
**注意**：`palettestate.Host` 目前只有 `App` 一个实现（`palettestate` 包内无测试、用例都在 `shell/palette_test.go` 且用真实 `App`），所以扩接口不会打断任何 fake。

### 5.5 状态栏要显示什么

现有顺序：`● 已保存 hh:mm │ 分支 │ 运行时版本 … 运行中任务 / 备份 / 密码库 / 部署健康 / ⌘K / 版本号`。

新增两项（**只加不改**，既有条目文案与顺序不动，`statusbar_test.go` 不受影响）：

| 位置 | 内容 | 显示条件 | 交互 |
|---|---|---|---|
| 左侧，「已保存」之后 | `☐ 收件箱 N`（`statusText` 文案「收件箱 N」） | 仅 `N > 0` 时渲染；N=0 时不占位 | 点击 → `/w/inbox`，tooltip「收件箱待整理 · N」 |
| 左侧，「收件箱」之后 | `今日 x / y` | 仅在工作台模块渲染 | 点击 → `/w/today`，tooltip「今日进度」 |

不显示：连续回顾天数（放回顾页侧栏）、笔记计数。

### 5.6 键盘与快捷入口（新增 `workbench` 分组）

新增 `shortcut` 动作（`GroupWorkbench = "workbench"`，加在 `GroupGlobal` 与 `GroupNav` 之间）：

| 按键 | 动作 ID | 名称 | 作用域 | 冲突检查 |
|---|---|---|---|---|
| `⌘1` | `wb.today` | 打开今日 | 工作台模块 | 与项目页 `nav.tab1` 同键；两处注册互斥（`pageShortcuts` 只在 `/p/*` 注册），已有先例（`⌘F` 同时是 `app.search` 与 `git.search`） |
| `⌘2` | `wb.inbox` | 打开收件箱 | 工作台模块 | 同上 |
| `⌘3` | `wb.notes` | 打开笔记 | 工作台模块 | 同上 |
| `⌘4` | `wb.review` | 打开回顾 | 工作台模块 | 同上 |
| `⌘N` | `wb.capture` | 捕捉到收件箱 | 全局（项目任务页除外） | 与 `ActTaskNew`/`ActServerNew`/`ActAccountNew` 同键，均限定各自模块，不共存 |
| `⌘↵` | `wb.done` | 完成 / 取消完成选中项 | 今日、收件箱 | 全仓库未占用（`⌘↵` 只在面板内部当「连续操作」用过，不走动作注册表） |
| `⌘⌫` | `wb.archive` | 归档选中项（收件箱）/ 移出（今日） | 今日、收件箱 | 与 `project.remove`/`account.remove`/`server.remove` 同键，模块互斥 |
| `⌘⇧M` | `wb.toNote` | 转为笔记 | 收件箱 | 未占用 |
| `⌘E` | `wb.noteToggle` | 笔记编辑 / 预览切换（也切换概览页备注） | 笔记页、概览页签 | 与文档页 `doc.toggle` 同键；只在各自页面分派：`workbenchShortcuts` 按 `path` 过滤，`projectShortcuts` 仅 `tab == tabNames[0]` 时注册（其它页签的 `⌘E` 各有归属），两页不在一帧共存 |
| `Esc` | — | 退出详情编辑 / 清空捕捉框 | 工作台 | 现有 `taskShortcuts` 同款写法：`c.Shortcut(0, ui.KeyEscape)` |

**注册位置**（照现有 `appShortcuts` / `pageShortcuts` 的模式）：
- `a.workbenchShortcuts(c)`：在 `View` 里紧跟 `appShortcuts` 调用，**每帧无条件注册**、只在动作体里判断当前模块与状态（仓库既有教训：条件注册会吞掉状态刚变化后的第一次按键）。
- `wb.capture` 需要两条路径：在工作台模块内 → 聚焦捕捉框；在其它模块 → `router.Replace(pathToday)` + 置 `Today.CaptureFocus`。
- `⌘1..4` 的注册条件：`moduleOf(router.Path()) == moduleWorkbench || router.Path() == pathWelcome`。项目页注册自己的 `nav.tabN`，两者不在一帧共存。

**焦点流转（键盘可达性硬要求）**：
1. 启动落今日 → 第一帧 `Today.CaptureFocus = true`（构造 `App` 时按 `Onboarded` 置位）→ 用户可直接打字。
2. 捕捉框回车后焦点**留在捕捉框**（连续捕捉）。
3. 收件箱：列表 `ListState.Selected` 跟随 `Inbox.Selected`；从列表切换选中项后，详情面板的标题框不自动抢焦点（否则用户按 `⌘↵` 会被输入框吃掉）。显式 `Tab` 才进详情。
4. 今日：`Tab` 顺序 = 捕捉框 → 今日各行复选 → 已过期段按钮 → 以后再说段。

---

## 6. 验收标准（可观测、可测）

### 6.1 P0 首屏与主流程（每条都可写成 `ui.Tester` 断言）

1. **默认落地**：`store.Settings().Onboarded == true` 且无项目时启动，`app.router.Path() == "/w/today"`；首帧 `tt.HasText("快速捕捉")` 为真（无需 `Frame()` 重试）。
2. **测试环境不回归**：`Onboarded == false` 时启动路径与改造前一致（有项目 → 最近项目概览；无项目 → `/`），`rail_test.go` / `shell_test.go` / `backup_restore_test.go` 全部原样通过。
3. **三步内记录一条待办**：在 `/p/{id}/overview` 上按 `⌘N` → 焦点落在「快速捕捉」（`tt.Focused("快速捕捉")`）→ `tt.Type("给张三回电话")` → `tt.Key(0, ui.KeyEnter)` → 断言 `len(store.Workbench().Items) == 1`、`Items[0].Status == "inbox"`、`tt.HasText("已存入收件箱")`、捕捉框已清空（`app.workCtl.Today.Capture == ""`）。
4. **旧路由仍可用**：`tt.Click("切换到项目")` → 侧栏出现「搜索项目」；`tt.Click("切换到账号")`、`tt.Click("切换到服务器")` 行为与改造前一致（既有 `rail_test` 全绿即算达成）。
5. **收件箱有出口**：在 `/w/inbox` 选中第一条 → 点「今天」→ 断言该条 `Status=="open" && DueOn==today`，`/w/today` 的「今日」段包含它；点「转为笔记」→ `len(store.Workbench().Notes)==1` 且该条 `Status=="archived"` 且 `NoteID != ""`。
6. **今日完成闭环**：今日页勾选某条 → `Status=="done"`、`CompletedAt` 非零、`tt.HasText("今日 1 / 1 完成")`；再点一次 → 回到 `open`、`CompletedAt.IsZero()`。
7. **持久化往返**：捕捉一条 + 建一条笔记 + 点「完成本次回顾」→ `store.Save()` → 重新 `storage.Load(dir)` → 三类实体数量与标题一致；且 JSON 文本里不含 `"items": null`（切片为空时被 `omitempty` 省略）。
8. **V2 数据不丢**：写入 `version:2` 且含 1 账号引用 + 1 个任务的 `portal.json` → `Load` 后 `Version==3`、`Accounts` 数量不变、`Projects[0].Accounts` 引用不变、`Workbench` 为空。
9. **收件箱清空时长**：脚本化走查（3 条待整理，每条一次「今天」点击）→ 总计 3 次点击、0 次滚动即达 `待整理 0`，主区出现空态文案。
10. **冷启动可输入**：`ui.NewTester(app.View, 1100, 720)` 后首次 `Frame()` 即可 `tt.Type` 进捕捉框（UI 同步构建，无异步等待）；渲染期不得触发任何网络或磁盘 I/O（工作台路径只读内存）。
11. **徽标与状态栏一致**：`len(inbox)==2` 时，图标栏与状态栏都出现文本「2」或「收件箱 2」；清零后两处都不再渲染计数文本。
12. **命令面板**：`⌘K` → 输入「回电话」→ 无命中时首条为「捕捉到收件箱：「回电话」」→ 回车 → 面板关闭、`Items` 增加 1 条、不跳页。
13. **无红点爆炸**：除「收件箱」徽标与状态栏 `收件箱 N` / `今日 x / y` 外，工作台页面不出现任何计数徽章或未读圆点（可作为代码评审清单项 + 一条 `tt.Texts()` 断言反查）。
14. **笔记 Markdown 预览**：在 `/w/notes` 写 `# 标题` / 列表 / 表格 / 代码块 / `[链接](https://…)` → 点「预览」或 `⌘E` → 断言预览态渲染出标题文字与代码内容、不出现原始 Markdown 结构记号（二级标题 `## `、代码围栏、表格分隔行、列表短横）、`⌘E` 切回编辑后 `Body` 与 `SaveAt` 不变且笔记数不增；点 http/https 链接走系统浏览器、`javascript:`/`file:` 链接不打开任何东西；溢出菜单首项为「预览 Markdown」/「返回编辑」。
15. **笔记预览的补充能力**：正文含 `data:image/png;base64,…` 内嵌图片 → 预览加载后按真实像素尺寸渲染（坏 data URI 保留 alt 占位不崩溃）；HTML 块 `<p>你好 <b>世界</b></p>` / 带 style 的 `<div>` 渲染为文本且不出现 `<b>`/`<div`/`style=` 原文，`<script>` 块回退等宽原文不执行，HTML 里的 `https://` 链接可点、`javascript:` 只留文字；`mailto:` 链接经打开器调用（失败出现「打开失败：…」toast），大写 `MAILTO:` 同样生效；带上下文文字的 `[跳到目标](#后文目标)` 点击后目标标题滚入视口；正文聚焦并移动光标后按 `⌘E` 预览会滚到光标所在块，未聚焦正文直接 `⌘E` 从顶部显示；编辑态切换按钮无障碍名「预览」、气泡含「预览 Markdown · ⌘E」、动作图标为 `eye`，预览态为「编辑」/「返回编辑 · ⌘E」。
16. **概览备注预览**：在 `/p/{id}/overview` 的备注编辑区写 `# 标题` / 列表 → 按 `⌘E`（或点「预览备注」）→ 断言 `notesCtl.Preview() == true`、草稿先落盘到 `Project.Notes`、预览区渲染出「标题」「列表项」且不出现 Markdown 原文记号、按钮变「编辑备注」、编辑区消失；再按 `⌘E`（或点「编辑备注」）回到编辑态；空备注预览显示「还没有备注，切回编辑写点什么」且不写数据；切页签或切项目后备注回到编辑态。
17. **Markdown 预览样式自定义**：设置 → 外观 → 「Markdown 预览」小节选「紧凑」或「GitHub 风格」后，笔记预览与概览备注预览的正文高度 / 字号随之变化（紧凑更矮、GitHub 风格更大）；链接色改成 `#E8833A` 后预览链接变色；正文字号 11–18、行高 1.3–2.0 可滑杆调整，越界值夹回区间；代码高亮切「提亮标记（高对比）」后代码块 token 更亮；有自定义时显示「恢复默认风格」，点击清空全部 Markdown 设置（主色调等其它设置不受影响）并提示「已恢复默认 Markdown 风格」，入口消失；外观分类底部「恢复默认外观」连带清空 Markdown 设置；设置保存到 `portal.json` 的 `settings.markdown`，零值（默认 Graphite 风格）不写入文件，旧文件缺该字段按默认加载。

### 6.2 成功指标（全部本地可观测，不需要埋点）

| 指标 | 定义（可本地计算） | 目标 | 反向指标 |
|---|---|---|---|
| **北极星：每日捕捉数** | `Workbench.Items` 中 `createdAt` 落在当天的条数（源 `capture`） | ≥ 3 条/天 | — |
| **收件箱清零率** | 近 7 天进入 `inbox` 的条目中，7 天内离开 `inbox` 的比例 | ≥ 70% | **收件箱里 `createdAt` 超过 7 天的条数**，目标 ≤ 5 条（> 10 条说明收件箱又变成死信箱） |
| **今日完成率** | `dueOn==当天` 的条目中 `status==done` 的占比 | ≥ 60% | 连续 3 天完成率 < 30% → 说明「今日」被当垃圾桶，需要收窄承诺 |
| **连续回顾天数** | `Reviews` 里连续的 `date` 长度 | ≥ 3 天（首次 1 周内） | 连续 7 天无 `Review` → 回顾入口价值不足，P1 要加提醒 |
| **整理耗时** | 从打开收件箱到清空（手工计时，MVP 阶段用自测记录） | 单条 ≤ 8 秒，5 条 ≤ 2 分钟 | — |

指标怎么算：全部从 `portal.json` 即可算出（无额外字段），一个 `workstate.Stats` 纯函数覆盖；如需在界面上看，属于 P1「统计」视图，**不放在首页**。

---

## 7. 交给设计 / 工程的重点

### 7.1 给设计（刘璃 / `liquid-glass-designer`）

**必须遵守的既有约束（不要推翻）**：
- 视觉基调沿用 `docs/ui-design-system.md` v2 Graphite：内容区实底、只有图标栏是玻璃、单一青绿信号色、1px 发丝线、状态 = 圆点 + 文本（不能只靠颜色）。
- 每页动作区上限：**1 主 + 1 次 + 1 溢出**，工作台四页按这个上限做。
- 侧栏 248 DIP（可拖 208–320，宽度走 `Settings.SidebarWidth`，**不新增宽度字段**）；页头 52；状态栏 30；内容 padding 24 / 卡片间距 16。
- 列表行高、复选、输入框、分段控件全部复用 `internal/ui/widget` 与 `internal/ui/design` 现有 token，不新造控件族。

**需要你设计并给到最小决策的 5 件事**（按影响面排序）：
1. **图标栏两段的分隔表达**：1 条分隔线 + 是否需要一个分组语义（例如上段是否加一个"工作台"极简文字标签或仅靠间距）。约束：分隔线是装饰，不能带 `Label`，不能进焦点顺序；上段 4 项的图标需与现有 `folderIcon/serverIcon/keyIcon` 同一笔画风格。
2. **「今日」行的信息层级**：一行里要同时表达「标题（主）／项目徽标（可选）／已搁置或到期提示（可选）／复选框」。需要定：单行还是双行、徽标的视觉重量（不要抢标题）、已完成行的降级强度（不是隐藏）。
3. **收集箱左右分栏比例与详情动作组**：列表 40% / 详情 60% 是否合适；「今天 / 明天 / 以后再说」三个并列按钮做成按钮组还是分段控件（建议分段控件：互斥、单选、可 Tab）。
4. **收件箱徽标**：图标栏 40×40 方块右上角的数字徽标尺寸/位置/最大位数（>99 显示 `99+`），以及它是否参与无障碍名（建议：徽标文本并入图标按钮的 `Label`，如「切换到收件箱，2 条待整理」——但注意**现有测试用 `tt.Click("切换到收件箱")`**，所以 `Label` 必须仍是纯「切换到收件箱」，数量走 `Tooltip`/独立文本节点）。
5. **回顾页的 7 日条形**：用 `ui.Box` 高度百分比实现（不引图表库）时的最大高度、空值表达（不画柱子，也不要画 0 高的空框）、以及"今天"这一根是否强调。

**不要做的事**：不要为工作台新增一套配色/玻璃材质；不要把空态做成插画大图；不要在今日页放统计图表（统计属于回顾页）；不要引入多于 1 个强调色。

### 7.2 给工程（戈迈 / `mygo-engineer`）

**硬约束**
- 纯 Go、零 cgo，只用 `ui` 包现有控件：`ui.List`（`ListState` + `Key` + `Selected`）、`ui.Checkbox` / `ui.CheckboxState`、`ui.TextInput`、`ui.TextArea`、`ui.Segmented`、`ui.Select`、`ui.Collapsible`、`ui.Modal`、`ui.ButtonBase`。**不得**引入拖拽排序、富文本、图表库、新依赖。
- 不改任何既有路由字符串、`tabNames/tabLabels`、既有 `Label` 文案（测试用它们定位）。
- 新代码分层：`domain/workbench.go`（纯数据 + 规则函数）→ `storage/workbench.go`（读写与索引）→ `ui/workstate`（纯函数 + Controller，不依赖 `ui` 之外的包，可用纯 Go 单测）→ `ui/shell/workbench*.go`（视图）+ `ui/pages/workbench/*`（页面）。视图层不直接 `json`、不直接动 `domain.Document`。
- 变更只改内存，落盘统一走现有 `persist()`；每个写操作后立刻 `persist()`（笔记正文除外：500ms 防抖 + 失焦 + `FlushIfHidden`）。

**必须落地的序号清单（按 PR 顺序）**
1. `storage.migrateV1` 守卫改 `>= 2`、落版本改 `= 2`；新增 `migrateV2` 落 `= 3`；`applyLoadedDocument` 串成 `migrateV1 → migrateLinkSettings → migrateV2`。**先写 §4.3 那 4 个测试再改代码。**
2. `domain.Version = 3`。`domain/workbench.go`：4 个类型 + 4 个状态常量 + `NormalizeWorkItem/NormalizeNote/AddItem/CompleteItem...`（纯函数，全部带单测）。
3. `storage/workbench.go`：`Workbench()`、`Items()`、`ItemByID`、`AddItem`、`UpdateItem(id, fn)`、`RemoveItem`、`Remove(id)`（含关联清理）、`Notes()`/`NoteByID`/`AddNote`/`UpdateNote`/`RemoveNote`、`Reviews()`、`SaveReview`。指针失效约定照 `ServerByID` 的注释写清（`Do not keep across mutations`）。
4. `ui/workstate`：`TodayEntries`、`InboxItems`、`NoteEntries`、`NextInboxID`、`Stats`、`ReviewStreak`、`DateCmp`、`Filter`。全部纯函数，**不得**引用 `ui` 包的 `Element`（只允许 `ui.ListState` 这类状态结构）。
5. `rail.go`：`navModules` 改为两段（建议 `workbenchModules` + `toolboxModules` 两个变量，或给 `navModule` 加 `group` 字段并在渲染时插分隔线）；`moduleOf` 加 `/w/`；`defaultModulePath` 加 `workbench` → `pathToday`。**约束**：三个旧条目的 `id` / `label` / 行为逐字不变。**
6. `shellroute.go`：`startPath` 按 §2.6 改；`contentPage` 加 4 条 `/w/*` 分支；`setPageTitle` 四页标题。
7. `shortcuts.go` + `keymap.go` + `shortcut/actions.go`：新增 `GroupWorkbench` 与 8 个动作（§5.6），`workbenchShortcuts(c)` 在 `View` 里每帧无条件注册。加一条测试：项目页 `⌘1` 仍然切到概览、工作台 `⌘1` 仍然切到今日（同键不串）。
8. `palettestate`：`GroupItem`/`GroupNote` 插 `groupOrder`；`Actions()` 追加 5 条；`Candidates()` 追加工作项/笔记实体；`CreateHits` 首位插 `capture`；`RunHit` 加 `item:`/`note:`/`capture` 分支；`Host` 加 5 个方法（`App` 实现即可，无 fake 受影响）。
9. 页面：`pages/workbench/{today,inbox,notes,review}/page.go` + `shell/workbenchsider.go`（四个侧栏） + `shell/workbenchhost.go`（宿主适配，风格照 `palettehost.go`）。
10. `statusbar.go` 加两项（§5.5），`rail.go` 加收件箱徽标；`View` 末尾加 `a.workCtl.FlushIfHidden()`。
11. `pages.go` 的 `welcomeEmpty` 加主 CTA「进入工作台」（保留「添加项目」按钮与 4 张卡片文案）。

**性能与稳定性**
- 工作台四页是纯内存计算，**禁止**在构建帧里读盘、跑 `git`、探测目录、发通知。`Save()` 只在写操作后调一次。
- `ui.List` 必须设 `ListState.Key`（用条目 ID），否则列表增删会让焦点与选中错位——这是工作台列表最常见的回归点。
- 排序一律 `sort.SliceStable`，并用 ID 做二级比较，避免同时间戳条目顺序抖动（既有 `hitLess` 的写法可参考）。
- `settle`/重绘：捕捉提交与勾选都在回调里改状态，不需要手动 `invalidate`（`ui` 下一帧重建），但**不要**在回调里构建视图。

**回归防线（新增测试，文件名建议）**
- `storage/workbench_test.go`：§4.3 的 4 个往返/兼容测试。
- `ui/workstate/*_test.go`：`TodayEntries` 三段顺序与已完成行位置、`NextInboxID`、`Stats`（跨月边界、空数据）、`ReviewStreak`、`DateCmp`。
- `shell/workbench_test.go`：§6.1 的第 1、3、5、6、11、12 条。
- `shell/workbench_rail_test.go`：图标栏两段顺序（今日→收件箱→笔记→回顾→项目→服务器→账号）、旧三项 label 未变、分隔线不进焦点。
- 既有测试**不改一行**（这是 §2.6 方案 A 的核心验收点）；若最终选方案 B，则只允许改 `rail_test.go` 的 2 条断言并在 PR 描述里显式说明原因。

---

## 8. 交付物与后续依赖

- 本文件：`docs/product-workbench.md`（产品简报，唯一产出）。
- 下一步：`liquid-glass-designer` 依 §7.1 的 5 个决策点产出视觉方案（图标栏分段、今日行层级、收件箱分栏 + 动作组、徽标、回顾条形）。
- 之后：`mygo-engineer` 按 §7.2 的 11 步清单实施，先落 §4.3 的迁移守卫修复与 4 个往返测试，再上页面。
- 需要主理人裁决的一件事：§2.6 的默认首页方案（A：按 `Onboarded` 门控、测试零改动；B：无条件进工作台、改 2 个测试文件的 3 条断言）。**我推荐 A。**
