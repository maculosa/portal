# Portal 坚果云备份设计

日期：2026-10-14
状态：已实现（待目视验收）
上游：[2026-10-12-portal-export-design.md](2026-10-12-portal-export-design.md)、[2026-10-12-portal-open-apps-design.md](2026-10-12-portal-open-apps-design.md)

> **2026-10-31 更新**：云端备份已由[本地加密密码库设计](2026-10-31-portal-vault-design.md)扩展为「元数据 JSON + 加密密码库文件」两个文件：新备份不再包含明文密码，密码库以密文上传。v1 备份（含 `secrets` 明文）仍可恢复；恢复旧备份后请删除云端的旧文件。本文 §3 的信封结构与「包含密码」选项只描述 v1 行为。

## 1. 背景与目标

Portal 的全部数据在本机（`portal.json`）与 macOS 钥匙串里，换机、重装、误删都会丢。本期在**设置窗口**里接入坚果云，把数据备份到云端，并能从云端恢复。

**目标**

1. 设置里配置坚果云账号与应用密码（密码存钥匙串，不落盘）。
2. 「立即备份」把整库数据上传到坚果云 WebDAV。
3. 应用运行期间每天自动备份一次（可开关）。
4. 云端按日期保留多份，保留最近 7 份。
5. 可列出云端备份并从其中一份恢复（恢复前二次确认 + 本地 `.bak` 兜底）。

**非目标**

- 不做加密备份、不做增量/多端合并（整库覆盖式）。
- 不做恢复预览与差异对比。
- 不搬坚果云自身的配置（见 §5.4）。

## 2. 接入方式：坚果云 WebDAV

坚果云对第三方应用只开放 **WebDAV**（个人账号无 OAuth/官方 REST API）：

- 服务地址：`https://dav.jianguoyun.com/dav/`
- 账号：坚果云注册邮箱
- 密码：在「账户信息 → 安全选项 → 第三方应用管理 → 添加应用密码」生成的**应用密码**（不是登录密码）
- 用到的动词：`MKCOL`（建目录）、`PUT`（上传）、`PROPFIND`（列目录）、`GET`（下载）、`DELETE`（删除）
- 免费版限制：每 30 分钟 ≤ 600 次请求（本期每天约 3–10 次，远低于）；单文件 ≤ 500M（`portal.json` 只有几 KB）

只用标准库 `net/http` + `encoding/xml`，不引入新依赖。

## 3. 数据模型

### 3.1 备份信封（store/backup.go 新增）

```json
{
  "format": "portal-backup",
  "version": 1,
  "createdAt": "2026-10-14T10:00:00+08:00",
  "includeSecrets": false,
  "document": { "version": 2, "settings": {...}, "projects": [...], "servers": [...], "accounts": [...] },
  "secrets": { "server:<id>:ssh": "<明文>", "account:<id>": "<明文>" }
}
```

- `format` / `version` 供恢复时识别与拒收更高版本（常量 `BackupFormat = "portal-backup"`、`BackupVersion = 1`，与 `ExportVersion` 独立）。
- `document` 就是 `portal.json` 的 `Document` 原样（含 `Version`，恢复时走既有迁移逻辑）。
- `secrets` 只在勾选「包含密码」且读到密码时出现；键是既有的钥匙串引用名（`SSHSecretRef` / `PanelSecretRef` / `Credential.SecretRefName`），因此恢复时引用名天然一致。

### 3.2 Settings 新增字段（store/model.go）

| 字段 | JSON | 语义 |
|------|------|------|
| `NutstoreAccount` | `nutstoreAccount,omitempty` | 坚果云账号（注册邮箱）；空表示未配置 |
| `NutstoreAutoBackup` | `nutstoreAutoBackup,omitempty` | 每天自动备份开关 |
| `LastBackupAt` | `lastBackupAt,omitzero` | 最近一次备份**尝试**的时间（成败都记），供「每天一次」判断与界面展示 |
| `LastBackupOK` | `lastBackupOK,omitempty` | 最近一次备份是否成功 |

### 3.3 钥匙串引用名（store/secretref.go 单一来源）

