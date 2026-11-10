# Portal 项目管理：置顶、右键菜单与组内排序实现计划

日期：2026-10-13
对应设计：[2026-10-13-portal-project-pin-menu-order-design.md](../specs/2026-10-13-portal-project-pin-menu-order-design.md)

## 步骤

1. **store/model.go**：`Project.PinnedAt time.Time`（`pinnedAt,omitzero`）。
2. **store/store.go**：`PinProject`（记时间 + 移到库首）/ `UnpinProject` /
   `SetProjectOrder`（集合不一致拒绝、不改动）；`ByID` 注释补失效时机。
3. **store/store_test.go**：置顶移到库首并落盘、取消置顶、`SetProjectOrder`
   合法重排与三类拒绝。
4. **ui/shell/sidebar.go**：
   - `accountCardBackground` → `pinnedCardBackground`（账号用例同步）；
   - `projectGroups`：置顶区（置顶按库内顺序在最前，从标签组摘出）；搜索态平铺里
     置顶排最前；
   - `sidebarItem`：置顶底色；`projectCardDrag`（Drag/Drop，搜索态不挂）；
     `projectMenu`（在访达中显示 ⌘⇧F / 在终端中打开 ⌘⇧T / 用编辑器打开 ⌘⇧E /
     复制路径 ⌘⇧C / 置顶切换 ⌘P / 从清单中移除 ⌘⌫）；
   - 纯函数 `projectMoveOrder`（同组、同段才生效）与 `projectIDs`；
     `App.moveProjectTo` / `applyProjectOrder`。
5. **ui/shell/shortcuts.go**：`projectShortcuts(c, p)`（⌘P / ⌘⇧C / ⌘⇧F / ⌘⇧T /
   ⌘⇧E / ⌘⌫）；**pages.go** 与 `pageShortcuts` 并列调用。
6. **ui/shell 测试**：菜单条目与各动作、快捷键、拖拽（组内换位/落盘、跨组无效、
   跨段无效、搜索禁用）、置顶区渲染与底色、`projectMoveOrder` 边界；
   既有分组用例适配。
7. **全量验证**：gofmt → vet → 测试 → race → 交叉编译 → headless 导图抽查
   （置顶区底色与顺序、菜单项）。

## 决策备忘

- 置顶把项目移到库首（最近置顶在前）；取消置顶位置不动（回原组）。
- 拖拽只改库内顺序：落盘写回「显示顺序」的规范形态（置顶在前、其余按组序）。
- 拖到空白不生效（项目的段是标签组，组末有卡片落点）。
- 打开三件套复用 `openIn`，菜单只做入口，不复制实现。