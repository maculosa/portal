# Portal 本地加密密码库 —— 实现计划

- 日期：2026-10-31
- 设计：[2026-10-31-portal-vault-design.md](../specs/2026-10-31-portal-vault-design.md)
- 状态：已实现（2026-10-31；步骤 1–7 完成，待发版与真机手工冒烟）
- 实现记录：见设计文档 §12（含与设计的偏离与验证结果）
- 约定：每步 `gofmt -w` + `go build ./... && go test ./...` 通过后小步提交（中文提交信息）；
  未创建密码库的旧用户行为必须保持不变；界面与注释用中文。
- 范围：只加密密码条目；`portal.json` 元数据保持明文；WebDAV 备份 = 元数据 JSON + 加密库文件。

## 步骤 1：依赖与加密核心（`core/vault.go`）

文件：`go.mod`、`go.sum`、`core/vault.go`、`core/vault_test.go`

- 引入 `golang.org/x/crypto/argon2`（纯 Go；不引入 cgo）。
- 常量：magic、文件版本、KDF id、默认参数、参数上下限、密文上限、`DefaultKDFParams`。
- 文件格式：8 字节 magic + 1 字节版本 + 1 字节 KDF id + 4 字节 time +
  4 字节 memory + 1 字节 threads + 1 字节保留 + 16 字节 salt + 12 字节 nonce +
  AES-256-GCM 密文；AAD = 前 48 字节头部。
- 错误：`ErrVaultNotExist` / `ErrVaultFormat` / `ErrVaultAuth` / `ErrVaultLocked` /
  `ErrVaultNotConfigured`。
- API：`OpenVault`（只读头）、`CreateVault(path, master, entries, params)`、
  `Unlock` / `Lock` / `Locked` / `LastUse` / `Get` / `Set` / `Delete` / `Has` / `Rekey`、
  `VerifyVault(data, master)`。
- 原子写入：同目录临时文件、`0600`、`Sync`、`Rename`；失败清理临时文件。
- 内存：派生密钥、解密缓冲区、明文 JSON 缓冲区在锁定 / 保存后清零；
  条目在锁定时丢弃；错误不拼接任何密码内容。
- 测试使用低成本参数（time=1、memory=8 MiB、threads=1），覆盖：
  往返、错误主密码、头部 / 密文篡改、参数越界、权限、`Set` / `Delete` 持久化、
  `Lock` 行为、`Rekey`、并发与 `-race`。
- 验收：`go test ./core -run 'Vault'`；密码库文件里不出现明文密码（可用 `strings` 辅助断言）。

## 步骤 2：路由、引用枚举与设置字段

文件：`core/secret_router.go`、`core/secret_router_test.go`、`store/secretref.go`、
`store/model.go`、`store/store.go`、`store/*_test.go`

- `core.SecretRouter`：实现既有 `core.SecretStore`；持有 keychain、`*Vault`、broken 错误。
  - 未创建密码库时完全代理钥匙串（旧行为）。
  - 已创建后所有读写走密码库；锁定 / 损坏时返回对应错误，不回退钥匙串。
  - `Available()`：有库时为 true（即使锁定）；否则看钥匙串。
  - `Configured()` / `Vault()` / `UseVault()` / `Broken()`。
  - 内部互斥，允许后台协程调用；路由对象在 App 生命周期内不替换。
- `core.VaultMasterRef = "vault:master"`（托管主密码的钥匙串引用名）。
- `store.SecretRefs()`：返回服务器 SSH、各面板、各账号凭据、坚果云应用密码的引用名
  （排序后返回），供创建 / 迁移 / 清理枚举。
- `Settings` 新增：
  - `VaultAutoLockMinutes int` (`vaultAutoLockMinutes,omitempty`；0 表示默认 5)
  - `VaultKeychainCustody bool` (`vaultKeychainCustody,omitempty`)
  - `Store` 提供 `SetVaultAutoLockMinutes` / `SetVaultKeychainCustody`。
- `Store.Dir()`：返回数据目录（打开密码库文件用）。
- 测试：路由三种模式、锁定错误、损坏错误、`SecretRefs` 覆盖与顺序、
  设置字段落盘 / 重载。
- 验收：既有 `core` / `store` 测试全部通过；未创建库的行为没有变化。

## 步骤 3：Shell 接线、剪贴板守卫与闲置锁定基础设施

文件：`ui/shell/shell.go`、`ui/shell/clipboard.go`（新）、`ui/shell/vault.go`（新）、
`ui/shell/secrets.go`、`ui/shell/shell_test.go`、`main.go`

