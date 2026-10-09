# Portal 服务器凭据与备注设计（Phase 5a 补充）

日期：2026-10-09
状态：已确认（待实现计划）
上游：`2026-10-09-portal-phase5a-servers-design.md`

## 1. 背景与目标

Phase 5a 的服务器库只登记连接信息（名称、目标、端口、用户、目录），并明确「不存凭据，全交给系统 ssh」（5a 设计 §9）。实际使用中，服务器上还有一批需要「记下来、随时能查」的东西：

- SSH 账号的密码（不少机器仍是密码登录）
- 面板入口：宝塔（BT）或 1Panel 的地址、账号、密码
- 一台机器的杂项备注（如面板安全入口、到期时间、特殊端口说明）

本期把服务器记录扩展成一个**凭据台账**：Portal 只做记录与查阅（一键复制账号/密码、一键打开面板），不改变现有「远端执行走系统 ssh 免密」的链路。

密码不写进 `portal.json`，而是存进 **macOS 钥匙串**（调用系统 `security` 命令）：数据文件可以随意备份、同步，里面没有任何密码。

## 2. 范围

### 本期包含

- `store`：`Server` 增 `Notes`（备注，Markdown）与 `Panels`（面板登记，可增删的列表）
- `core`：新增 `SecretStore`（系统钥匙串读写）+ macOS 实现（`security` 命令）+ 其他平台返回 `ErrUnsupported`；`OpenKind` 增 `KindURL`（用系统浏览器打开面板地址）
- 界面：全局服务器页扩展「SSH 密码」「面板」「备注」三块；密码支持复制、清除；面板支持增删改、打开、复制账号/密码
- 删除服务器 / 删除面板时同步清理对应的钥匙串项

### 本期不包含

- 用密码执行远端命令（需要 sshpass；执行仍走系统 ssh 免密）
- 面板自动登录（把账号密码填进浏览器）
- 项目页「服务器」页签的凭据入口（本期只在全局服务器页维护与查阅）
- 每台服务器多个 SSH 账号（沿用现有「用户」字段，一台一个）
- 凭据落盘 / 导出 / 跨机同步（钥匙串不随 portal.json 走，换机需重新录入）
- Windows / Linux 的钥匙串（仅保证编译通过与界面降级提示）

## 3. 数据层（store）

```go
// Server 增字段：
// Notes 是备注文本（Markdown），可为空。
Notes string `json:"notes,omitempty"`
// Panels 是这台服务器上登记的管理面板，可为空切片。
Panels []Panel `json:"panels,omitempty"`

// Panel 是服务器上一个管理面板的登记信息；密码放在系统钥匙串里，不落盘。
type Panel struct {
    ID      string `json:"id"`              // 稳定标识（NewID 生成），钥匙串以它定位密码
    Kind    string `json:"kind"`            // 面板类型：bt / 1panel / other
    Label   string `json:"label,omitempty"` // 显示名；空时界面按 Kind 取默认名
    URL     string `json:"url,omitempty"`   // 面板地址（含端口与安全入口）
    Account string `json:"account,omitempty"`
}

// 面板类型常量（存进 JSON 的稳定值，界面显示中文）。
const (
    PanelKindBT     = "bt"     // 宝塔面板
    PanelKind1Panel = "1panel" // 1Panel
    PanelKindOther  = "other"  // 其他面板
)
```

- 不加新的 `Store` 方法：`Notes` 与 `Panels` 都随现有的 `UpdateServer` 就地修改
- 面板的 `ID` 在「＋ 添加面板」时生成（`NewID`），此后不随编辑变化（钥匙串按它定位）
- `Kind` 只存稳定代码，界面负责中文显示（与「Host 合法性由界面校验」同一分工）

## 4. 系统交互层（core）

### 4.1 钥匙串（`core/secret.go` + 平台文件）

```go
// SecretStore 读写系统钥匙串里的密码；Portal 自己的数据文件不落盘任何密码。
type SecretStore interface {
    // Available 报告当前平台是否支持钥匙串；不支持时其余方法返回 ErrUnsupported。
    Available() bool
    // Set 写入或更新 ref 对应的密码。
    Set(ref, password string) error
    // Get 返回 ref 对应的密码；没有这一项时返回 ErrNoSecret。
    Get(ref string) (string, error)
    // Delete 删除 ref 对应的密码；项不存在时返回 nil（幂等）。
    Delete(ref string) error
}

// ErrNoSecret 表示钥匙串里没有这一项。
var ErrNoSecret = errors.New("core: secret not found")

func NewSecrets() SecretStore
```

