# Portal 服务器与账号导出设计

日期：2026-10-12
状态：设计完成，待实现

## 1. 背景与目标

全局服务器库与全局账号库的数据目前只能留在本机 `portal.json` 与系统钥匙串里，
无法带出：换机、留档、给同事一份资产清单都做不到。

目标：在设置页把「服务器」与「账号」分别导出为 JSON 文件。

1. 入口在设置页（`/settings`）新增的「导出」分区，服务器与账号各一行、各导各的；
2. 格式为 JSON（独立于 portal.json 的对外格式，带格式版本号，便于日后导入）；
3. 密码默认不导出；勾选「包含密码」后从钥匙串读取并以明文写入导出文件，
   导出前二次确认；
4. 保存位置走系统「另存为」对话框（`mygo.Dialog.Save`），默认文件名为
   `portal-servers-YYYY-MM-DD.json` / `portal-accounts-YYYY-MM-DD.json`。

本期不做：导入（格式已为它留好版本号）、CSV / Markdown 格式、复制到剪贴板、
导出项目与设置数据、导出目录记忆。

## 2. 导出文件的形状

导出格式独立于 `portal.json`：字段是库内数据的 1:1 投影（关联只保留 ID，
便于日后导入还原），并加 `format` / `version` / `exportedAt` / `includeSecrets`
四个信封字段。格式版本从 1 开始，将来形状变化时递增。

### 2.1 服务器（`portal-servers`）

```json
{
  "format": "portal-servers",
  "version": 1,
  "exportedAt": "2026-10-12T21:45:00+08:00",
  "includeSecrets": true,
  "servers": [
    {
      "id": "a1b2…", "name": "生产 web 1", "host": "prod-web-1", "port": 22,
      "user": "root", "dir": "/srv/app", "notes": "…",
      "panels": [ { "id": "p1…", "kind": "bt", "label": "宝塔",
                    "url": "https://…", "account": "admin" } ],
      "vendor": "阿里云", "region": "华东1（杭州）", "company": "宸阳",
      "tags": ["生产"],
      "spec": { "cpu": "2", "memory": "4", "disk": "80",
                "bandwidth": "5", "os": "CentOS 7.9", "expiry": "2026-12-31" },
      "status": "running",
      "secrets": { "ssh": "明文密码", "panels": { "p1…": "明文密码" } }
    }
  ]
}
```

- 服务器条目直接嵌入 `store.Server`（该结构没有内部字段，投影即全字段）；
- `secrets` 仅在勾选「包含密码」时出现：`ssh` 为该服务器的 SSH 密码，
  `panels` 以面板 ID 为键（ID 与 `panels[].id` 对应）；读不到（含未设置）
  的项留空省略；
- 不含密码时 `secrets` 与 `includeSecrets` 分别为省略与 `false`。

### 2.2 账号（`portal-accounts`）

```json
{
  "format": "portal-accounts",
  "version": 1,
  "exportedAt": "2026-10-12T21:45:00+08:00",
  "includeSecrets": true,
  "accounts": [
    {
      "id": "c3d4…", "name": "前台", "url": "https://…",
      "credentials": [ { "id": "e5f6…", "account": "admin",
                         "notes": "仅后台使用", "password": "明文密码" } ],
      "serverId": "a1b2…", "pinnedAt": "2026-10-12T09:00:00+08:00"
    }
  ]
}
```

- 账号条目用**显式结构**而不是嵌入 `store.Account`：凭据里的 `secretRef`
  是 v1 迁移的内部细节（旧的钥匙串引用名），不应出现在导出文件里；
- 凭据的 `password` 仅在勾选「包含密码」时出现；
- 密码读不到（含未设置）时省略该字段。

## 3. store 层：导出构建

新增 `store/export.go`（导出模型与构建函数）与 `store/secretref.go`
（钥匙串引用名推导，见 §3.2）。

```go
// SecretLookup 按钥匙串引用名读取密码；生产注入 core.SecretStore.Get。
// 返回错误（含「没有这一项」）时该项留空并计入 MissingSecrets。
type SecretLookup func(ref string) (string, error)

// ExportResult 是一次导出的产物与统计。
type ExportResult struct {
    Data           []byte // JSON 文本（两空格缩进 + 末尾换行）
    Count          int    // 导出的条目数（服务器台数 / 账号个数）
    MissingSecrets int    // 未读到的密码项数（含从未设置过的）
}

// ExportServers 构建服务器导出文档；includeSecrets 为真时经 lookup 读取密码。
func (s *Store) ExportServers(includeSecrets bool, lookup SecretLookup) (ExportResult, error)

// ExportAccounts 构建账号导出文档；同上。
func (s *Store) ExportAccounts(includeSecrets bool, lookup SecretLookup) (ExportResult, error)
```

