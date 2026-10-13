# Portal 「账号管理」独立账号库设计

日期：2026-10-12
状态：设计完成，待实现

## 1. 背景与目标

当前「账号」（服务名、域名、凭据、关联服务器、monorepo 子目录）分散在每个项目的
`Project.Accounts` 里，只能在对应项目的「账号」页签中维护：要找一个账号必须先进
项目，跨项目的账号无法集中查看，也无法复用。

目标：

1. 把账号提升为全局实体，建立统一的「账号管理」模块，集中查看与维护全部账号；
2. 账号可被多个项目引用，也可以不属于任何项目（独立存在）；
3. 入口放在模块图标栏（rail），快捷键 ⌘⇧A；
4. 旧数据（portal.json v1）零手工迁移、旧钥匙串密码零搬运继续可用；
5. 项目内「账号」页签保留，改为「本项目引用的账号」视图。

## 2. 数据模型（portal.json v1 → v2）

### 2.1 全局账号库

```go
// Document 增加全局账号库
Accounts []Account `json:"accounts,omitempty"`

// Account 升级为全局实体：不再带项目专属字段。
type Account struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`               // 服务名，必填
	URL         string       `json:"url,omitempty"`      // 域名或地址
	Credentials []Credential `json:"credentials,omitempty"`
	// ServerID 直接指向全局服务器库（Server.ID），可空；被删服务器显示为已移除。
	ServerID string `json:"serverId,omitempty"`
}

// Credential 增加 SecretRef：仅迁移数据写入（见 §3），新凭据留空。
type Credential struct {
	ID        string `json:"id"`
	Account   string `json:"account,omitempty"`
	Notes     string `json:"notes,omitempty"`
	SecretRef string `json:"secretRef,omitempty"`
}

// ProjectAccount 是项目对账号的引用：子目录是项目级信息，各项目分别维护。
type ProjectAccount struct {
	AccountID string `json:"accountId"`
	Dir       string `json:"dir,omitempty"` // 服务代码的相对目录，相对项目根，空为项目根
}