macOS 实现（`secret_darwin.go`）调用 `/usr/bin/security`，服务名固定 `portal`，`ref` 作为 account：

| 方法 | 命令 |
|------|------|
| Set | `security add-generic-password -U -s portal -a <ref> -w <password>` |
| Get | `security find-generic-password -s portal -a <ref> -w`（输出去掉末尾换行） |
| Delete | `security delete-generic-password -s portal -a <ref>` |

- 退出码 `44`（errSecItemNotFound）在 Get 里映射为 `ErrNoSecret`，在 Delete 里视为成功
- 可执行文件路径可注入（`keychain{bin}`），测试用假 `security` 脚本
- 其他平台（`secret_other.go`）：`Available()` 为 false，其余返回 `ErrUnsupported`

### 4.2 打开面板地址

`OpenKind` 增 `KindURL`：用系统默认浏览器打开（macOS：`open <url>`），与 `KindFinder` 同为快速返回的命令。

## 5. 界面与状态（ui/shell）

### 5.1 钥匙串引用名

```
server:<服务器ID>:ssh               SSH 密码
server:<服务器ID>:panel:<面板ID>     面板密码
```

服务器 ID / 面板 ID 都是稳定标识，重建数据后引用不变。

### 5.2 全局服务器页的表单扩展

```
生产 web 1                        [测试连接] [在终端中打开]
  名称     [生产 web 1        ]
  目标     [deploy@10.0.0.8   ]  端口 [22]  用户 [deploy]
  远端目录 [~/apps/portal     ]
  SSH 密码 [输入新密码，留空不改      ]  [复制] [清除]
           密码保存在 macOS 钥匙串，portal.json 里不落盘
  面板
    ┌ [宝塔 ▾] [生产面板      ]                            [删除面板]
    │ 地址 [http://1.2.3.4:8888/abc]  账号 [admin]
    │ 密码 [输入新密码，留空不改   ]  [复制] [清除]   [打开面板] [复制账号]
    └ …
    [＋ 添加面板]
  备注     [Markdown 文本区（随「保存」落盘）]
  被引用   …
  连接状态 …
  [保存] [删除服务器] [取消]
```

- **密码草稿只在内存里**：输入框用掩码显示（`Password()`），非空时点「保存」把密码写进钥匙串（SSH 一条、有密码的面板各一条），保存成功后清空输入框（表示「不改动」）；点「取消」什么都不写
- **[复制] / [清除] 即时生效**（不经过「保存」）：复制 = 后台读钥匙串 → 主线程写剪贴板；清除 = 删钥匙串项（幂等）
- **面板编辑全部随「保存」生效**（含删除）：保存时对比已存面板 ID 与草稿，草稿里消失的面板从记录中移除并清理其钥匙串项；「取消」则连删除一起回滚
- **类型下拉**：宝塔 / 1Panel / 其他（显示中文，存代码）；显示名留空时界面按类型给默认名
- **地址规范化**：保存时去掉首尾空白，无 `://` 前缀则补 `http://`；地址为空时「打开面板」按钮禁用
- **备注**：Markdown 文本区（不预览，与项目备注一致），随「保存」落盘
- **非 macOS**：`Available()` 为 false 时，密码输入与复制 / 清除按钮禁用，并显示「当前平台不支持系统钥匙串，密码请用系统工具管理」；账号、地址、备注照常可用

### 5.3 状态（serverpage.go）

```go
// serverDraft 是全局服务器页的表单草稿（本期扩展）。
type serverDraft struct {
    forID string // 草稿所属：服务器 ID 或 "new"
    Name, Host, Port, User, Dir string
    Notes       string       // 备注草稿
    SSHPassword string       // SSH 密码草稿：仅内存，非空时随「保存」写入钥匙串
    Panels      []panelDraft // 面板草稿
}

// panelDraft 是面板卡片的内存草稿（密码不进 store）。
type panelDraft struct {
    ID, Kind, Label, URL, Account string
    Password string // 面板密码草稿：仅内存，非空时随「保存」写入钥匙串
}
```

`App` 增 `secrets core.SecretStore`（config 注入，测试用假实现），钥匙串操作一律走 `a.asyncRun`：读写 `security` 可能弹系统授权框，同步调用会把主线程卡住（与目录选择器、确认框同一教训）。

## 6. 错误处理