```go
// NutstoreSecretRef 是坚果云应用密码的钥匙串引用名。
const NutstoreSecretRef = "nutstore:password"
```

应用密码不落盘：草稿存内存，点「保存」才写钥匙串（与服务器面板密码的既有约定一致）。

## 4. 核心能力（core/webdav.go 新增）

```go
// NutstoreAuth 是坚果云 WebDAV 的凭据。
type NutstoreAuth struct {
    Account  string // 注册邮箱
    Password string // 应用密码
}

// RemoteFile 是云端目录里的一个文件。
type RemoteFile struct {
    Name     string
    Size     int64
    Modified time.Time
}

// NutstoreBackend 存取坚果云上的备份文件。
type NutstoreBackend interface {
    Upload(auth NutstoreAuth, dir, name string, data []byte) error
    List(auth NutstoreAuth, dir string) ([]RemoteFile, error) // 按修改时间倒序；目录不存在时为空列表
    Download(auth NutstoreAuth, dir, name string) ([]byte, error)
    Delete(auth NutstoreAuth, dir, name string) error // 不存在时返回 nil（幂等）
}

func NewNutstore() NutstoreBackend // 默认指向 https://dav.jianguoyun.com/dav/
```

实现要点：

- HTTP Basic Auth；`http.Client` 超时 30s。
- 目录按需创建：`MKCOL` 逐级尝试，`405`（已存在）视为成功。
- `PROPFIND`（`Depth: 1`）解析 `d:response` 的 `d:href`、`d:getcontentlength`、`d:getlastmodified`，只保留 `.json` 文件。
- 错误分类（供界面给可读文案）：`ErrNutstoreAuth`（401/403 映射为「账号或应用密码不正确」）、`ErrNutstoreNotFound`（404）；其余错误包装状态码与响应片段。
- 测试可注入 `newNutstoreAt(baseURL)`（同包小写构造），指向 `httptest` 假 WebDAV。

## 5. 备份与恢复

### 5.1 备份（store.Backup）

```go
type BackupResult struct {
    Data                     []byte // 备份 JSON（两空格缩进 + 末尾换行）
    Projects, Servers, Accounts int
    MissingSecrets           int    // 勾选含密码时读不到的项数
}
func (s *Store) Backup(includeSecrets bool, lookup SecretLookup) (BackupResult, error)
```

- 枚举钥匙串引用名：服务器的 SSH / 各面板 + 各账号的凭据，逐项 `lookup`；读不到的留空并计数，备份继续（与导出同一套 `readSecret` 语义）。
- 备份时把 **坚果云配置字段置零**（见 §5.4）。

### 5.2 位置与保留策略（shell）

- 目录：`Portal/`（WebDAV 根下），文件名 `portal-backup-2026-10-14.json`（`YYYY-MM-DD` 字典序即时间序）。
- 上传成功后 `List` → 只留 `portal-backup-*.json` → 按名称倒序**保留 7 份**，更早的 `Delete`。
- 同一天再次备份：同名覆盖（PUT 直接覆盖）。
- 同一时间只允许一个备份任务（`backup.running` 会话标志）。
- **清理失败不影响这次备份**：上传成功即算备份成功，保留策略的失败只是下次再清一次（不改变 `LastBackupOK`）。

### 5.3 恢复（store.Restore）

```go
type SecretWriter func(ref, password string) error

type RestoreResult struct {
    Projects, Servers, Accounts    int
    BackupAt                       time.Time
    IncludeSecrets                 bool
    SecretCount, FailedSecrets     int // 写回钥匙串的条数与失败数
}
func (s *Store) Restore(data []byte, write SecretWriter) (RestoreResult, error)
```

步骤：

