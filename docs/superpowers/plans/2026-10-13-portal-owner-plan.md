# Portal 归属（数字资产所属）实现计划

日期：2026-10-13
对应设计：[2026-10-13-portal-owner-design.md](../specs/2026-10-13-portal-owner-design.md)

## 步骤

1. **store/model.go**：`Settings.Owners []string`；`Project.Owner string`。
2. **store/store.go**：`Owners` / `AddOwner` / `RemoveOwner` / `OwnerUsage`。
3. **store/store_test.go**：清单增删与去重、`OwnerUsage`、`Project.Owner` 保存往返。
4. **ui/shell/settingspage.go**：「归属」分区——说明、chip 列表（× 移除、被引用时确认）、
   输入框回车添加；App 增加 `ownerDraft`。
5. **ui/shell/overview.go**：概览页「所属」Field + Combobox（未指定 + 清单 + 当前值），
   选择即 `Update` + `persist`。
6. **ui/shell/serverpage.go**：所属公司 TextInput → Combobox（未填 + 清单 + 当前值）。
7. **ui/shell/sidebar.go**：`projectTag` → `projectOwner`、`untagged` → `unowned`
   （「未归属」）；`matchesQuery` 加 Tags / Owner；分组与拖拽逻辑随「组」定义自动沿用。
8. **测试（ui/shell）**：设置页清单维护、项目所属落盘、服务器所属公司选择、
   侧栏按归属分组与搜索、拖拽组=归属；既有用例适配。
9. **全量验证**：gofmt → vet → 测试 → race → 交叉编译 → headless 导图抽查
   （设置页清单、概览页所属、侧栏按归属分组）。

## 决策备忘

- 服务器表单改选择；旧值不在清单时并入选项（不丢数据）。
- 删除清单条目不清洗项目 / 服务器上的值。
- 项目字段 `Owner`、服务器保留 `Company`。