// Project.Accounts 类型由 []Account 改为 []ProjectAccount。
```

`Version` 由 1 升到 2。

### 2.2 语义变化

| 项目 | v1 | v2 |
|---|---|---|
| 归属 | 每个账号属于唯一项目 | 全局库；0..N 个项目引用 |
| 关联服务器 | 只能选「本项目已引用的服务器」 | 直接选全局服务器库（含未被任何项目引用的） |
| monorepo 子目录 | 账号字段 | 项目引用字段（各项目独立） |
| 删除账号 | 项目内直接删除 | 全局页删除（清理全部引用）；项目内是「移除引用」 |

## 3. 迁移与钥匙串兼容（零搬运）

### 3.1 装载迁移（store.Load）

`Load` 在现有 `json.Unmarshal` 之外，再用一份 v1 影子结构读取同一份文件（双解码）：

```go
// legacyDocV1 只用于从 v1 文件里取回项目下的旧账号（新结构已无法表达）。
type legacyDocV1 struct {
	Projects []struct {
		ID       string            `json:"id"`
		Accounts []legacyAccountV1 `json:"accounts"`
	} `json:"projects"`
}
type legacyAccountV1 struct {
	ID, Name, URL, Account, ServerID, Dir string
	Credentials                           []Credential
}
```

当 `Version < 2` 时对每个项目执行：

1. 沿用既有规则把旧「单账号」字段迁移成凭据（凭据 ID 沿用账号 ID，见现
   `migrateAccountCredentials`）；
2. 每条凭据写入 `SecretRef = "project:<项目ID>:account:<凭据ID>"`（即今天的引用名，
   旧密码原地可用）；
3. 账号整体提升进 `Document.Accounts`（ID/Name/URL/Credentials/ServerID 原样）；
4. 项目侧重建引用列表：`AccountID = 账号 ID`、`Dir` 取旧账号的 `Dir`（保持顺序）；
5. 全部完成后 `Version = 2`，下次保存即为新结构。

v1 文件里 `projects[].accounts` 会被新结构解成「空引用的 ProjectAccount」，迁移直接
用第 4 步的结果整表替换，不叠加。

### 3.2 钥匙串引用名

```go
// credentialSecretRef 返回一条凭据密码的钥匙串引用名：
// 迁移数据沿用 SecretRef 里保存的旧名（project:<pid>:account:<cid>）；
// 新凭据用 account:<凭据ID>。
func credentialSecretRef(cred store.Credential) string
```

- 迁移不做任何钥匙串读写——引用名原样保留，风险为零；
- 凭据草稿携带 `SecretRef` 并在保存时原样保留，编辑既有凭据不会丢引用；
- 删除凭据 / 删除账号时按解析出的引用名清理钥匙串（沿用现有 `deleteSecrets`）。

## 4. store 存储 API（store/store.go 新增）

```go
func (s *Store) Accounts() []Account                                  // 全局账号清单（只读）
func (s *Store) AccountByID(id string) (*Account, bool)               // 指针，同 ServerByID 约定
func (s *Store) AddAccount(acc Account) *Account                      // ID 为空时生成
func (s *Store) UpdateAccount(id string, fn func(*Account)) bool
func (s *Store) RemoveAccount(id string) bool                         // 同时清理所有项目里的引用
func (s *Store) AccountRefCount(id string) int                        // 被多少个项目引用（确认文案用）
func (s *Store) AddAccountRef(projectID, accountID string) bool       // 已引用时幂等
func (s *Store) RemoveAccountRef(projectID, accountID string) bool
func (s *Store) AccountRef(projectID, accountID string) (*ProjectAccount, bool) // 引用指针，就地编辑子目录
```

删除语义与 `RemoveServer` 对齐：`RemoveAccount` 删除账号本身并把每个项目引用列表中的
对应项一并删除。删除项目时引用随项目消失，账号保留在库里（可能变成未关联）。

## 5. 界面设计

### 5.1 模块与入口

- rail 新增第 3 个模块「账号」（人形图标，位于 服务器 与 设置 之间）；
  `moduleAccounts = "accounts"`；
- 路由：`pathAccounts = "/accounts"`、`accountRoute(id) = "/accounts/{id}"`、
  `accountNewRoute = "/accounts/new"`；`moduleOf` 按前缀 `/accounts` 归属；
- `defaultModulePath(accounts)`：有账号去第一个账号，没有去 `/accounts/new`；
- 页面标题：「账号管理」（详情时「账号管理 · 服务名」，新建时「新建账号」）。

### 5.2 全局页（新文件 ui/shell/accountlib.go）

结构与「服务器」模块一致：rail | 侧栏（列表）| 内容（详情/编辑）。

**侧栏（accountSidebar，sidebar.go）**

- 搜索框「搜索账号」：匹配 服务名 / 域名 / 凭据账号 / 凭据备注（大小写不敏感）；
- 列表行：第一行服务名，第二行域名（灰，空显示「未填域名」占位）；
- 底部「＋ 新建账号 ⌘N」；
- 空态：「还没有账号，点下方新建」；无匹配：「没有匹配的账号」。

**内容区（accountLibPage）**

- `/accounts/new` → 新建表单；`/accounts/{id}` → 详情或编辑态；ID 不存在 →
  「账号不存在或已被删除」提示（镜像 missingProject）；
- 详情：
  - 服务名（标题）、域名、「打开域名」动作；
  - 定义式清单：服务器（未指定灰字 / 已移除危险色 / 名称 · 目标）；
  - 「关联项目」块：每行 = 项目名 + 子目录输入框（monospace，绑定引用，改动即落盘）
    + 「移除引用」；块内「＋ 关联项目」展开候选面板（未被引用的项目按钮，点击即添加）；
    没有任何引用时灰字「未被任何项目引用」；全局没有任何项目时提示去项目模块添加；
  - 「凭据」块：与现状一致（账号、备注、复制账号、复制密码）；
  - 动作行：编辑 ⌘E、删除账号…（红）。
- 编辑/新建表单：服务名、域名、凭据编辑器、服务器下拉（首项「不指定」+ 全局服务器库
  全部服务器）；动作：保存 ⌘S、取消 Esc；编辑态含删除账号…（红）。
  —— 与项目页签共用同一份表单组件。

**删除账号**：`askConfirm` 确认，文案 = 「确定删除账号「X」吗？」+「它被 N 个项目引用，
这些引用会一并移除。」+「它的 M 条凭据密码会一并从钥匙串删除。」；确认后
`RemoveAccount` + 钥匙串清理 + 提示；若删除的正是当前路由指向的账号，Replace 回
`/accounts`。

### 5.3 项目「账号」页签改造（accountpage.go）

- 列表：本项目引用的账号（解析全局库）；账号已不存在（手改文件等）显示危险占位行，
  可「移除引用」；标题改为「本项目引用的账号」；
- 列表底部动作：「＋ 新建账号 ⌘N」（新建全局账号并自动引用本项目）、
  「引用已有账号」（展开候选面板：未被本项目引用的账号按钮，点击即添加引用）；
- 详情：服务名、域名、服务器、「子目录」（本项目引用上的输入框，改动即落盘）、凭据块；
  动作：编辑 ⌘E、移除引用（引用上有子目录时先确认，镜像服务器页
  `askRemoveRemoteRef`；2026-10-13 起按钮文案不带省略号）、打开域名；**不再有「删除账号」**；
- 编辑/新建表单：服务名、域名、凭据、服务器（全局库）——与全局页共用；
  保存时：更新/新增全局账号；新建时补一条本项目引用（保留原引用与子目录）。
- 快捷键不变：⌘N 新建、⌘E 编辑、⌘S 保存、Esc 取消。

## 6. 快捷键

- 全局：**⌘⇧A** 进入「账号管理」（`appShortcuts` 里无条件注册；已在账号模块时不
  重复入栈，与 ⌘, 打开设置同构）；
- 全局页内：⌘N 新建、⌘E 编辑、⌘S 保存、Esc 取消（与项目账号页一致，`libShortcuts`）。

## 7. 错误处理与边界

- 服务器被删除：账号 `ServerID` 悬空 → 详情危险色「已移除的服务器」，编辑表单重置为
  「不指定」，保存即清掉（沿用现状逻辑）；
- 账号被删除：所有项目引用同步清理，`AccountRefCount` 用于确认文案；
- 项目被删除：引用随项目消失，账号保留（未关联态）；
- 保存失败（落盘错误）：沿用现有 persist 提示路径，不回滚字段；
- 钥匙串失败：只提示不阻断（沿用 `writeSecrets` / `deleteSecrets`）。

## 8. 测试计划

**store（store_test.go）**

1. v1 → v2 迁移：两个项目、含子目录、含旧单账号字段与凭据的旧 JSON，装载后
   全局库内容正确、引用与子目录正确、`SecretRef` 为旧引用名、`Version = 2`，再次
   保存后 JSON 为新结构；
2. `RemoveAccount` 清理所有项目引用；`AccountRefCount` 计数正确；
3. `AddAccountRef` / `RemoveAccountRef` / `SetAccountRefDir` 幂等与边界。

**ui/shell**

4. accountlib_test.go（新）：rail 入口点击、⌘⇧A、空态落地 `/accounts/new`、
   列表与搜索、新建校验与落库、编辑（含迁移凭据 SecretRef 保真）、删除（确认文案含
   引用数与钥匙串清理、引用被清、钥匙串 delete 调用）、关联项目（添加/移除/子目录
   即时落盘）、服务器下拉含未被任何项目引用的服务器；
5. accountpage_test.go（改造）：既有用例改写为「全局库 + 引用」形态；新增
   「引用已有账号」「移除引用（含确认条件）」「⌘N 新建并自动引用本项目」
   「无删除账号入口」；
6. secrets：`credentialSecretRef` 新旧两种格式。

**验证流程**：gofmt → go vet → go test ./... → -race → 交叉编译（linux/windows/darwin）
→ headless 导图目视抽查（rail 四项、全局页列表/详情/表单、项目页签）。

## 9. 非目标（YAGNI）

- 不给账号增加标签 / 公司 / 备注等新字段（模型保持 v1 字段集合）；
- 不做账号导入导出、密码生成器、修改历史；
- 不做「账号 → 项目」的跳转按钮（详情里已能看到关联项目列表）；
- 不迁移钥匙串引用名（保留 SecretRef 机制即可，避免动真实钥匙串数据）。

## 10. 涉及文件

| 文件 | 改动 |
|---|---|
| store/model.go | 新增 `ProjectAccount`、`Credential.SecretRef`、`Document.Accounts`、`Version = 2`；`Account` 去掉项目字段、`Project.Accounts` 换类型 |
| store/store.go | v1 影子解码与迁移、账号库 CRUD 与引用 API |
| ui/shell/rail.go | `moduleAccounts`、人形图标、`navModules`、`moduleOf`、`defaultModulePath` |
| ui/shell/shell.go | `pathAccounts`/`accountRoute`/`accountNewRoute` 常量、App 增加全局页状态 |
| ui/shell/accountlib.go（新） | 全局页：详情、表单、关联项目管理、快捷键、删除 |
| ui/shell/sidebar.go | `accountSidebar` 分派与实现 |
| ui/shell/accountpage.go | 项目页签引用化改造；表单抽成共用组件 |
| ui/shell/secrets.go | `credentialSecretRef` 新签名 |
| ui/shell/pages.go | 路由分支 + `appShortcuts` 挂载 |
| ui/shell/shortcuts.go | ⌘⇧A |
| ui/shell/*_test.go | 见 §8 |

## 11. 实现记录（与设计的出入）

- **store API**：`SetAccountRefDir` 改为 `AccountRef` 返回引用指针（与 `ServerByID` 同约定），
  子目录输入框直接绑定引用、改动即落盘——与服务器页「项目远端目录」同一做法。
- **详情里的失效引用**：账号已不存在（手改文件等）时，项目页签详情给出「移除引用」入口，
  不必先回到列表。
- **布局微调**：详情里「＋ 关联项目」包在 Row 里保持自然宽度（Column 会把按钮拉成整宽）；
  项目页签「子目录」提示缩为「相对项目根，留空为项目根」（窄面板里不再被裁切）；
  凭据备注列宽 220 → 180，让窄详情面板里的复制按钮不再贴边。
- **测试约定**：框架在「导航切换/输入后的首帧」布局仍在收敛，同一毫秒内的点击可能因按下与
  松开之间元素位移而丢失（真实用户无感）。账号管理页的用例因此先 `Push` 路由再建测试器
  （与服务器页测试同一约定），输入后的保存用 ⌘S。

## 12. 列表右键菜单与置顶（追加）

### 12.1 右键菜单

账号管理列表的每一项挂 `Element.ContextMenu`（框架的上下文菜单）：

| 菜单项 | 快捷键 | 行为 |
|---|---|---|
| 打开域名 | ⌘⇧O | 在浏览器打开（无域名时禁用） |
| 复制域名 | ⌘⇧C | 写入剪贴板并提示（无域名时禁用） |
| 编辑 | ⌘E | 切到该账号并进入编辑态（右键的未必是当前选中项） |
| 置顶 / 取消置顶 | ⌘P | 切换置顶并提示 |
| 删除账号 | ⌘⌫ | 走原有二次确认（文案含被引用数与钥匙串清理） |

快捷键用 `MenuItem.Shortcut(mods, key)` 显示在菜单项右侧（加速键字符串按框架约定生成，
平台层解析为 ⌘ 系键位），同一组键在账号管理页由 `libShortcuts` 注册、作用于当前选中账号；
编辑态优先（除 ⌘S 保存 / Esc 取消外都忽略）。

### 12.2 置顶

- `Account.PinnedAt time.Time`（`omitzero`，零值未置顶）；store 提供
  `PinAccount` / `UnpinAccount`。
- 列表顺序：置顶的在前（最近置顶的在前），其余保持库内顺序（稳定排序，相对次序不变）；
  搜索过滤后同样按该顺序。
- 模块落地页（rail 点击、⌘⇧A 无记忆时）取该顺序的第一个账号。
- 项目页签的引用顺序不受置顶影响（置顶只作用于全局库列表）。

### 12.3 测试

- store：`TestAccountPinRoundTrip`（落盘 / 恢复 / 取消后不写出 pinnedAt 键）。
- ui/shell：`TestAccountLibMenu`（菜单条目、打开域名、复制域名、置顶 / 取消置顶与顺序、
  删除与落地页）、`TestAccountLibMenuEdit`、`TestAccountLibListShortcuts`（⌘P / ⌘⇧O /
  ⌘⇧C / ⌘⌫）、`TestAccountLibPinnedFirst`（排序与落地页）。

## 13. 复制为新账号（2026-10-13 追加）

把列表里某个账号复制为新账号，入口与快捷键：

| 入口 | 行为 |
|---|---|
| 右键菜单「复制为新账号 ⌘D」（「编辑」之后） | 预填「新建账号」表单 |
| 账号管理页 ⌘D（选中账号且不在编辑态时） | 同上 |

- **落地方式**：不立即建账号，而是把被复制账号的字段装进一份新草稿并
  `Push(/accounts/new)`，打开「新建账号」表单；⌘S 保存才落库，Esc 取消则
  什么都不发生——与新建账号同一语义，不留下用户没确认的副本。
- **复制内容**：服务名（保持原名，可在表单里改）、域名、关联服务器、
  凭据的登录账号与一句话备注。置顶状态与项目引用不复制（新账号默认未置顶、
  不被任何项目引用）。
- **凭据 ID 全部新生成、不复制密码**：草稿里 `Password` 留空，`SecretRef`
  清空（迁移数据的旧引用名属于原账号，带过来会共用原钥匙串条目）；
  保存后每条凭据可各自设置密码，删除任一方不影响另一方。
- **实现**：`App.duplicateAccount(id)` 只登记来源（`accountLib.duplicateFrom`）并跳
  `/accounts/new`，该页的新建分支经 `takeDuplicateDraft` → `duplicateDraft` 生成
  预填草稿（`ID` 与凭据 `ID` 全部换新）。不直接在快捷键处理里落草稿：快捷键是在
  页面构建中途触发的，本帧随后「切到别的账号丢弃过期草稿」的清理会把这份新 ID
  的草稿误删（右键菜单路径虽无此问题，两条入口共用同一条实现以免分叉）。

### 13.1 测试（accountlib_test.go）

- 菜单含「复制为新账号」且顺序正确（编辑之后、分隔线之前）；
- 右键复制：路由到 `/accounts/new`、表单预填（服务名 / 域名 / 凭据账号与备注）、
  库里账号数不变；
- 保存后落库：账号 ID 与凭据 ID 全新、服务名不变、置顶不复制、
  钥匙串没有新增条目（密码不带）；
- ⌘D 等效；编辑态下 ⌘D 忽略；
- 复制后 Esc 取消：草稿丢弃、库里不新增账号。

## 14. 账号列表拖拽排序与置顶底色（2026-10-13 追加）

### 14.1 排序模型：分区拖拽（已确认）

- 列表分「置顶区」「普通区」两段：置顶的在前，段内顺序 = 库内顺序（即用户拖拽维护的
  手工顺序）；不再按置顶时间排序——「最近置顶的在前」改由**置顶动作把账号移到库首**体现。
- 拖拽：按住卡片移动（框架阈值 4 DIP 起拖，拖拽不算点击），落到另一张卡片上 =
  占据它的位置（其余顺移）；落到列表空白 = 移到本段末尾；跨段拖拽无效。
- 搜索过滤（搜索词非空）时禁用拖拽：过滤视图里的顺序无明确语义。
- 落盘：拖拽结束把新的显示顺序写回账号库并持久化，重开保持。
- 置顶动作：`PinAccount` 同时把账号移到库首（= 显示上置顶区最前）；`UnpinAccount`
  只清标记、位置不动（显示上落到普通区最前）。

### 14.2 置顶底色（已确认：强调色淡底）

- 置顶卡片用主题强调色约 8% 透明度铺底；**未选中时**才铺（选中态用框架的实色高亮，
  两种底色不叠加，避免打架）。
- 搜索结果里的置顶项同样显示底色。

### 14.3 交互细节

- 落点提示由拖拽副本本身承担：框架的副本（半透明、跟随指针）画在所有元素之上，
  目标卡片会被它盖住，额外的描边/指示条看不见（实现时验证过），因此不画。
- Esc 取消拖拽（框架自带）；拖到无效位置（跨段 / 自己）等于原位不动。
- 不做：跨段拖拽切换置顶（置顶 / 取消置顶仍走菜单 ⌘P）、拖拽后的 toast、
  项目页签账号列表的拖拽（仍按引用顺序）。

### 14.4 实现

- **store**：`SetAccountOrder(ids []string) bool`（按给定 ID 序列重排，集合不一致时
  拒绝且不改动）；`PinAccount` 在设置 `PinnedAt` 之外把账号移到库首。
- **ui/shell/sidebar.go**：卡片 `.Drag(acc.ID)` + `ui.Drop[string]`；列表容器 Drop =
  移到本段末尾；顺序计算抽成纯函数（`accountMoveOrder` / `accountMoveToSectionEnd`，
  可单测）；底色抽 `accountCardBackground(pinned, chosen)`。
- 置顶区的图标 / 分组标题不做：只靠底色与位置区分。

### 14.5 测试

- **store**：`SetAccountOrder`（重排落盘、集合不一致拒绝、索引越界拒绝）；
  `PinAccount` 移到库首（其余账号相对顺序不变）。
- **ui/shell**：拖拽换位（顺序更新 + 落盘）、跨段拖拽无效、拖到空白移到段末、
  搜索态禁用拖拽、`accountCardBackground` 的三种组合、置顶动作后位置在最前。