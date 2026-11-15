# 账号链接与服务器面板的应用内打开与可选自动填充

- 日期：2026-11-15
- 状态：已实施
- 关联需求：账号管理中打开链接、服务器管理中打开面板，都支持应用内窗口显示网页；登录页可选自动填充账号密码。
- 已确认决策：采用方案 A（每个链接 / 面板一个独立应用内网页窗口）；自动填充默认关闭。

## 1. 目标

1. 账号管理的「打开域名」与服务器管理的「打开面板」默认在 Portal 自己的网页窗口里打开；可在设置里切回系统浏览器。
2. 用户显式开启「自动填充」后，账号详情的每条凭据、服务器面板的每张卡片可「打开并登录」：在应用内窗口打开目标地址，并填入账号与密码。
3. 自动填充只填不提交，且页面域名必须与目标地址域名一致；任何异常都回退为只打开页面。

## 2. 非目标

- 不实现真正的「标签页」容器（mygo 原生 UI 无法嵌入 WebView），每个链接是独立窗口。
- 不处理跨域 iframe 里的登录框（浏览器安全限制，无法注入）。
- 不自动点击「登录」、不提交表单、不保存网页回传的新密码。
- 不改动服务器模块、部署、备份格式版本。

## 3. 数据结构与默认值

文件：`internal/domain/model.go`，`Settings` 追加：

```go
// LinksInBrowser 为真时「打开域名」交给系统默认浏览器；
// 默认（字段缺失）为在 Portal 的应用内网页窗口打开。
LinksInBrowser bool `json:"linksInBrowser,omitempty"`
// AutoFillPassword 为真时账号详情里的「登录」按钮会填入账号与密码。
// 默认关闭；只填不提交，且要求页面域名与账号域名一致。
AutoFillPassword bool `json:"autoFillPassword,omitempty"`
```

兼容性：
- 旧 `portal.json` 缺字段 → 应用内打开、自动填充关闭。
- 备份 v1–v4 的 `document` 直接反序列化为 `domain.Document`，缺字段按零值处理；不提升 `domain.Version`，不改 `BackupVersion`。
- 导出格式（服务器 / 账号 / 历史）不含 Settings，不受影响。

文件：`internal/storage/store.go`，在 `SetTaskNotify` 附近追加：

```go
func (s *Store) SetLinksInBrowser(on bool)
func (s *Store) SetAutoFillPassword(on bool)
```

## 4. 设置页

涉及文件：
- `internal/ui/pages/settings/types.go`：`Status` 增加 `LinksInBrowser bool`、`AutoFillPassword bool`。
- `internal/ui/pages/settings/host.go`：`Host` 增加 `SettingsSetLinksInBrowser(on bool)`、`SettingsSetAutoFillPassword(on bool)`。
- `internal/ui/pages/settings/sections.go`：在「个人偏好」增加小节「打开链接」。
- `internal/ui/pages/settings/fields.go`：新增 `linkSettingBody(c, h, st)`，两个复选框：
  - 「在应用内打开链接」：默认勾选（`inApp := !st.LinksInBrowser`），改动调用 `SettingsSetLinksInBrowser(!inApp)`。
  - 「允许「打开并登录」自动填充账号密码」：默认不勾选，改动调用 `SettingsSetAutoFillPassword(on)`。
- `internal/ui/shell/settingsviewhost.go`：填充 Status 两个字段，实现两个 Host 方法。
- `internal/ui/shell/settingsfields.go`：新增 `setLinksInBrowser`、`setAutoFillPassword`，写 store、`persist()`、`notifySettingsSuccess`。

文案要求：
- 应用内打开提示：应用内网页由系统 WebView 渲染；Windows 需要 WebView2 运行时（Windows 10/11 通常已自带）。
- 自动填充提示：只对凭据行与面板卡片的「登录」生效；只填账号与密码，不点击登录、不提交；页面域名与目标域名不一致时不填充；默认关闭。

## 5. 应用内网页窗口（账号 / 面板共用）

新增文件：`internal/ui/shell/webview.go`，提供通用窗口管理与填充逻辑；业务侧只传复用键、标题与网址。

`App` 增加字段（`internal/ui/shell/shell.go`）：

```go
webviews map[string]*webWindow // 复用键 → 应用内网页窗口
```

