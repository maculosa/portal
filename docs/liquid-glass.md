# Liquid Glass 背景

- 日期：2026-11-16
- 状态：已实施（更新日志「未发布」）
- 依赖：mygo v0.8.0（`mygo.VibrancyGlass`、`VibrancyTint`、`glass.Glass{Native}`）

Portal 的窗口背景新增「Liquid Glass」类型：窗口本体使用系统玻璃材质，界面不再自绘背景，图标栏、侧栏、吸顶栏与正文面板都直接采样这层材质，得到 macOS 26 那样的磨砂与边缘折射。

## 1. 开启方式

1. 打开设置（⌘,）→「通用设置」→「窗口背景」。
2. 把「背景类型」切换为 **Liquid Glass**。

切换立即生效并落盘，之后启动沿用该设置。想回到自绘外观，把背景类型切回「极光（默认）」「内置预设」「颜色」或「图片」即可。

## 2. 各平台的呈现

| 平台 | 表现 |
|------|------|
| macOS 26+ | 真实系统玻璃（`NSGlassEffectView`）：桌面被磨砂，面板边缘有透镜折射与高光，`VibrancyTint` 染色生效 |
| macOS 26 以下 | **没有 Liquid Glass 这个效果**。窗口改用 `VibrancySidebar` 材质：桌面模糊透过窗口，染色被忽略 |
| Windows 11 22H2+ | 窗口材质可用（非 Liquid Glass），染色被忽略；带材质的窗口没有菜单栏，Alt / F10 以弹出菜单打开 |
| Linux 及其他 | 窗口无法承载材质：背景自动回退为极光，面板改用着色器玻璃 |

> 为什么不直接用 `VibrancyGlass`：macOS 26 之前它会被 mygo 映射成 `NSVisualEffectMaterial` 的 **popover 材质**（深色、近乎不透明），界面看起来像一块死黑的普通窗口。运行 `sw_vers` 查看系统版本，`ProductVersion` 主版本号 ≥ 26 才是 Tahoe。

窗口材质在系统开启「降低透明度」时会被系统替换为不透明底，此时观感与普通窗口一致，这是系统行为。

## 3. 和其他背景设置的关系

| 设置项 | 玻璃模式下的行为 |
|--------|-----------------|
| 背景不透明度 | **不显示也不生效**。玻璃模式整层不绘制，没有可淡出的自绘背景；该滑杆在玻璃模式下会隐藏，以免被误当成「界面变淡」的开关 |
| 内容区不透明度 | 生效。**首次切到玻璃模式时会自动设为 70%**（原本未手动调过时），否则默认的 100% 会把窗口材质整个盖住、看起来像没生效；之后可随时手动改回 |
| 内置预设 / 纯色 / 渐变 / 图片 | 与玻璃模式互斥，选择其中任一类型会关闭玻璃模式 |
| 最近使用 | 玻璃模式同样会记入历史，可回选 |

因为系统玻璃只能采样「窗口表面之下」的内容（桌面或 WebView 页面），它**看不到界面自己绘制的东西**。所以玻璃模式下不能同时显示自定义壁纸——这也正是它与其他背景类型互斥的原因。

## 4. 各窗口的差异

| 窗口 | 是否使用系统玻璃 | 说明 |
|------|-----------------|------|
| 主窗口 | 是 | 唯一启用了 `Vibrancy` 的窗口 |
| 设置窗口 | 否 | 独立的不透明窗口，玻璃模式下回退为极光背景 + 着色器玻璃，避免出现空白底 |
| 引导窗口 | 否 | 同上，始终使用着色器玻璃 |

## 5. 实现位置

| 层 | 文件 | 说明 |
|----|------|------|
| 窗口材质 | `cmd/portal/main.go` | `Transparent: true`、`Vibrancy: liquidGlassVibrancy()`（macOS 26+ 用 `VibrancyGlass`，更早用 `VibrancySidebar`）、`VibrancyTint` 染色 |
| 模式常量 | `internal/ui/design/background.go` | `BackdropGlass = "glass"` |
| 绘制分支 | `internal/ui/widget/backdrop.go` | 背景画在一层独立的绝对定位底层上，不透明度只作用于这层，不会连带正文变淡；玻璃模式下整层跳过，并用 `c.Vibrancy()` 判断窗口能否显示材质 |
| 材质切换 | `internal/ui/widget/glass.go` | `SetNativeGlass` / `glassMaterial`；原生模式下 `GlassPane`、`GlassBar`、内容面板用 `glass.Glass{Native: true}` |
| 设置项 | `internal/ui/settingsstate/background.go` | 「Liquid Glass」显示名与模式互转、归一化 |
| 窗口分工 | `internal/ui/shell/background.go`、`settingsviewhost.go` | 主窗口按模式同步材质开关；设置/引导窗口强制着色器玻璃 |

## 6. 注意事项

- 材质开关是**进程级**的（背景是应用级设置）。主窗口每帧构建视图时会按当前背景模式重新设置，设置窗口与引导窗口在构建时显式关掉，因此三个窗口互不串味；新增窗口时同样需要在构建开头显式声明。
- 升级到 mygo v0.8.0 后 `ui.Element` 已是指针改值类型（16 字节句柄）。新增 UI 代码不要再写 `*ui.Element`，判空用 `e.Valid()`。
- 无头测试里动效不会自动推进时间，涉及 `Transition` 展开的用例需要在点击后用 `tt.Advance(...)` 等它落位。
