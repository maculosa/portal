# Portal 服务器凭据与备注实现计划

依据：[2026-10-09-portal-server-credentials-design.md](../specs/2026-10-09-portal-server-credentials-design.md)（已确认）

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交；手工运行 `go tool mygo dev`
- 沿用既有注入模式：`core` 用接口 + 假实现（测试注入），界面用 `ui.NewTester`、`config` 注入假依赖
- 界面文案、代码注释用中文；`core` 不依赖 `ui`、不依赖 `store`
- 每步完成后 `gofmt -w` 涉及文件；既有测试是安全网，行为不许变
- **测试不碰真实钥匙串**：`core` 用假 `security` 脚本（注入可执行文件路径），界面用假 `SecretStore`

## 步骤 1：core 钥匙串与打开 URL

文件：`core/secret.go`（新建）、`core/secret_darwin.go`（新建）、`core/secret_other.go`（新建）、`core/secret_test.go`（新建）、`core/open.go`、`core/open_test.go`

- `SecretStore` 接口（`Available` / `Set` / `Get` / `Delete`）、`ErrNoSecret`、`NewSecrets()`
- macOS 实现（`//go:build darwin`）：服务名 `portal`、`ref` 作 account
  - `Set`：`security add-generic-password -U -s portal -a <ref> -w <password>`
  - `Get`：`security find-generic-password -s portal -a <ref> -w`，去掉末尾换行；退出码 44 → `ErrNoSecret`
  - `Delete`：`security delete-generic-password -s portal -a <ref>`，退出码 44 → nil（幂等）
  - `bin` 字段可注入，测试用假脚本
- 其他平台（`//go:build !darwin`）：`Available()` 为 false，其余返回 `ErrUnsupported`
- `OpenKind` 增 `KindURL`：`open <url>`（与 `KindFinder` 同为快速返回）
- 测试：假 `security` 脚本断言 argv 与密码透传、`Get` 去尾换行、44 → `ErrNoSecret`、`Delete` 幂等、其他错误向上传递；`KindURL` 的 `open` 参数
- 验证：`go test ./core`；`CGO_ENABLED=0 GOOS=linux/windows go build ./...`

## 步骤 2：store 备注与面板模型

文件：`store/model.go`、`store/store_test.go`

- `Server.Notes string`（omitempty）、`Server.Panels []Panel`（omitempty）
- `Panel{ID, Kind, Label, URL, Account}`、类型常量 `PanelKindBT` / `PanelKind1Panel` / `PanelKindOther`
- 测试：备注与两个面板随文档往返、无面板不写 `panels` 键、空字段 omitempty、`Kind` 原样保存
- 验证：`go test ./store`

## 步骤 3：草稿扩展与保存流程（钥匙串写入与清理）

文件：`ui/shell/secrets.go`（新建）、`ui/shell/serverpage.go`、`ui/shell/shell.go`、`ui/shell/shell_test.go`、`ui/shell/secrets_test.go`（新建）

- `config.secrets` 注入；`newApp` 默认 `core.NewSecrets()`；`testApp` 默认 `fakeSecrets`（内存版：记录调用、可注入错误 / 不可用 / 未找到）
- `secretRef` 助手：`server:<ID>:ssh`、`server:<ID>:panel:<面板ID>`
- 钥匙串操作一律走 `a.asyncRun`（`security` 可能弹授权框，同步调用会卡住主线程）：
  - `saveSecrets(d, writes)`：批量写入；成功的清空对应密码草稿，失败保留草稿并提示「写入钥匙串失败：…」，不阻断其余字段的保存
  - `copySecret(c, ref, what)`：后台读 → 主线程写剪贴板；`ErrNoSecret` → 「钥匙串里没有<what>，先在表单里保存一次」
  - `clearSecret(ref, what)`：删除（幂等）后提示
- `serverDraft` 扩展：`Notes`、`SSHPassword`、`Panels []panelDraft`（`panelDraft{ID, Kind, Label, URL, Account, Password}`，密码只在内存）；`serverDraftFor` 装载面板并把类型代码转成显示名（未知代码回落「其他」）
- `saveServer`：
  - 面板规范化：去空白；URL 非空且无 `://` 前缀则补 `http://`；显示名留空保留空
  - 落盘 `Notes` 与 `Panels`（ID 保持；保存前记下已存面板 ID，草稿里消失的面板在保存后清理其钥匙串项）
  - 密码草稿非空的项（SSH + 各面板）交给 `saveSecrets`
- `removeServer`：删除记录前先收集该服务器 SSH 与全部面板的引用名，删除后异步清理钥匙串（失败只提示）
- 测试（状态层，不经过界面）：保存写入（SSH + 面板）与空密码不写、取消不写、面板增删随保存且被删面板的项被清理、URL 补 scheme、备注落盘、删除服务器清理全部项、`unsupported` 时写入提示、失败时草稿保留
- 验证：`go test ./ui/...`

## 步骤 4：服务器页 UI（密码行、面板卡片、备注）

文件：`ui/shell/serverpage.go`、`ui/shell/serverpage_test.go`

- SSH 密码行：掩码输入（`Password()`）+「复制」「清除」+ 说明文案（密码存 macOS 钥匙串，portal.json 不落盘）
- 面板卡片（可增删）：类型下拉（宝塔 / 1Panel / 其他）+ 显示名 + 地址 + 账号 + 密码行（掩码、复制、清除）+「打开面板」（`core.KindURL`，地址为空时禁用）+「复制账号」（账号为空时禁用）+「删除面板」；卡片下方「＋ 添加面板」
- 备注：Markdown 文本区（随「保存」落盘，不预览）
- 非 macOS 降级：`Available()` 为 false 时密码输入与复制 / 清除禁用，并显示「当前平台不支持系统钥匙串，密码请用系统工具管理」
- 测试：填写后保存 → `fakeSecrets` 收到写入；复制 → 剪贴板与未找到提示；清除 → Delete 调用；打开面板 → `KindURL` 调用；`unsupported` 时控件禁用；面板卡片增删与保存后列表一致
- 验证：`go test ./ui/...`；`go tool mygo dev` 目视

## 步骤 5：收尾

- 错误处理逐条对照设计 §6（写入失败、未找到、幂等清除、空密码、补 scheme、空地址、删除清理、降级、打开失败）
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 提交并请用户按设计 §8 验收（真机验证 `security` 读写与不弹授权框的体验）

## 风险与回退

- 步骤 3 的钥匙串写入依赖 `asyncRun`：生产是后台执行、测试同步执行；若某步出现"界面已保存但钥匙串没写"的错觉，先查 `asyncRun` 的 apply 是否被跳过（`win == nil` 的测试路径）
- 密码经 argv 传给 `security`（设计已确认接受）；若真机表现与预期不符（如每次读取都弹框），先停在这一步，改动只影响 `core/secret_darwin.go`
- 面板类型下拉与草稿之间是「显示名 ↔ 代码」的映射，未知代码回落「其他」；真机看到类型被改写时按此检查
- 本机没有可注入的假脚本时（步骤 1 测试）用 `t.TempDir()` 写脚本，不依赖 `/usr/bin/security` 之外的东西；真机验收才碰真实钥匙串