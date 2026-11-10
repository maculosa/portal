# Portal 项目账号（多凭据与快捷键）实现计划

依据：[2026-10-10-portal-account-credentials-shortcuts-design.md](../specs/2026-10-10-portal-account-credentials-shortcuts-design.md)

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交（中文信息）；每步完成后 `gofmt -w` 涉及文件
- 密码继续只存内存草稿、随「保存」写入钥匙串；`core` 不变（快捷键用 `ui.Context.Shortcut`，无需 core 支持）
- 界面与注释用中文；沿用「列表 + 详情 + 草稿表单」与 `passwordRow`、`copySecret`、`deleteSecrets` 等既有件

## 步骤 1：store 多凭据与迁移

文件：`store/model.go`、`store/store.go`、`store/store_test.go`

- `model.go`：新增 `Credential`（ID / Account）；`Account` 增 `Credentials []Credential`，
  旧的 `Account.Account` 保留为「只为读旧文件」的字段并在注释里写明
- `store.go`：`applyDefaults` 里逐项目调用 `migrateAccountCredentials`：旧字段非空且无凭据时生成
  一条凭据（ID 沿用账号 ID）并清空旧字段
- 测试：
  - `TestAccountCredentialsRoundTrip`：两条凭据（一条空账号）存取往返
  - `TestAccountLegacyAccountMigrates`：写入旧结构 JSON（含 `"account": "admin"`）→ Load 后
    得到一条凭据（ID = 账号 ID、账号 = admin）且旧字段为空；Save 后文件里不再有账号级 `"account":` 键
  - 更新既有 `TestProjectAccountsRoundTrip`（原断言 `first.Account`）为 `Credentials`
- 验证：`go test ./store`

## 步骤 2：UI 数据层改为多凭据

文件：`ui/shell/accountpage.go`、`ui/shell/secrets.go`、`ui/shell/accountpage_test.go`

- `secrets.go`：`accountSecretRef` 更名 `credentialSecretRef`（引用名格式不变；
  注释说明首条迁移凭据沿用账号 ID 导致旧密码继续可用）；`accountSecretWhat` 改为
  `accountCredentialWhat(serviceName, accountName string, index int)`（`「前台」admin 的密码` /
  登录账号为空时 `「前台」第 2 个账号的密码`），另加 `accountCredentialName`（`admin` / `第 N 个账号`）
- `accountpage.go`：
  - `accountDraft` 的 `Account string` 换成 `Credentials []credentialDraft`；
    `credentialDraft{ID, Account, Password}`
  - `beginCreateAccount` 预置一行凭据；`beginEditAccount` 复制已存凭据（密码空）
  - `saveAccount`：整理凭据（丢弃账号与密码都为空的行）、写回 `Accounts`、
    逐条把非空密码写入钥匙串（`clear` 为 nil，草稿已随保存丢弃）、
    计算已存数据里消失的凭据 ID 并用 `deleteSecrets` 清理
  - `deleteAccount` 改为清理该账号所有凭据的钥匙串项
- 测试：改既有用例的字段名（`edit.Account` → `edit.Credentials[0].Account`）；新增
  - 逐条密码写入钥匙串（两条凭据 → 两个引用）
  - 移除凭据保存后清理钥匙串（`secrets.deletes` 含被移除凭据的引用）
  - 空白行保存时被丢弃
- 验证：`go test ./ui/shell`

## 步骤 3：详情与编辑态渲染

文件：`ui/shell/accountpage.go`、`ui/shell/accountpage_test.go`

- 详情：清单下加「凭据」块——每行账号（空账号灰字「未填账号」）+ `复制账号 <名字>` +
  `复制密码 <名字>`；动作行只留「打开域名」「编辑」
- 编辑：`ui.Field(c, "凭据", …)` 内是若干行（账号输入 `凭据账号 N` + `passwordRow` +「移除」），
  行用凭据 ID 作 `Key`；标题行放「＋ 添加凭据」
- 测试：多凭据渲染、逐行复制账号 / 复制密码（含钥匙串没有时的提示）、空账号占位与禁用、
  添加 / 移除凭据、移除后其余行仍可点击、没有凭据时的占位
- 验证：`go test ./ui/shell`

## 步骤 4：快捷键与提示

文件：`ui/shell/accountpage.go`、`ui/shell/accountpage_test.go`

- `accountPage` 顶部调 `accountShortcuts`：⌘N 新建（编辑态忽略）、⌘E 编辑选中（仅详情态）、
  ⌘S 保存（编辑态）、Esc 取消（编辑态）；只在账号页签注册
- 左列底部两行灰色提示：`⌘N 新建 · ⌘E 编辑` / `⌘S 保存 · Esc 取消`
- 测试：四个快捷键各一条（`tt.Key(ui.Cmd, ui.KeyN)` / `tt.Key(0, ui.KeyEscape)`）、
  编辑态 ⌘N 被忽略、提示文案渲染
- 验证：`go test ./ui/shell`

## 步骤 5：收尾

- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 渲染截图自检（详情两凭据 + 编辑态凭据区），提交并请用户按设计 §6 目视验收

## 风险与回退

- 迁移只发生在 `Load`：若旧文件被同名新结构覆盖则不再迁移（不可能同时出现两种形态）
- 快捷键与框架既有按键（Esc 关下拉、Enter 按按钮）冲突时以框架顺序为准：
  Esc 先关浮层、再取消编辑；若测试发现输入框吞掉了 Esc，则把 Esc 限定为「焦点不在输入框」并记录到设计文档
- 凭据行的 `Key` 是点击身份稳定的关键；若移除后点击错位，先确认 Key 是否加在行容器上