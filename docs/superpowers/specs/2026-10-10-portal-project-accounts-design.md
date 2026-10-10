# Portal 项目「账号」页签设计：服务账号的域名、登录信息与指向

日期：2026-10-10
状态：已实现（待目视验收）
上游：[2026-10-09-portal-phase5a-servers-design.md](2026-10-09-portal-phase5a-servers-design.md)、
[2026-10-09-portal-server-credentials-design.md](2026-10-09-portal-server-credentials-design.md)

## 1. 背景与目标

项目下的服务（前台、后台、宝塔……）各有自己的**域名、登录账号、密码**，以及它**跑在哪台服务器、哪个子目录**。
这些信息现在散在备注里，密码放在备注里更是明文落盘。本期在项目页新增「账号」页签，集中维护：

- 域名 / 登录账号（明文字段）
- 密码（存 macOS 钥匙串，portal.json 不落盘）
- 指向的项目引用服务器（monorepo 时再指向项目内子目录）

**非目标**：域名健康检查、密码强度校验、自动填充登录、拖动排序、一键跳转到服务器页签执行命令、
跨项目共享账号、`core` 层任何改动。

## 2. 数据模型（store）

`Project` 增字段（新增可空字段，`Version` 不变，旧文件读入为 nil 按空处理）：

```go
// Accounts 是这个项目下登记的服务账号，按用户维护的顺序保存。
Accounts []Account `json:"accounts,omitempty"`
```

```go
// Account 是项目下一项服务的账号登记：域名、登录账号、密码（在钥匙串里），
// 以及它指向的项目引用服务器与代码子目录。
type Account struct {
    // ID 是稳定标识（NewID 生成）；钥匙串引用名与它绑定，一经保存不再变化。
    ID string `json:"id"`
    // Name 是服务名，如「前台」「宝塔」；必填。
    Name string `json:"name"`
    // URL 是域名或地址（可含协议），可为空。
    URL string `json:"url,omitempty"`
    // Account 是登录账号，可为空。
    Account string `json:"account,omitempty"`
    // ServerID 指向本项目引用的服务器（Project.Servers 里的 ServerID），可为空（未指定）。
    ServerID string `json:"serverId,omitempty"`
    // Dir 是服务代码的相对目录（monorepo 子目录，相对项目根）；空表示项目根。
    Dir string `json:"dir,omitempty"`
}
```

`Settings` 增 `AccountPaneWidth`（账号页列表宽度，可拖拽，退出时写回；0 用默认值 240），
沿用 Git / 任务 / 文档 / 服务器四页的既有做法。

**不变**：账号只增删改 `Project.Accounts`，不新增 store 方法（CRUD 走 `s.Update(pid, fn)`，与任务一致）。

## 3. 密码与钥匙串

- 引用名：`project:<项目ID>:account:<账号ID>`（新增 `accountSecretRef`，与 `server:` 前缀并列）
- 提示名：`「前台」的密码`（服务名留空时用「账号」）
- 语义与服务器密码完全一致：**只存内存草稿，随「保存」写入**；「复制」从钥匙串读取（可能弹系统授权框，走后台）；
  「清除」删除钥匙串项；**删除账号**时在同一动作里清理对应钥匙串项（失败只提示，不阻断删除）
- 新建（尚未落盘）时「复制 / 清除」禁用：钥匙串项要等首次保存后才存在
- 密码写入失败（钥匙串不可用或报错）时：账号字段照常保存，提示可读原因与「请重新编辑并保存密码」

## 4. 界面结构与交互

页签注册：加在「服务器」之后（`tabNames` / `tabLabels` 末尾追加 `accounts` / `账号`），
路由 `/p/{id}/accounts`；`docTabIndex` 与其余下标不变。

```
本项目登记的账号                     前台
 ▸ 前台                             域名      https://admin.example.com
   https://admin.example.com        登录账号  admin
 ▸ 宝塔                             服务器    生产 web 1 · deploy@10.0.0.8:22
   未填域名（灰字）                  子目录    apps/admin（空时灰字「项目根」）
 ＋ 新建账号                        密码      保存在 macOS 钥匙串
                                    ─────────────────────────────
                                    [打开域名] [复制账号] [复制密码] [编辑]
```

### 4.1 左列列表

- 行：服务名（单行）+ 第二行域名（空时灰字「未填域名」）
- 点选查看详情，双击不做动作（与任务页「双击即运行」不同：账号没有可运行的东西）
- 底部 `[＋ 新建账号]`；空态提示「还没有登记账号，点「＋ 新建账号」添加」

### 4.2 右侧：详情态（选中且不在编辑）

- 定义式清单：域名 / 登录账号 / 服务器 / 子目录 / 密码说明；缺项显示灰字占位（「未填域名」「未填账号」「未指定」「项目根」）
- 服务器值：`名称 · 目标文本`（复用 `remoteTargetText`）；指向已移除的服务器时显示危险色「已移除的服务器」
- 动作行：`[打开域名] [复制账号] [复制密码] [编辑]`
  - 域名空 → 打开域名禁用；账号空 → 复制账号禁用；钥匙串不可用 → 复制密码禁用
  - 域名打开前做与面板一致的归一化（无协议时补 `http://`；`normalizePanelURL` 更名 `normalizeAddr` 复用）
- 没有选中任何账号时给出引导文案

### 4.3 右侧：编辑态（新建 / 编辑）

- 标题「新建账号」/「编辑账号」；字段与草稿一一对应：