```go
type webWindow struct {
    win  *mygo.Window
}

type webFill struct {
    username string // 登录账号，可空
    password string // 钥匙串读出的密码
    host     string // 目标 URL 的 host（小写、不含端口），用于域名校验
    done     bool   // 只在主线程读写；防止同一窗口重复注入
}
```

复用键：账号为 `account:<账号ID>`；面板为 `panel:<服务器ID>:<面板ID>`。

函数：

- `func (a *App) OpenAccountURL(id string)`：实现 `accountstate.Host`。
  - 账号不存在或 URL 为空 → 直接返回。
  - `Settings().LinksInBrowser` 为真 → 沿用 `a.openIn(dock.KindURL, normalizeAddr(acc.URL))`。
  - 否则 → `a.openAccountWindow(acc, nil)`。
- `func (a *App) openAccountWindow(acc domain.Account, fill *accountFill)`：
  - 已有同账号窗口且未销毁 → `Show()` + `Focus()`；若带 fill，调用 `a.startFill(win, fill)` 立即填充。
  - 否则 `a.postMain(...)` 创建窗口（不在渲染回调里创建原生窗口）。
- `func (a *App) newAccountWindow(acc domain.Account, fill *accountFill) *mygo.Window`：
  - `mygo.NewWindow(mygo.WindowOptions{Title: acc.Name, URL: normalizeAddr(acc.URL), Width: 1100, Height: 780, MinWidth: 520, MinHeight: 420})`。
  - `OnClosed` 时从 `a.webviews` 删除该账号的映射（只在该映射仍指向本窗口时删）。
  - 记录到 `a.webviews[acc.ID]`。
  - 若带 fill，注册 `win.Page().OnDOMReady(func(){ a.startFill(win, fill) })`。
- `func (a *App) startFill(win *mygo.Window, fill *accountFill)`：
  - 主线程检查 `fill.done`，置为 true 后 `go a.fillPage(win, fill)`，避免阻塞 DOMReady 回调。
- `func (a *App) fillPage(win *mygo.Window, fill *accountFill)`：
  - 取 `win.Page().URL()`，用 `sameWebHost(pageURL, fill.host)` 校验；不一致用 `notifyWarn` 提示「页面域名与账号域名不一致，已跳过自动填充」并返回。
  - `win.Page().Eval(accountFillScript(fill.username, fill.password))`；结果 `{ok:true}` → `notifySuccess("已填入账号与密码，请确认后手动登录")`；`{ok:false}` → `notifyWarn("页面里没有找到可填写的登录输入框")`；错误 → `notifyWarn("自动填充失败，请手动输入")`。
  - 提示通过 `a.postMain` 回到主线程。
- 纯函数（便于单测）：
  - `func webHost(raw string) (string, bool)`：补 `https://` 后解析，仅接受 http/https，返回小写 hostname；端口忽略。
  - `func sameWebHost(pageURL, targetHost string) bool`。
  - `func accountFillScript(username, password string) string`：生成注入脚本。

注入脚本要求：
1. 用 `json.Marshal` 生成字符串字面量，避免引号 / 换行注入。
2. 通过 `Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set` 写入，再派发 `input` 与 `change` 事件，兼容 React / Vue 受控组件。
3. 密码框选择器：`input[type="password"], input[autocomplete="current-password"]`。
4. 账号框选择器：`input[autocomplete="username"], input[type="email"], input[name*="user" i], input[name*="account" i], input[type="text"], input:not([type])`。
5. 最多轮询约 5 秒（20 次 × 250ms），找到任一输入框即填写并返回 `{ok:true}`。
6. 不调用 `submit()`、不点击按钮。

## 6. 账号模块接入

文件：`internal/ui/accountstate/controller.go`
- `Host` 接口把 `OpenURL(raw string)` 替换为 `OpenAccountURL(id string)`。
- `Controller.OpenURL(id)` 改为调用 `c.host.OpenAccountURL(id)`；账号不存在或 URL 为空时仍直接返回。

文件：`internal/ui/shell/acchost.go`
- 删除 / 替换 `OpenURL(raw string)`；实现 `OpenAccountURL(id string)`（逻辑见第 5 节）。

文件：`internal/ui/pages/accounts/page.go`
- `Host` 增加 `AutoFillAllowed() bool`、`OpenAccountLogin(accountID, credentialID string)`。
- 「打开域名」按钮文案改为中性的「打开账号对应的域名」。

