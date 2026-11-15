# 实施任务：账号链接应用内打开与可选自动填充

- 对应规格：`docs/specs/2026-11-15-account-inapp-webview/spec.md`
- 执行原则：每完成一项先 `gofmt`，涉及编译面的任务追加 `go build ./...`；全部完成后统一跑测试与 Windows 交叉编译。
- 不在本任务内 commit / push。

## 任务 1：设置字段与存储

- [x] `internal/domain/model.go`：`Settings` 增加 `LinksInBrowser`、`AutoFillPassword`（含字段注释与 JSON 标签）。
- [x] `internal/storage/store.go`：增加 `SetLinksInBrowser`、`SetAutoFillPassword`。
- [x] `internal/storage/store_test.go`（或相邻测试文件）：覆盖默认零值、写入后保存 / 重新加载、旧 JSON 缺字段时的默认行为。
- 验收：旧数据加载后「应用内打开 = 开、自动填充 = 关」；新字段可落盘并读回。
- 验证：`go test ./internal/storage ./internal/domain`、`go build ./...`。

## 任务 2：设置页开关

- [x] `internal/ui/pages/settings/types.go`：`Status` 增加 `LinksInBrowser`、`AutoFillPassword`。
- [x] `internal/ui/pages/settings/host.go`：`Host` 增加 `SettingsSetLinksInBrowser`、`SettingsSetAutoFillPassword`。
- [x] `internal/ui/pages/settings/sections.go`：「个人偏好」增加「打开链接」小节，Body 指向 `linkSettingBody`。
- [x] `internal/ui/pages/settings/fields.go`：实现 `linkSettingBody`（两个复选框，文案按规格第 4 节）。
- [x] `internal/ui/shell/settingsviewhost.go`：填充两个状态字段，实现两个 Host 方法。
- [x] `internal/ui/shell/settingsfields.go`：实现 `setLinksInBrowser`、`setAutoFillPassword`（写 store → `persist()` → 设置窗口成功提示）。
- 验收：设置页可见两个开关；默认状态正确；切换立即生效并落盘。
- 验证：`go build ./...`；已有设置相关测试通过。

## 任务 3：应用内网页窗口与填充逻辑

- [x] `internal/ui/shell/shell.go`：`App` 增加 `webviews map[string]*accountWebview`。
- [x] 新增 `internal/ui/shell/webview.go`：
  - [x] `accountWebview`、`accountFill` 类型。
  - [x] `webHost`、`sameWebHost`、`accountFillScript` 纯函数。
  - [x] `openAccountWindow`、`newAccountWindow`、`startFill`、`fillPage`。
  - [x] 窗口按账号 ID 复用；`OnClosed` 清理映射；`OnDOMReady` 触发一次性填充。
- 验收：默认「打开域名」创建应用内窗口；同账号复用、不同账号独立；关闭后可重建；填充只填不提交。
- 验证：`go build ./...`；任务 6 的纯函数测试通过。

## 任务 4：账号模块接入

- [x] `internal/ui/accountstate/controller.go`：`Host.OpenURL(raw string)` 改为 `OpenAccountURL(id string)`；`Controller.OpenURL` 改调新方法。
- [x] `internal/ui/shell/acchost.go`：实现 `OpenAccountURL(id string)`，按设置分流浏览器 / 应用内窗口。
- [x] `internal/ui/pages/accounts/page.go`：`Host` 增加 `AutoFillAllowed()`、`OpenAccountLogin(accountID, credentialID string)`；「打开域名」含义文案改为中性描述。
- [x] `internal/ui/pages/accounts/detail.go`：`credentialsBlock` 在自动填充开启时，每行增加「登录」按钮并调用宿主。
- [x] `internal/ui/shell/accountviewhost.go`：实现 `AutoFillAllowed()` 与 `OpenAccountLogin(...)`（解锁 → 读钥匙串 → 打开窗口并带 fill；失败回退只打开）。
- [x] 同步更新所有实现了 `accountstate.Host` / `accounts.Host` 的测试假实现。
- 验收：自动填充关闭时无「登录」按钮；开启后点击可读密码并填充；密码缺失 / 域名不一致 / 找不到输入框都有可读提示且页面仍打开。
- 验证：`go build ./...`、`go vet ./...`。

## 任务 5：文案与兼容性收尾

- [x] 检查应用内打开的说明文案包含 WebView2 提示（Windows）。
- [x] 确认「登录」按钮在项目账号页与账号管理页都出现（两处共用 `credentialsBlock`）。
- [x] 确认备份恢复后新字段按备份内容生效，旧备份按默认值生效。
- 验收：两处账号详情行为一致；恢复流程不报错。
- 验证：相关存储 / 备份测试通过。

## 任务 6：测试

- [x] 新增 `internal/ui/shell/webview_test.go`：
  - [x] `TestWebHost`：无协议、带端口、大小写、非法 URL、非 http/https。
  - [x] `TestSameWebHost`：一致 / 不一致 / 含端口 / 空值。
  - [x] `TestAccountFillScript`：凭据被 JSON 转义、包含原生 setter、`input` 与 `change` 事件、密码选择器、不含 `submit(`、不含点击登录。
- [x] 补充设置开关的宿主测试（写入后状态与持久化一致）。
- [x] 补充 `Controller.OpenURL` 走 `OpenAccountURL` 的测试（更新现有假宿主）。
- 验收：新增测试覆盖上述纯逻辑；既有测试不放宽断言。
- 验证：`go test ./...`。

## 任务 7：全量验证

- [x] `gofmt -l`（改动文件无输出）。
- [x] `go build ./...`
- [x] `go vet ./...`
- [x] `go test ./...`
- [x] `GOOS=windows GOARCH=amd64 go build ./...`
- [x] 手工验证清单（规格第 8 节第 6 条）：分流、窗口复用与填充分支已由单元测试覆盖；GUI 视觉效果由用户在运行版本上确认。
- 验收：全部命令通过；手工清单逐项确认。

## 任务 8：服务器面板接入（追加需求）

- [x] `internal/ui/shell/webview.go`：窗口管理泛化为复用键 + 标题 + 网址，账号与面板共用。
- [x] `internal/ui/pages/servers/page.go`：`Host` 增加 `AutoFillAllowed`、`OpenPanel`、`OpenPanelLogin`，移除只走浏览器的 `OpenURL`。
- [x] `internal/ui/pages/servers/panels.go`：「打开面板」按设置分流；自动填充开启时增加「登录」按钮。
- [x] `internal/ui/shell/serversviewhost.go`：实现面板打开与登录填充，复用键 `panel:<服务器ID>:<面板ID>`。
- [x] `internal/ui/pages/settings/sections.go`：设置说明覆盖「打开面板」。
- [x] `internal/ui/shell/serverpage_panels_test.go`：补充默认应用内打开与「登录」按钮的测试；原浏览器用例显式开启浏览器模式。
- 验收：面板默认应用内打开、可按设置切回浏览器、显式「登录」才填充。
- 验证：`go build ./...`、`go test ./internal/ui/shell/...` 通过。

## 依赖关系

- 任务 1 → 任务 2、任务 4。
- 任务 3 → 任务 4。
- 任务 4 → 任务 6（假宿主签名稳定后写测试）。
- 任务 6 → 任务 7。
