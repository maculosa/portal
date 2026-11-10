# 服务器列表卡片化 实现计划

依据：[2026-10-10-portal-server-list-card-status-design.md](../specs/2026-10-10-portal-server-list-card-status-design.md)

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交（中文提交信息）
- 只动服务器模块；不改路由、不升 `Version`、不动项目页签
- 界面与注释用中文；每步 `gofmt -w`；新布局先截图自检再落断言

## 步骤 1：store 状态字段

文件：`store/model.go`、`store/store_test.go`

- `Server` 追加 `Status string \`json:"status,omitempty"\``，注释写明「稳定代码，空表示运行中」
- 新增状态代码常量：`ServerStatusRunning/Maintenance/Stopped/Retired`
- 测试：状态随 Save/Load 恢复；全空时不写出 `status` 键（并入已有的空值用例）
- 验证：`go test ./store`

## 步骤 2：服务器页的状态与厂商选择

文件：`ui/shell/servermeta.go`、`ui/shell/serverpage.go`、`ui/shell/serverpage_test.go`

- `servermeta.go`：`serverStatusNames` / `serverStatusCodes` 两张一一对应的表 + `serverStatusName(code)` / `serverStatusCode(name)` / `serverStatusColor(t, code)`（颜色给步骤 3 的卡片复用）
- `serverDraft` 追加 `Status string`（存显示名）；`serverDraftFor` 装载（代码 → 显示名，未知回落「运行中」）
- 「归属」分区第一行加 `ui.Field(c, "状态", ...)` + `ui.Select(c, &d.Status, serverStatusNames)`
- 云厂商：`ui.Autocomplete` → `ui.Combobox(c, &d.Vendor, cloudVendors)`（不设输入框自己的 Label，无障碍名由字段标签给出）
- `saveServer`：`d.Status` 转代码后落盘（新建与更新两条路径）
- `serverDraftDirty`：比较状态（显示名转代码后与已存比较）
- 测试：状态下拉渲染与选择落盘、取消丢弃、未保存指示被状态触发、云厂商从下拉选择后落盘
- 验证：`go test ./ui/shell`

## 步骤 3：侧栏按公司分组 + 两行卡片

文件：`ui/shell/sidebar.go`、`ui/shell/rail_test.go`

- `serverGroups()`：搜索词为空时按 `Company` 分组（公司名排序，「未填公司」固定最后）；有搜索词时平铺为一组「搜索结果」——与 `projectGroups` 同一做法
- `serverSidebar` 渲染分组（`ui.SidebarSection`）
- `serverSidebarItem` 改为两行卡片：`ui.SidebarItem(route, nil, 名称)` 之后 `item.Column()`（第一行是框架生成的名称 Text，需要横向拉伸：`AlignItems(ui.Stretch)`、`GapY(2)`、稍大的内边距），第二行追加一个 `Row`：IP（灰 11px，为空则跳过）+ 状态（小圆点 `●` + 显示名，`serverStatusColor` 着色）
- 键盘导航 / 选中高亮 / 首字母跳转仍由 `ui.SidebarItem` 提供（名称仍是 label）
- 测试：按公司分组（含「未填公司」在后）、搜索时平铺「搜索结果」、卡片两行内容、IP 为空时只显示状态、点入与选中不变
- 验证：`go test ./ui/shell`；截图自检卡片观感（亮 / 暗色）

## 步骤 4：收尾

- 全量搜索旧断言（服务器列表的单项 IP 断言）确认跟随
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 截图自检后删除临时测试；提交并请用户按设计 §9 目视验收

## 风险与回退

- `ui.SidebarItem` 的布局从行改为列（`item.Column()`）：若名称的省略号失效或选中高亮变形，回退为「两行卡片不用 SidebarItem、自绘卡片 + 自己处理点击」并接受失去方向键导航，或退回单行（名称 + 右侧 IP + 状态点）
- `ui.Combobox` 在字段内的宽度与弹层若表现不佳，回退 `ui.Select`（选项不多时同样够用，只是不能输入过滤）
- 状态语义色若与侧栏选中高亮冲突（如红色文字压在强调色底上），选中态改为「状态只显示圆点、不显示文字」