文件：`internal/ui/pages/accounts/detail.go`
- `credentialsBlock` 每行在「复制密码」后增加「登录」按钮（仅 `h.AutoFillAllowed()` 为真时显示）：
  - `Icon: externalIcon`，`Text: "登录"`，`Label: "打开并登录 " + name`。
  - `Meaning: "在应用内打开域名，并填入这条凭据的账号与密码（不自动提交）"`。
  - 点击调用 `h.OpenAccountLogin(acc.ID, cred.ID)`。

文件：`internal/ui/shell/accountviewhost.go`
- 实现 `AutoFillAllowed()` 返回 `a.store.Settings().AutoFillPassword`。
- 实现 `OpenAccountLogin(accountID, credentialID string)`：
  1. 账号不存在、URL 为空 → `notifyError`。
  2. 找到凭据；账号与密码都为空 → `notifyError("这条凭据没有可填的内容")`。
  3. `a.withUnlocked(vaultOriginMain, "打开并登录", func(){ ... })`。
  4. 解锁后 `asyncRun` 读 `a.secrets.Get(cred.SecretRefName())`：
     - 读取失败（含 `ErrNoSecret`）→ 提示原因 + 「将只打开页面」，仍调用 `openAccountWindow(acc, nil)`。
     - 成功 → `openAccountWindow(acc, &webFill{username: cred.Account, password: password, host: host})`。
  5. 密码只存在内存与注入脚本里，不写日志、不落盘。

文件：服务器模块
- `internal/ui/pages/servers/page.go`：`Host` 增加 `AutoFillAllowed()`、`OpenPanel(serverID, panelID, title, url)`、`OpenPanelLogin(serverID, panelID, title, url, account)`；移除只走浏览器的 `OpenURL`。
- `internal/ui/pages/servers/panels.go`：
  - 「打开面板」调用 `OpenPanel`，由宿主按设置分流浏览器 / 应用内窗口。
  - 自动填充开启且面板有地址、并有账号或密码时，动作行出现「登录」；点击调用 `OpenPanelLogin`。
  - 新建服务器（`ForID` 为 `"new"`）不查钥匙串，只填账号。
- `internal/ui/shell/serversviewhost.go`：
  - `OpenPanel` 校验 http/https 后按设置打开；应用内窗口复用键为 `panel:<服务器ID>:<面板ID>`。
  - `OpenPanelLogin` 解锁后读 `domain.PanelSecretRef(serverID, panelID)`，成功则填账号与密码；失败回退为只填账号或只打开。

## 7. 安全与行为约束

- 自动填充必须同时满足：设置开启 + 用户点击「登录」+ 页面 host 与目标 host 完全一致（小写、忽略端口）。
- 只填不提交；即使页面已有内容也覆盖为所选凭据的值。
- 自动填充关闭时，UI 不显示「登录」按钮，不存在隐式填充路径。
- 「打开域名」是否走应用内窗口只由「在应用内打开链接」决定；「登录」始终使用应用内窗口（否则无法填充）。
- 跨域 iframe 不处理；同域 SPA 延迟渲染由脚本轮询兜底。

## 8. 验证

1. `gofmt -l` 检查改动文件无输出。
2. `go build ./...`
3. `go vet ./...`
4. `go test ./...`
5. Windows 交叉编译：`GOOS=windows GOARCH=amd64 go build ./...`
6. 手工验证：
   - 设置页默认「在应用内打开链接」勾选、「自动填充」未勾选。
   - 关闭应用内打开后，「打开域名」与「打开面板」都交给系统浏览器。
   - 开启应用内打开后，同一账号 / 同一面板重复点击复用同一窗口；不同账号 / 面板各自一个窗口；关闭窗口后再点可重新创建。
   - 开启自动填充后，凭据行与面板卡片出现「登录」；点击后页面 host 一致时填入账号与密码且不提交；host 不一致或找不到输入框时给出提示且不崩溃。
   - 删除账号后再次打开不残留已销毁窗口。

## 9. 风险与回退

- 升级后默认从系统浏览器改为应用内窗口，属于需求默认值；用户可在设置里一键切回。
- `Page().Eval` 会把含密码的脚本交给目标页执行；这是自动填充的固有行为，仅在用户显式开启并点击时发生。
- Windows 缺少 WebView2 时网页窗口无法渲染；在设置文案与手工验证中提示，不在代码里做额外依赖。
- 回退方式：关闭「在应用内打开链接」即恢复原行为；关闭「自动填充」即隐藏登录按钮。