- `App` 新增字段：
  - `vault *core.Vault`（未创建为 nil）
  - `vaultBroken error`
  - `vaultUI vaultUIState`（解锁弹层、草稿、错误、待执行动作等）
  - `clipboard clipboardAPI` + `clip guard`（守卫）
  - `vaultStop chan struct{}`（闲置检查循环）
- `config` 新增 `clipboard clipboardAPI`；缺省用 `mygo.Clipboard` 适配器；
  `testApp` 缺省注入 fake，测试不依赖原生剪贴板。
- `newApp`：
  1. `core.OpenVault(s.Dir()/vault.portalvault)`。
  2. 文件不存在 → 钥匙串模式；格式错误 → broken 路由；存在 → 使用密码库。
  3. 若 `VaultKeychainCustody` 且钥匙串有 `vault:master`，后台异步解锁
     （失败提示手动解锁）。
- `clipboard.go`：
  - `clipboardAPI`：`ReadText` / `WriteText` / `Clear`。
  - `clipboardGuard`：记录文本、递增序号、30 秒定时器；到期仅在内容仍等于记录时清除；
    新复制重置；锁定 / 关主窗口 / 退出立即清除。
  - `clipboardClearAfter = 30 * time.Second`；测试用 fake + 内部到期方法，不真等 30 秒。
- `vault.go`：
  - `StartVaultAutoLock()` / `stopVaultAutoLock()`（每 15 秒检查一次，
    闲置超过设置分钟数则锁定、清剪贴板、提示、重绘）。
  - `checkVaultIdle(now)` 纯逻辑，便于测试。
  - `lockVault(reason)`：锁定、清剪贴板、关解锁弹层、清草稿。
- `Flush`：停止闲置检查循环、锁定密码库、清剪贴板（仍是本次复制的内容时）。
- `MainWindowClosed`：锁定密码库并清剪贴板。
- `main.go`：启动时调用 `app.StartVaultAutoLock()`。
- `secrets.go`：密码复制改用 `a.clipboard` + 守卫（不再依赖 `ui.Context` 写剪贴板）；
  错误映射新增 `ErrVaultLocked` / `ErrVaultAuth` / `ErrVaultFormat`。
- 测试：启动四种状态；无库时既有用例全部通过；剪贴板守卫五个用例；
  闲置锁定边界；`Flush` / `MainWindowClosed` 清理。
- 验收：`go test ./ui/shell -run 'Vault|Clipboard'`；全量测试仍通过。

## 步骤 4：设置窗口「密码库」分类与迁移

文件：`ui/shell/settingspage.go`、`ui/shell/vaultview.go`（新）、
`ui/shell/icons/lock.svg`（新）、`ui/shell/icons.go`、`ui/shell/vaultview_test.go`（新）

- 分类表在「资产归属」与「备份与导出」之间加：
  `{id: "vault", label: "密码库", icon: lockIcon}`。
- 右侧内容：
  1. 状态：未创建 / 已锁定 / 已解锁 / 损坏 + 对应按钮与说明；
     未创建时显示钥匙串可迁移数量。
  2. 创建表单：主密码、确认主密码（≥ 8 字符，建议 ≥ 12）、创建；
     后台执行，按钮禁用并显示「正在创建…」。
  3. 主密码管理：修改主密码（锁定时要旧密码）、钥匙串托管复选框。
  4. 闲置自动锁定：1 / 5 / 15 / 30 分钟下拉，落盘。
  5. 危险动作：删除密码库（二次确认，默认「取消」）。
- 创建 / 迁移流程（`vaultview.go`）：
  - `store.SecretRefs()` 枚举 → 逐项从钥匙串读出（跳过 `ErrNoSecret`，其他错误计数）
    → `core.CreateVault`（生产参数）→ 切换路由 → 删除已迁移钥匙串项（失败计数）。
  - 失败保留钥匙串，不切换路由。
  - 提示迁移数量、失败数量；设置页显示「已迁移 N 项」。
- 托管：开启时要求已解锁并写 `vault:master`；关闭时删除；轮换后同步更新，
  失败则删除托管项并关闭开关。
- 删除密码库：删除文件与托管项、回到钥匙串模式、清空会话锁状态；元数据不动。
- 测试：分类渲染四种状态；创建成功 / 密码太短 / 不一致 / 写盘失败；
  迁移成功与部分失败；托管开关；修改主密码；删除密码库；设置落盘。
- 验收：无头渲染抽查 900×600 的设置窗口「密码库」分类。