两个构建函数只在序列化失败时返回错误（正常结构不会失败），界面按「导出失败」
提示；这是与设计 brief 的唯一出入，见 §9。

### 3.1 密码读取语义

- `includeSecrets` 为假：完全不调用 `lookup`，`MissingSecrets` 为 0；
- 为真：逐项调用，任何错误（含 `core.ErrNoSecret` 这类「没有这一项」）都
  按「读到空」处理——该项留空、`MissingSecrets` 加一，导出继续；
- `lookup` 为 nil 且 `includeSecrets` 为真：全部按读不到处理（防御性，正常
  流程不会发生）；
- 空库：照常产出 `"servers": []` 空数组的合法文档（界面层会先拦下并提示，
  见 §5）。

### 3.2 引用名推导迁入 store

导出需要与运行期完全一致的钥匙串引用名（`server:<ID>:ssh`、
`server:<ID>:panel:<面板ID>`、凭据的 `SecretRef` 优先否则 `account:<凭据ID>`），
这套规则今天是 `ui/shell/secrets.go` 里的三个私有函数。把规则迁入 store，
避免两处各写一份：

```go
// store/secretref.go
func SSHSecretRef(serverID string) string
func PanelSecretRef(serverID, panelID string) string
func (c Credential) SecretRefName() string // SecretRef 优先，否则 account:<ID>
```

`ui/shell/secrets.go` 的三个函数删除，调用点与测试改为调用 store 版本；
引用名规则本属于数据模型（`store/model.go` 的注释就是这么写的）。

## 4. 界面：设置页「导出」分区

「外部应用」分区之后新增「导出」分区（沿用现有卡片样式）：

```
导出
把服务器与账号数据导出为 JSON 文件，保存位置在系统「另存为」对话框中选。
密码只在系统钥匙串里，默认不导出；勾选「包含密码」会以明文写入文件，导出前会再确认。

服务器   [☐ 包含密码]   [导出]   共 3 台
账号     [☐ 包含密码]   [导出]   共 2 个
```

- 两行完全独立：各自的「包含密码」复选框（`ui.Checkbox`）与「导出」按钮
  （`ui.Button`，测试用 `Label` 固定为「导出服务器 / 导出账号」）；按钮不带
  省略符（验收后按反馈去掉，同批移除了其余对话框按钮的省略符，见
  [2026-10-10 UI/UE 修正设计 §7](2026-10-10-portal-uiux-critical-fixes-design.md)）；
- 行尾灰色小字显示条目数；为 0 时按钮禁用、小字改为「还没有服务器」/
  「还没有账号」；
- 复选框是**会话级状态**（App 上两个 bool，默认 false，不持久化）：
  含密码导出是单次动作，默认关闭、不记忆更安全。

## 5. 导出动作流程

点击「导出」后：

1. 勾选了「包含密码」→ 先 `askConfirm`（标题「导出包含明文密码」，
   正文说明文件将包含服务器 SSH / 面板密码与账号凭据密码，按钮
   「继续导出 / 取消」，默认落「取消」）；取消即结束；
2. 后台 `asyncRun`：系统「另存为」对话框（标题「导出服务器 / 导出账号」，
   `DefaultPath` 为主目录 + 默认文件名，过滤器 `json`，按钮「导出」）；
   用户取消（返回空路径）→ 静默结束；
3. 构建 JSON（含密码时读钥匙串，可能弹系统授权框，已在后台线程）；
4. `os.WriteFile` 写文件，权限 `0600`（含密码时是明文密码，统一收紧）；
5. 回主线程 toast：

| 情形 | 提示 |
|---|---|
| 成功 | `已导出 3 台服务器 → portal-servers-2026-10-12.json`，带「打开所在文件夹」按钮（访达打开导出目录） |
| 成功但有缺失 | 追加 `（2 项密码未读到，已留空）` |
| 空库（按钮禁用时的兜底） | `还没有服务器可导出` |
| 写文件失败 | `导出失败：…` |
| 对话框本身失败 | `导出失败：…`（确认对话框失败沿用现有 `无法显示确认对话框` 文案） |
| 用户取消 | 静默 |

### 5.1 保存对话框的注入

沿用 `picker` / `confirm` 的既有模式，让测试不弹真对话框：

```go
// ui/shell/system.go
type dialogSaver struct{ win *mygo.Window }
// SaveFile 打开「另存为」对话框并返回目标路径；取消返回空路径且 err 为 nil。
func (s *dialogSaver) SaveFile(title, defaultName string) (string, error)

// ui/shell 窄接口（config.fileSaver 注入，SetWindow 时回填 win，与 dialogPicker 一致）
type fileSaver interface {
    SaveFile(title, defaultName string) (string, error)
}
```

