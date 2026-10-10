# Portal 项目「账号」页签 实现计划

依据：[2026-10-10-portal-project-accounts-design.md](../specs/2026-10-10-portal-project-accounts-design.md)

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交（中文信息）；每步完成后 `gofmt -w` 涉及文件
- 只动 `store`（加字段）与 `ui/shell`（新页面 + 少量复用改造）；`core` 不变
- 界面与注释用中文；命名与可用性规则沿用任务页 / 服务器页既有做法

## 步骤 1：store 模型与测试

文件：`store/model.go`、`store/store.go`、`store/store_test.go`

- `model.go`：新增 `Account` 结构体（ID / Name / URL / Account / ServerID / Dir，注释齐全）；
  `Project` 增 `Accounts []Account`（`json:"accounts,omitempty"`）；`Settings` 增 `AccountPaneWidth`
- `store.go`：`SetAccountPaneWidth(width float32)`（与其余四个宽度 setter 并列）
- 测试：
  - `TestProjectAccountsRoundTrip`：写入两个账号（含 ServerID / Dir），Save → Load 后逐字段相等
  - `TestAccountOmitEmpty`：只填 ID / Name 的账号落盘后不含 url / account / serverId / dir 键
  - `TestAccountPaneWidthSetting`：设置后 Save → Load 仍在（对照 `TestRemotePaneWidthSetting`）
- 验证：`go test ./store`

## 步骤 2：界面骨架（列表 + 详情 + 表单 + 页签）

文件：`ui/shell/shell.go`、`ui/shell/pages.go`、`ui/shell/accountpage.go`（新建）、`ui/shell/accountpage_test.go`（新建）

- `shell.go`：`tabNames` / `tabLabels` 末尾追加 `accounts` / `账号`；`App` 增 `accountStates map[string]*accountState`、
  `accountPaneW`；`newApp` 里 `accountPaneW: accountPaneWidth(s)`、初始化 map；`Flush` 里 `a.store.SetAccountPaneWidth(a.accountPaneW)`
- `accountpage.go`：
  - `accountState` + `accountStateOf` + `accountDraft` + `defaultAccountPaneWidth = 240` + `accountPaneWidth(s)`
  - `accountPage`：`ui.Split`（列表 / 详情），首次进入自动选中第一个账号
  - 列表：`ui.List` 行 = 服务名 + 域名（空时灰字「未填域名」）；`[＋ 新建账号]`；空态提示
  - 详情态：定义式清单（域名 / 登录账号 / 服务器 / 子目录 / 密码说明）+ 动作行（本步先接「编辑」，其余动作步骤 3 接）
  - 编辑态：标题 + `ui.Form`（服务名 / 域名 / 登录账号 / 子目录；密码与服务器行步骤 3 接）+ `[保存] [删除] [取消]`
  - `beginCreateAccount` / `beginEditAccount` / `cancelAccountEdit` / `saveAccount` / `deleteAccount`（本步先不清理钥匙串）
- `pages.go`：`projectPage` 增 `case tabNames[5]: a.accountPage(c, p)`
- 测试：页签进入（`tt.Click("账号")` → 路由 `/p/{id}/accounts`）、空态、新建保存落盘与选中、服务名为空被拒、
  编辑已有账号、取消丢弃、删除账号
- 验证：`go test ./ui/shell`

## 步骤 3：密码与动作（钥匙串、复制、打开域名）

文件：`ui/shell/secrets.go`、`ui/shell/serverpage.go`、`ui/shell/accountpage.go`、`ui/shell/accountpage_test.go`

- `secrets.go`：抽出 `writeSecrets(writes []secretWrite, okMsg string)`（现 `saveSecrets` 调它，行为不变）；
  新增 `accountSecretRef(projectID, accountID)` 与 `accountSecretWhat(name)`
- `serverpage.go`：`normalizePanelURL` 更名 `normalizeAddr`（两处面板调用跟随；行为不变）
- `accountpage.go`：
  - 编辑态接密码行：`passwordRow` 复用（新建中禁用复制 / 清除）；保存后写入钥匙串（失败保留可读提示）
  - 编辑态接服务器下拉：`ui.Select`（「不指定」+ 本项目已引用服务器）；无引用时提示 + `[去「服务器」页签]`；
    草稿指向已移除服务器时小字提示
  - 详情态动作：`[打开域名]`（空禁用，`openIn(core.KindURL, normalizeAddr(...))`）、`[复制账号]`（空禁用，写剪贴板）、
    `[复制密码]`（钥匙串不可用禁用，`copySecret`）
  - 删除账号：同时 `deleteSecrets([]string{accountSecretRef(...)})`
- 测试：保存后 `fakeSecrets.sets` 含引用；复制密码进剪贴板 / 钥匙串没有时可读提示；删除后 `fakeSecrets.deletes` 含引用；
  打开域名走 `fakeOpener`（无协议补 `http://`；空域名禁用）；复制账号（空账号禁用）；
  服务器下拉来源与 ServerID 落盘、无引用时的提示与跳转；子目录落盘与详情展示
- 验证：`go test ./ui/shell`

## 步骤 4：收尾

- 新增 `store` 用例跑齐；检查既有测试是否受影响（页签数量变化：`tabNames` 相关断言）
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- `go tool mygo dev` 截图自检，提交并请用户按设计 §9 目视验收

## 风险与回退

- 服务器下拉按显示名映射回 ServerID：同名服务器取先出现的匹配；若后续出现重名歧义问题，
  选项改为「名称 · IP」拼接（只在 `accountServerOptions` 一处调整）
- 页签下标新增项放末尾，`docTabIndex` 等既有常量不动，避免路由与测试连锁改动
- 密码写入钥匙串失败时账号字段已保存：不回滚，只给可读提示（与服务器密码同一语义）