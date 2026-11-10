# Portal 账号管理（独立账号库）实现计划

日期：2026-10-12
对应设计：[2026-10-12-portal-account-library-design.md](../specs/2026-10-12-portal-account-library-design.md)

## 步骤

1. **store/model.go**：`Version = 2`；新增 `ProjectAccount{AccountID, Dir}`；
   `Credential.SecretRef`；`Document.Accounts`；`Account` 去掉 `Account`（旧单账号）与
   `Dir`（子目录）字段；`Project.Accounts` 类型改为 `[]ProjectAccount`。
2. **store/store.go**：v1 影子结构（`legacyDocV1` / `legacyAccountV1`）双解码；
   `migrateToV2`（旧单账号→凭据、写 `SecretRef`、账号提升、项目引用重建、版本号）；
   `applyDefaults` 挂接；账号库 API：`Accounts` / `AccountByID` / `AddAccount` /
   `UpdateAccount` / `RemoveAccount`（连带清理引用）/ `AccountRefCount` /
   `AddAccountRef` / `RemoveAccountRef` / `SetAccountRefDir`。
3. **store/store_test.go**：v1 迁移（旧 JSON fixture：两项目、子目录、旧单账号字段与
   凭据）、保存往返、删除清理引用、引用 API 边界。
4. **ui/shell/secrets.go**：`credentialSecretRef(cred store.Credential)` 新签名
   （`SecretRef` 优先，否则 `account:<id>`）；调用点同步（accountpage.go 与测试）。
5. **ui/shell/rail.go**：`moduleAccounts`、人形图标、`navModules` 插入「账号」、
   `moduleOf` 前缀分支、`defaultModulePath` 分支；**shell.go**：`pathAccounts` /
   `accountRoute` / `accountNewRoute` 常量、App 增加全局页状态字段。
6. **ui/shell/sidebar.go**：`sidebar` 分派 + `accountSidebar`（搜索、两行列表、
   「＋ 新建账号 ⌘N」、空态）。
7. **ui/shell/accountlib.go（新增）**：全局页——`accountLibPage` 路由分派、
   详情（定义式清单、关联项目块含子目录 inline 输入与候选面板、凭据块、动作行）、
   共用编辑表单、`libShortcuts`（⌘N/⌘E/⌘S/Esc）、删除确认与清理（含 `AccountRefCount`
   文案）、`credentialSecretRef` 调用。
8. **ui/shell/accountpage.go 改造**：列表/详情/编辑全部改为「引用解析全局库」形态；
   账号表单抽成共用组件（服务名/域名/凭据/服务器，两个入口）；「＋ 新建账号」自动
   引用本项目；「引用已有账号」候选面板；「移除引用」（有子目录时先确认；
   2026-10-13 修订：按钮不再带省略号）；
   去掉「删除账号」；子目录改为详情内 inline 输入（改动即落盘）。
9. **ui/shell/pages.go / shortcuts.go**：`/accounts*` 路由分支；
   `appShortcuts` 加 ⌘⇧A（已在账号模块时不重复入栈）。
10. **测试更新（ui/shell）**：accountpage_test 改造为引用形态 + 新动作用例；
    accountlib_test 新增（入口、⌘⇧A、空态、列表搜索、新建、编辑、删除确认与清理、
    关联项目、服务器下拉含未被项目引用的服务器）；相关快捷键/rail 既有测试适配。
11. **全量验证**：gofmt → go vet → go test ./... → -race → 交叉编译
    （linux/windows/darwin）→ headless 导图目视抽查（rail 四项、全局页列表/详情/表单、
    项目账号页签）。
12. **文档回写**：若实现与设计有出入，同步更新设计文档；完成后汇报并等待提交指令
    （当前工作区已有三批未提交改动）。

## 决策备忘

- **钥匙串零搬运**：迁移只把旧引用名写进 `Credential.SecretRef`，不做任何 keychain
  读写；新凭据用 `account:<凭据ID>`。
- **删除只在全局页**：项目页签是「移除引用」（引用有子目录时先确认），删除账号
  （红，含被引用数与钥匙串说明）只出现在账号管理页。
- **引用与子目录即时生效**：关联项目/子目录绑定引用指针、`Changed()` 即 persist，
  与服务器页「项目远端目录」一致；不塞进表单草稿。
- **表单共用**：服务名/域名/凭据/服务器为一份组件；全局页与项目页签各自提供保存
  回调（项目页新建时补引用）。
- **命名**：rail 标签「账号」（与其他两字标签一致），页面标题「账号管理」。
- **不做**：账号新字段（标签/公司/备注）、导入导出、密码生成、跨页跳转按钮；
  全局页复用模块侧栏，不引入新的 Split 与设置项。

## 修订 2（2026-10-13）：复制为新账号

设计见设计文档 §13（已确认：预填新建表单 / 不带密码 / 保持原名 / 菜单 + ⌘D）。

1. **ui/shell/accountlib.go**：`duplicateAccount(id)`——登记来源
   （`accountLib.duplicateFrom`）并 `Push(accountNewRoute)`；新建分支经
   `takeDuplicateDraft` / `duplicateDraft` 接成预填草稿（ID 与凭据 ID 全部换新、
   `Password` 留空、`SecretRef` 清空、服务器经 `resolveAccountServer` 解析）。
   不在快捷键处理里直接落草稿：快捷键在页面构建中途触发，本帧随后的
   「切到别的账号丢弃过期草稿」会把新 ID 的草稿误删。
   `libShortcuts` 加 ⌘D（`d == nil && selected` 条件）；`accountMenu` 在「编辑」后
   插入「复制为新账号 ⌘D」。
2. **ui/shell/accountlib_test.go**：菜单条目与顺序（既有用例适配 + 新增）；
   右键复制（预填 / 不入库）；保存落库（新 ID、新凭据 ID、置顶不复制、
   密码不写钥匙串）；⌘D；编辑态忽略。
3. **全量验证**：gofmt → vet → 测试 → race → 交叉编译 → headless 导图抽查
   （复制后表单预填、菜单项）。

## 修订 3（2026-10-13）：账号列表拖拽排序与置顶底色

设计见设计文档 §14（已确认：分区拖拽 / 强调色淡底）。

1. **store/store.go**：`SetAccountOrder(ids []string) bool`（集合不一致或含未知 ID 时
   拒绝、不改动）；`PinAccount` 附加「移到库首」（其余账号相对顺序不变）；
   显示顺序不再依赖 `PinnedAt` 排序。
2. **ui/shell/sidebar.go**：`accountsInListOrder` 改为「置顶稳定过滤 + 段内保持库内
   顺序」；卡片 `.Drag(acc.ID)` / `ui.Drop[string]`（搜索态不挂）；列表容器
   Drop = 移到本段末尾；顺序计算纯函数 `accountMoveOrder` /
   `accountMoveToSectionEnd`；置顶底色 `accountCardBackground(pinned, chosen)`
   （未选中才铺强调色淡底）。落点提示不额外画（拖拽副本盖住目标卡片，见设计 §14.3）。
3. **测试**：store 两则；ui/shell 拖拽换位与落盘、跨段无效、拖空白到段末、
   搜索态禁用、底色组合、置顶后位置。
4. **全量验证**：gofmt → vet → 测试 → race → 交叉编译 → headless 导图抽查
   （置顶底色、置顶后顺序）。