1. 解析信封；`format` 不是 `portal-backup` → `ErrNotBackupFile`；`version > BackupVersion` → `ErrBackupTooNew`。
2. 取 `document`，跑既有 `migrateV1` + `applyDefaults`（旧备份也能恢复）；`document.version` 高于当前结构版本同样按 `ErrBackupTooNew` 拒绝。
3. **兜底**：当前 `portal.json` 先复制为 `portal.json.pre-restore.bak`（固定名，只留最近一次），失败则中止恢复（首次启动还没有数据文件时无需兜底）。
4. 替换内存文档 → `Save()` 落盘。
5. `includeSecrets` 时逐条 `write` 到钥匙串（按引用名排序，行为确定）；失败只计数、不阻断（数据已恢复，提示失败条数）。

调用侧：下载在后台协程，**替换数据放主线程**——整库替换不能与界面读取并发；
写入期间卡片显示「恢复中…」，恢复是罕见的主动操作，短暂停顿可接受。

### 5.4 坚果云配置不参与搬运

`Settings.NutstoreAccount / NutstoreAutoBackup / LastBackupAt / LastBackupOK` 是**本机配置**而非数据：

- **备份**时在信封的 `document.settings` 里置零（云端备份文件不含它们）。
- **恢复**时保留本机现值（不被备份内容覆盖），否则恢复一份旧的备份会把账号配置抹掉、备份功能随之失效。

`Terminal` / `Editor` 属于本机配置但可以随备份走：换机后若指向的应用不存在，既有逻辑会回落到「自动」。

## 6. 自动备份（每天一次）

- 开关：设置里的「每天自动备份」`Checkbox`（落盘 `Settings.NutstoreAutoBackup`）。
- 触发：后台 goroutine 每 30 分钟 tick 一次，条件满足即回主线程发起一次备份；应用启动时也检查一次。
- 条件（纯函数 `needAutoBackup`，便于单测）：

```go
needAutoBackup(enabled, account != "", hasPassword, last, now) bool
// = enabled && account 非空 && 钥匙串里有应用密码 && now.Sub(last) >= 24h
```

- 成功：静默更新 `LastBackupAt` / `LastBackupOK`（不弹提示，避免打扰）。
- 失败：主窗口 toast 一次（含原因）；`LastBackupOK=false`。
- 未配置账号或密码时静默跳过。
- 退出（`App.Flush`）时停止该 goroutine。
- 备份内容（含读钥匙串）与上传都在后台协程里完成（与导出同一做法）：含密码时要逐条读钥匙串，不能在主线程做。

## 7. 界面（设置窗口「备份与导出 · 坚果云备份」小节）

设置窗口是**左右两列**（左侧分类列表 + 右侧内容，见
[open-apps 设计 §5 修订](2026-10-12-portal-open-apps-design.md)）。坚果云与「导出到本地文件」
同属 **备份与导出** 分类：导出在前、坚果云在后（两个小节）。坚果云小节的控件自上而下：

1. 小节标题与说明：坚果云的接入方式与「要用**应用密码**，不是登录密码」及其生成路径。
2. 账号：`TextInput`（`Label("坚果云账号")`，改动即落盘 `NutstoreAccount`，与项目名称等输入同一约定）。
3. 应用密码：`Password()` 输入框 + 「保存密码 / 复制密码 / 清除密码」——草稿只在内存，点保存才进钥匙串（与服务器密码同一套语义）。这一行没有复用 `a.passwordRow`：它的提示通道固定在主窗口、也没有「保存」按钮（最终为这行单独写了 `nutstorePasswordRow`）。
4. 「包含密码」`Checkbox`（会话级，默认关）：勾选时备份会带上明文密码；点击「立即备份」时若已勾选则先二次确认（与导出同一约定）。
5. 「立即备份」按钮 + 状态小字：未配置账号/密码时禁用并提示；运行中显示「备份中…」；其余显示「上次备份：2026-10-14 10:00（成功 / 失败）」。
6. 「每天自动备份」`Checkbox`。
7. 「查看云端备份」按钮：点击后异步 `List`，展开列表（文件名 + 大小 / 修改时间 + 每行「恢复」按钮）；加载中显示占位，空列表显示「云端还没有备份」。
8. 恢复：点「恢复」→ 二次确认（危险动作，默认按钮落「取消」，文案说明会覆盖本地数据并先另存 `.bak`）→ 下载 + `store.Restore` → 重置会话状态 + 导航到最近项目（见 §8）。