| 场景 | 行为 |
|------|------|
| 密码写入失败（钥匙串拒绝、非 macOS） | 提示「写入钥匙串失败：<原因>」，其余字段照常保存，不阻断 |
| 复制时钥匙串里没有该项 | 提示「钥匙串里没有这台服务器的 SSH 密码，先在表单里保存一次」（面板同理） |
| 清除时项不存在 | 视为成功（幂等），提示「已清除」 |
| 读取被用户在授权框里拒绝 | 提示「读取钥匙串失败：<security 的报错>」，不改界面状态 |
| 密码输入框留空 | 保存时不改动钥匙串里已有的密码 |
| 面板地址没写 scheme | 保存时自动补 `http://` |
| 面板地址为空 | 「打开面板」按钮禁用；其余字段照常保存 |
| 删除服务器 | 同步删除 SSH 与全部面板的钥匙串项；钥匙串失败只提示，不阻断删除 |
| 面板在草稿里被删除 | 保存时从记录移除并清理其钥匙串项 |
| 非 macOS | 密码控件禁用并给出说明；账号、地址、备注照常 |
| 打开面板失败（浏览器命令不可用） | 提示「打开失败：<原因>」 |

## 7. 测试策略

| 层 | 覆盖 |
|----|------|
| `core` | 假 `security` 脚本：Set 的 argv（含 `-U`、`-s portal`、`-a <ref>`、`-w` 与密码）、Get 去掉末尾换行、未找到（退出码 44）映射为 `ErrNoSecret`、Delete 幂等、其他错误向上传递；`KindURL` 的 `open <url>` 参数 |
| `store` | `Notes` 与 `Panels` 随文档往返、空字段与空列表 `omitempty`、`Kind` 原样保存 |
| `ui/shell` | 假 `SecretStore`：保存写入 SSH 与面板密码（空密码不写）、复制进剪贴板与未找到提示、清除调用 Delete、面板增删随保存且被删面板的项被清理、地址补 scheme、备注落盘、删除服务器清理全部项、`Available()==false` 时控件降级、取消不写钥匙串不改数据 |
| 手工 | 真机验证 `security` 读写：保存后 `security find-generic-password -s portal -a server:<ID>:ssh -w` 能取到密码，重启应用后记录与密码都在 |

## 8. 验收标准

1. 全局服务器页可维护 SSH 密码、面板（类型 / 显示名 / 地址 / 账号 / 密码，可增删）与备注；重启应用后记录与密码都还在
2. 终端执行 `security find-generic-password -s portal -a server:<ID>:ssh -w` 能取到刚保存的密码（真机）
3. 「复制」把密码写入剪贴板；没保存过时给出可读提示
4. 「清除」后钥匙串项消失；删除服务器 / 在草稿里删除面板并保存后，对应项也消失
5. 「取消」编辑不写钥匙串、不改数据
6. 面板地址不写 `http://` 也能保存，且「打开面板」能在浏览器打开
7. `CGO_ENABLED=0 GOOS=linux/windows go build ./...` 通过；非 macOS 上密码控件为禁用态并显示说明
8. `go test ./...` 通过

## 9. 假设与风险

- **密码经 argv 传给 `security`**：写入瞬间密码会出现在本机进程参数里（同机同用户可见）。这是 `security` CLI 的固有行为，设计上已确认接受；比明文落盘仍是明显改进
- **钥匙串项由 `security` 创建，默认信任 `security` 自身**：Portal 的读写同样经 `security`，通常不会弹授权框；手工在「钥匙串访问」里创建的项才可能弹一次，选「始终允许」即可
- **密码不随 portal.json 备份 / 迁移**：换机或重装后需重新录入；Portal 不提供导出（导出等于把密码落盘）
- **复制 / 清除即时生效，取消不回滚**：与表单字段（随「保存」）不同，界面上以按钮位置区分；此取舍已确认
- **凭据只用于查阅**：远端执行仍走系统 ssh 免密（5a 不变）；「测试连接」「运行」不读取钥匙串
- **一台服务器一个 SSH 账号**：沿用现有「用户」字段；多账号需求另做设计
- **面板密码与其他字段同等敏感**：统一存钥匙串，服务名 `portal`，引用名含服务器与面板 ID

## 10. 实现顺序（供实现计划展开）

1. `core`：`SecretStore` 接口 + macOS `security` 实现 + `KindURL` + 测试（假 `security` 脚本）
2. `store`：`Server.Notes` / `Server.Panels` / `Panel` 模型 + 往返与 `omitempty` 测试
3. `ui/shell`：草稿扩展（备注、面板、两个密码草稿）与保存流程（写钥匙串、清理被删面板的项）+ 假 `SecretStore` + 测试
4. `ui/shell`：服务器页 UI（密码行、面板卡片、备注框、打开面板）+ 测试
5. 收尾：删除服务器清理钥匙串、非 macOS 降级、错误处理逐条对照 §6、`go vet` / `go test` / `-race` / 交叉编译，然后按 §8 真机验收