## 步骤 5：解锁弹层与敏感操作门禁

文件：`ui/shell/vault.go`、`ui/shell/pages.go`、`ui/shell/settingspage.go`、
`ui/shell/secrets.go`、`ui/shell/serverpage.go`、`ui/shell/accountpage.go`、
`ui/shell/accountlib.go`、`ui/shell/backup.go`、`ui/shell/secrets_test.go` 等

- `vaultUIState`：`unlockOpen`、`origin`（main / settings）、`draft`、`err`、`busy`、
  `pending func()`。
- 主窗口 `View` 与设置窗口 `settingsView` 各自在 `origin` 匹配时渲染 `ui.Modal`：
  - 标题、密码输入（自动聚焦）、错误行、解锁 / 用钥匙串解锁 / 取消；
  - 回车提交、Esc / 点击外部取消；取消清空草稿与待执行动作；
  - 解锁后台执行，成功后清空草稿、执行一次 `pending`、关闭弹层。
- `withUnlocked(origin, what, pending)`：
  - 未创建 → 按旧行为（钥匙串）；
  - 已解锁 → 直接执行；
  - 已锁定 → 弹解锁，成功后执行。
- 接入点：
  - 复制密码（服务器 SSH / 面板 / 账号凭据 / 坚果云应用密码）；
  - 保存服务器 / 账号表单（写库失败保留草稿并提示）；
  - 清除密码；
  - 本地导出「包含密码」；
  - 坚果云手动备份。
- 锁定状态下的可见性：
  - 新增 `a.secretCopyable(ref)`：`Available() && (vault == nil || vault.Locked() || Has(ref))`，
    锁定也是「可点」，点击后解锁再判断是否存在。
  - 服务器页、账号页、账号库、坚果云密码行的「复制 / 清除」按钮改用该助手。
- 删除服务器 / 账号 / 面板：元数据照常删除；密码删除失败（锁定）只保留加密孤儿，不阻断。
- 错误映射集中在 `vaultErrText(err)`，不拼接密码。
- 测试：锁定下复制触发弹层；正确 / 错误密码；Esc 取消不执行；回车提交；
  保存表单锁定门禁；复制后 30 秒清除；锁定立即清除；用户改过剪贴板不误清。
- 验收：`go test ./ui/shell -run 'Vault|Secret|Clipboard'`。

## 步骤 6：备份与恢复改造

文件：`store/backup.go`、`store/backup_test.go`、`core/webdav.go`、
`core/webdav_test.go`、`ui/shell/backup.go`、`ui/shell/backup_test.go`、
`ui/shell/settingspage.go`

- `store.Backup()`：
  - 去掉 `includeSecrets` / `SecretLookup` 参数；只写元数据；
  - `BackupVersion = 2`；新备份不含 `secrets`；
  - `BackupResult` 去掉 `MissingSecrets`；
  - `BackupDoc` 保留 `IncludeSecrets` / `Secrets` 字段只为读 v1。
- `store.InspectBackup(data)`：返回格式、版本、是否含明文密码，供恢复前预检。
- `store.Restore()`：v2 正常；v1 的 `secrets` 逐条写回（调用方提供 `SecretWriter`），
  返回 legacy 写入计数与失败数；版本 > 2 拒绝。
- `core/webdav.go`：
  - `Upload` 按扩展名设置 Content-Type；
  - `parsePropfind` 保留 `.json` 与 `.portalvault`；
  - 测试覆盖两种文件的列表与上传头。
- `ui/shell/backup.go`：
  - 删除「包含密码」状态与二次确认；
  - `runBackup`：构建元数据 → 上传 JSON → 若密码库存在，读取
    `vault.portalvault` 原始字节并上传 `portal-vault-YYYY-MM-DD.portalvault`；
  - 保留策略：两类文件各保留 7 份；
  - 备份列表按日期聚合，显示是否含密码库；
  - `runRestore`：下载元数据 + 同日密码库 → 预检主密码 → 恢复元数据 →
    备份当前密码库 `.pre-restore.bak` → 原子替换 → 重建路由 → 重置会话；
  - 无密码库文件时只恢复元数据并提示；
  - 锁定 + 未托管时自动备份跳过并显示状态；手动备份弹解锁。
- `ui/shell/settingspage.go`：
  - 删除「包含密码」复选框；
  - 更新说明：「密码库以密文一并上传，云端无法读取」；
  - 列表行显示「含加密密码库」。
- 测试：新备份无明文；上传内容与文件名；保留 7 份；锁定时自动备份暂停；
  托管时可用；恢复密码库正确 / 错误主密码；本地 `.bak`；无密码库备份；
  v1 明文备份导入与失败计数。
