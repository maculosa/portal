# Portal 自定义打开应用 实现计划

日期：2026-10-12
对应设计：[2026-10-12-portal-open-apps-design.md](../specs/2026-10-12-portal-open-apps-design.md)

## 步骤

1. **core/apps.go（新增）**：`AppKind`、`AppChoice`、候选表（含探测方式与
   argv 构造）、`DetectApps()`（注入 fake look / stat）、`ResolveApp`、
   `AppChooser` 接口、终端/编辑器 argv 纯函数。
2. **core/apps_test.go（新增）**：探测、解析与 argv 表驱动测试。
3. **core/open.go**：`NewOpener(chooser)`；KindTerminal 与 KindEditor 按当前选择执行。
4. **core/remote.go**：`NewSSHTerminal(chooser)`；OpenSSH 按当前终端执行（含 osascript 分支）。
5. **store/model.go**：`Settings.Terminal` 字段；`Editor` 注释更新为应用 ID 语义。
6. **ui/shell/shell.go**：启动时 `DetectApps()` 缓存；`appChooser` 实现并注入
   opener 与 sshTerminal。
7. **ui/shell/serverpage.go**：信息条加终端 Combobox（写 Terminal + toast）。
8. **ui/shell/docpage.go**：工具栏加编辑器 Combobox（写 Editor + toast）。
9. **测试更新**：open_test / remote_test 新签名与 argv 断言；UI 两处选择器测试。
10. **全量验证**：gofmt、vet、全量测试、race、交叉编译、导图抽查（服务器页与文档页
    选择器、概览页按钮不受影响）。

## 决策备忘

- 候选 ID 即落盘值，旧 `Settings.Editor` 的 `code` / `cursor` 与新 ID 一致。
- CLI 优先于 App（无系统授权弹窗）；iterm2 / terminal 的 ssh 用 osascript，
  首次弹「控制终端」授权属预期。
- 选择器就地放置（服务器页信息条、文档页工具栏），不做全局设置页。