布局取舍：这一小节的控件按**行内布局**（固定宽标签 + 控件同行；`查看云端备份`
用 `Row` + `Spacer` 保持自然宽度）；与导出的小节同处一个分类，内容高于窗口时
右侧内容区滚动查看（默认窗口 900×600）。

设置窗口是独立窗口（[open-apps 设计 §5 修订](2026-10-12-portal-open-apps-design.md)），提示走 `notifyInSettings`、对话框父窗口指向设置窗口。

## 8. 恢复后的会话状态

`portal.json` 换掉后，内存里的会话状态可能指向已不存在的项目 / 服务器 / 账号，需要一次重置：

- 清空：`serverDraft`、`accountLib` 草稿、各页 `States`、`probes`、`modulePaths`、`gitSeq` / `probeSeq` 等代号表。
- 停掉正在跑的任务 / 远端命令 / 部署（它们绑定的项目可能已经不在了）。
- 路由 `Replace(startPath(store))`：回到最近打开的项目；该项目已不存在时走欢迎页。
- 已删除项目的直达路由由既有「项目不存在」页兜底，但仍主动重置一次更干净。

## 9. 错误处理

| 场景 | 行为 |
|------|------|
| 未配置账号或应用密码 | 「立即备份」禁用，行内提示先填账号与应用密码 |
| 401 / 403 | 「坚果云账号或应用密码不正确」（`ErrNutstoreAuth`） |
| 超时 / 网络失败 | 「备份失败：<原因>」；自动备份失败另弹一次 toast |
| 云端目录不存在 | `List` 返回空列表，界面显示「云端还没有备份」 |
| 恢复的文件不是备份 | 「这不是 Portal 的坚果云备份文件」（`ErrNotBackupFile`） |
| 备份版本高于本版 | 「备份文件来自更新版本的 Portal」（`ErrBackupTooNew`） |
| 本地 `.bak` 写失败 | 中止恢复并提示（不覆盖现有数据） |
| 恢复时钥匙串写入失败 | 数据照常恢复，提示失败条数 |

## 10. 测试策略

| 层 | 覆盖 |
|----|------|
| `core` | `httptest` 假 WebDAV：`MKCOL` 逐级建目录（405 幂等）、`PUT` 内容与 `Authorization` 头、`PROPFIND` 列表解析（href 解码、时间解析、只留 `.json`）、`GET`、`DELETE` 幂等；401 → `ErrNutstoreAuth`、404 → `ErrNutstoreNotFound` |
| `store` | `Backup`：信封字段、（不含 / 含）密码、缺失计数、坚果云字段置零；`Restore`：成功替换并落盘、先写 `.bak`、`ErrNotBackupFile`、`ErrBackupTooNew`、写密码失败计数、恢复保留本机坚果云配置、v1 备份可迁移恢复 |
| `shell` | 卡片渲染与禁用条件；「立即备份」经注入 fake 上传的目录 / 文件名 / 内容，并断言保留策略删除第 8 份；含密码时二次确认；「查看云端备份」列表与空态；「恢复」二次确认 + 状态重置 + 导航；`needAutoBackup` 纯函数（含 24h 边界） |
| 注入 | `config` 增 `nutstore core.NutstoreBackend`，缺省用 `core.NewNutstore()`；`testApp` 缺省注入内存实现，单元测试不发真实网络请求 |

`shell` 用例先经 `openSettingsSection(t, tt, "备份与导出")` 切到该分类再操作控件
（设置窗口是左分类 + 右内容的布局，见 §7），驱动视口用生产尺寸 900×600。

## 11. 不做

- 不做加密与端到端加密：备份是明文 JSON；含密码需用户显式勾选并二次确认。
- 不做增量备份、多端合并与冲突解决：整库覆盖式。
- 不做恢复预览 / 差异对比 / 单条恢复。
- 不做任意 WebDAV 地址配置（只对坚果云；实现留了 `baseURL`，日后要扩展再开设置项）。
- 不做云端的自动清理策略配置（固定保留 7 份）。