- 验收：`go test ./store ./core ./ui/shell -run 'Backup|Restore|WebDAV'`。

## 步骤 7：文案、旧备份迁移与全量验证

文件：`ui/shell/pages.go`（欢迎页文案）、`ui/shell/settingspage.go`、
`docs/superpowers/specs/2026-10-14-portal-nutstore-backup-design.md`、
`CHANGELOG.md`（发版时）

- 欢迎页「账号凭据」卡片文案：钥匙串 → 本地加密密码库；
  备份卡片文案补充「密码以密文上传」。
- 设置页备份说明、关于页数据位置说明补一句密码库文件位置 / 状态。
- 旧备份：v1 含明文密码的恢复路径走通；提示用户删除云端旧文件。
- 日志审计：新增代码中不出现 `%v` / `%s` 拼接密码、主密码、`entries`。
- 文档回写：
  - 本设计补「实现记录」（含与设计的偏离）；
  - `2026-10-14-portal-nutstore-backup-design.md` 标注云端备份已由本设计扩展为
    「元数据 + 加密库」；
  - 发版时在 `CHANGELOG.md` 写一节，提醒用户创建密码库并清理旧的含明文备份。
- 全量验证：
  - `gofmt -l .`、`go vet ./...`、`go test ./...`；
  - `go test -race ./core ./store ./ui/shell`；
  - 三平台交叉编译（darwin / linux / windows）；
  - 无头渲染抽查：设置窗口「密码库」四态、解锁弹层、备份小节、恢复确认；
  - 手工冒烟：创建 → 迁移 → 复制（30 秒清除）→ 闲置锁定 → 备份 → 恢复。

## 接口与文件变更清单

| 位置 | 变更 |
|------|------|
| `go.mod` | 新增 `golang.org/x/crypto`（argon2） |
| `core/vault.go`（新） | 格式、KDF、AEAD、原子写入、锁定 / 清零 |
| `core/secret_router.go`（新） | 钥匙串 / 密码库路由，实现 `SecretStore` |
| `core/secret.go` | 不改变接口；新增错误常量在 vault 文件中 |
| `store/secretref.go` | `SecretRefs()` 枚举 |
| `store/backup.go` | `Backup()` 无密码；`BackupVersion=2`；`InspectBackup`；v1 兼容 |
| `store/model.go` / `store/store.go` | `VaultAutoLockMinutes`、`VaultKeychainCustody`、`Dir()` |
| `core/webdav.go` | Content-Type；保留 `.portalvault` |
| `ui/shell/clipboard.go`（新） | 剪贴板适配器 + 30 秒守卫 |
| `ui/shell/vault.go`（新） | 解锁状态机、闲置锁定、锁定清理 |
| `ui/shell/vaultview.go`（新） | 设置分类、创建 / 迁移 / 托管 / 轮换 / 重置 |
| `ui/shell/settingspage.go` | 新分类；备份小节去「包含密码」；文案 |
| `ui/shell/secrets.go` | 复制走守卫；锁定错误映射 |
| `ui/shell/serverpage.go` / `accountpage.go` / `accountlib.go` | `secretCopyable` 门禁 |
| `ui/shell/backup.go` | 加密库上传 / 配对恢复 / 自动备份锁定策略 |
| `ui/shell/shell.go` / `main.go` | 启动接线、Flush / 关窗锁定、闲置循环 |
| `ui/shell/icons/lock.svg` | 新图标 |

## 决策备忘

- 密码库只存「引用名 → 密码」，不搬元数据；引用名沿用 `store/secretref.go`。
- 整库一次性解密到内存，闲置锁定后丢弃；不按条解密。
- 未创建密码库时钥匙串行为不变；创建后不再写钥匙串业务密码。
- 主密码托管默认关闭；开启后启动自动解锁，设置页写明取舍。
- 闲置以「最近使用密码库」计时，默认 5 分钟，选项 1/5/15/30。
- 云端备份仍有两个文件：元数据 JSON（明文元数据）+ 密码库文件（密文）；
  不把元数据放进加密库（本次范围）。
- 本地导出仍可含明文密码（显式勾选 + 二次确认 + 解锁），与云端不同。
- v1 备份仍可恢复；恢复后建议用户删除云端旧明文备份。
- 旧备份 / 轮换主密码后的备份用当时的主密码；UI 明确提示。
- 测试用低成本 Argon2 参数；生产 64 MiB / 3 次 / 4 线程。