| 字段 | 控件 | 规则 |
|------|------|------|
| 服务名 | 单行输入 | 必填；占位符「如「前台」「宝塔」」 |
| 域名 | 单行输入（等宽） | 可空；占位符「如 https://admin.example.com」 |
| 登录账号 | 单行输入 | 可空 |
| 密码 | 复用 `passwordRow` | 掩码输入 + 复制 / 清除；可用性规则见 §3 |
| 服务器 | `ui.Select` | 选项 =「不指定」+ 本项目已引用的服务器；项目没有引用时整行换成提示 + `[去「服务器」页签]` |
| 子目录 | 单行输入（等宽） | 可空（= 项目根）；占位符「monorepo 子目录，相对项目根，留空为项目根」 |

- 服务器下拉按显示名绑定（与面板类型下拉同一套「显示名 ↔ 代码」做法）：选项显示名 → ServerID，
  同名服务器取先出现的匹配；已移除的引用不进选项，草稿仍指向它时在字段下给一行小字提示
  「原服务器已移除，保存前请重新选择」
- 动作行：`[保存]`（主按钮）`[删除]`（危险色，仅编辑已有账号）`[取消]`
- 保存：TrimSpace 后服务名为空 → 拒绝并提示「服务名不能为空」；否则写回 `Project.Accounts`（新建即追加）
  并落盘、退出编辑态回到详情；密码随后台写入钥匙串
- 删除：**直接生效，无二次确认**（与任务删除一致），并清理钥匙串项；提示「已删除账号：X」
- 取消：丢弃草稿（含密码），不改已存数据、不写钥匙串

## 5. 状态

```go
// accountState 是一个项目在「账号」页签的状态。
type accountState struct {
    selected string        // 当前选中的账号 ID
    edit     *accountDraft // 编辑态草稿；nil 表示非编辑（详情态）
    list     ui.ListState  // 账号列表
    listRow  int           // 列表选中行（每帧由 selected 推出）
}
```

- `accountDraft` 含版本：ID / Name / URL / Account / ServerID / ServerLabel（下拉绑定用）/ Dir / Password
- App 增 `accountStates map[string]*accountState` 与 `accountPaneW`（Flush 时写回设置）
- 首次进入页签自动选中第一个账号（与任务页、服务器页一致）

## 6. 错误处理与降级

| 场景 | 行为 |
|------|------|
| 服务名为空 | 保存被拒绝，提示「服务名不能为空」 |
| 项目没有引用任何服务器 | 服务器行显示提示「本项目还没有引用服务器」+ `[去「服务器」页签]`（`router.Push` 到 servers 页签） |
| 账号指向的服务器已被移除 | 详情显示危险色「已移除的服务器」；编辑时下拉回落为「不指定」+ 小字提示 |
| 复制密码但钥匙串里没有 | 沿用现有提示「钥匙串里没有<名字>的密码，先在表单里保存一次」 |
| 钥匙串平台不支持 | 密码输入与复制 / 清除禁用（沿用 `passwordRow` 的能力） |
| 写入钥匙串失败 | 账号字段已保存；提示失败原因，密码需重新编辑保存 |
| 删除账号时钥匙串清理失败 | 提示失败原因，账号照常删除 |

## 7. 复用与既有约定

- 复用：`ui.Split` 两栏 + 宽度写回、`ui.List`、`ui.Form`/`ui.Field`、`passwordRow`、
  `copySecret` / `clearSecret` / `deleteSecrets`、`openIn(core.KindURL, …)`、`normalizeAddr`、`remoteTargetText`
- `saveSecrets` 抽出通用版 `writeSecrets(writes, okMsg)`（保存服务器走它，保存账号复用）
- 注释与界面文案中文；新控件沿用既有命名与可用性规则

## 8. 测试策略

| 层 | 覆盖 |
|----|------|
| `store` | `Accounts` 存取往返（含 ServerID / Dir）；空字段不落盘（omitempty）；`AccountPaneWidth` 写回 |
| `ui/shell` | 页签进入与空态；新建 → 保存 → 列表出现 / 落盘 / 选中；服务名为空被拒；修改已有账号；取消丢弃草稿；删除账号 |
| `ui/shell`（密码） | 保存后钥匙串写入（`fakeSecrets.sets` 含 `project:<pid>:account:<aid>`）；复制密码进剪贴板；钥匙串没有时可读提示；删除账号后 `fakeSecrets.deletes` 含该引用 |
| `ui/shell`（动作） | 打开域名（`fakeOpener` 记录，无协议补 `http://`；空域名禁用）；复制账号进剪贴板（空账号禁用） |
| `ui/shell`（服务器） | 下拉只列本项目引用；选择后 ServerID 落盘；无引用时显示提示与跳转按钮 |
| `ui/shell`（子目录） | monorepo 子目录落盘并在详情展示；留空显示「项目根」 |
| 不新增 | `core` 测试（无改动） |

## 9. 验收标准

1. 项目页出现「账号」页签；进入后左列账号列表、右侧详情，未选中时给出引导
2. 新建账号可填服务名 / 域名 / 登录账号 / 密码 / 服务器 / 子目录；保存后列表出现、重启仍在
3. 服务器字段只列出本项目引用的服务器；项目没有引用时给出提示与前往「服务器」页签的入口
4. 密码保存后可在详情「复制密码」进剪贴板；`portal.json` 中看不到密码明文
5. 删除账号后，钥匙串里的对应项被清理
6. 「打开域名」「复制账号」在对应字段为空时禁用；域名无协议时补 `http://` 后打开
7. 服务名为空保存被拒并提示；「取消」丢弃草稿
8. `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、交叉编译通过

## 10. 实现顺序（供实现计划展开）

1. store：`Account` 模型 + `Project.Accounts` + `Settings.AccountPaneWidth` + 测试
2. 界面骨架：`accountpage.go`（列表 + 详情 + 表单）、`accountState`、页签注册、基础测试
3. 密码与动作：密码行复用、复制 / 清除、打开域名、删除清理钥匙串 + 测试
4. 收尾：全量验证、截图自检、目视验收