## 6. 测试计划

**store/export_test.go**

1. 不含密码：`format` / `version` / `includeSecrets=false`、服务器全字段
   （spec / panels / tags）齐全、无 `secrets` 键；
2. 账号不含密码：无 `password` 键，且凭据**不含** `secretRef`（内部细节不外泄）；
3. 含密码：SSH / 面板 / 凭据密码按引用名读出并落位；读不到与从未设置的项
   留空、`MissingSecrets` 计数正确；
4. `lookup` 为 nil 且含密码：全部留空、计数为全部密码位。

**ui/shell（export_test.go + settingspage 相关用例）**

1. 设置页渲染：导出分区、两个复选框、两个按钮与条目数小字；
2. 未勾选密码点「导出服务器…」：不弹确认、直接调注入的 fileSaver，
   写出文件内容可解析且不含 `secrets`，成功 toast；
3. 勾选含密码：确认框出现（注入 confirm 记录）；取消 → 不调 fileSaver、
   无文件；确认 → 文件含 `secrets`；
4. 另存为取消（fileSaver 返回空路径）：无文件、无成功 toast；
5. 空库：按钮禁用（渲染断言）+ 动作兜底提示。

## 7. 决策备忘

- **格式独立**：导出 JSON 不带 `portal.json` 的内部信息（版本号之外的
  `secretRef`、项目引用、设置），换机与留档都干净；
- **默认不含密码、开关不持久化**：密码是钥匙串资产，导出是泄露面，
  安全默认优先；
- **先选位置再读密码**：避免用户取消保存后白读一次钥匙串（可能触发授权框）；
- **文件权限 0600**：含密码的文件统一收紧，不含密码也一致，避免因忘记勾选
  与否产生两套权限；
- **引用名规则迁 store**：导出与运行期必须用同一套引用名，单一来源；
- **不做**：导入、其他格式、剪贴板、导出目录记忆、项目数据导出。

## 8. 涉及文件

| 文件 | 改动 |
|---|---|
| store/secretref.go（新） | `SSHSecretRef` / `PanelSecretRef` / `Credential.SecretRefName`（由 ui/shell/secrets.go 迁入） |
| store/export.go（新） | 导出模型与 `ExportServers` / `ExportAccounts` |
| store/export_test.go（新） | 见 §6 |
| ui/shell/secrets.go | 删除三个引用名函数，调用点改调 store |
| ui/shell/system.go | `fileSaver` 接口与 `dialogSaver`（系统「另存为」） |
| ui/shell/shell.go | config / App 增加 `fileSaver`；两个会话级「包含密码」bool；`SetWindow` 回填 |
| ui/shell/export.go（新） | `exportKind`、`exportKinds`、`exportLibrary`（确认 → 另存为 → 写文件 → 提示） |
| ui/shell/settingspage.go | 「导出」分区与 `exportSettingRow` |
| ui/shell/export_test.go（新） | 见 §6 |

## 9. 实现记录（与设计的出入）

- **构建函数返回 error**：`ExportServers` / `ExportAccounts` 返回
  `(ExportResult, error)`，只在 `json.MarshalIndent` 失败时非空（正常结构不会
  失败），界面统一按「导出失败：…」提示——比静默产出空文件更诚实。
- **`exportKind` 汇聚两行差异**：行标签、对话框标题、默认文件名前缀、量词、
  空库提示、密码称呼、条目数与构建函数都集中在 `exportKind`，设置页渲染与
  导出流程各一份代码服务两行。
- **含密码确认**：沿用 `askConfirm`（标题「导出包含明文密码」、
  按钮「继续导出 / 取消」，默认落「取消」），与删除类危险动作同一套对话框。
- **成功提示带行动按钮**（验收后追加）：`notifyAction` 记录文案 + 按钮，
  `flushPending` 走框架的 `ui.ToastAction`（显示 8 秒）；按钮用既有的
  `opener.Open(KindFinder, 目录)` 在访达打开导出目录，目录在提示生成时
  捕获，避免下次导出改写旧提示的落点。
- **「导出」按钮去掉省略符**（验收后追加）：按钮文案为「导出」；同批把
  「删除服务器 / 删除账号 / 删除任务 / 清除密码 / 移除引用」等对话框按钮的
  省略符一并去掉（见 2026-10-10 UI/UE 修正设计 §7 修订）。
- **测试约定**：数据在测试器建好之后写入的场景需补一帧 `tt.Frame()` 再断言
  （首帧已渲染，`AddServer` 不会触发重绘）。