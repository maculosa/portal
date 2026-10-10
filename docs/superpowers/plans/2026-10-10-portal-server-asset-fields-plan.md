# 服务器资产信息 实现计划

依据：[2026-10-10-portal-server-asset-fields-design.md](../specs/2026-10-10-portal-server-asset-fields-design.md)

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交（中文提交信息）
- 纯新增可空字段：不动既有语义、不升 `Version`、不改路由
- 界面与注释用中文；每步 `gofmt -w`；新控件先截图自检再写断言

## 步骤 1：store 模型与存取

文件：`store/model.go`、`store/store_test.go`

- `Server` 追加 `Vendor` / `Region` / `Company` / `Tags []string` / `Spec ServerSpec`（均 `omitempty`）
- 新增 `ServerSpec{CPU, Memory, Disk, Bandwidth, OS, Expiry string}`，字段注释写明单位
- 测试：`TestServerAssetFieldsRoundTrip`（六个 Spec 字段、标签、公司 / 厂商 / 地区随 Save/Load 恢复）；`TestServerAssetOmitEmpty`（全空时不写出 `vendor` / `spec` 等键）
- 验证：`go test ./store`

## 步骤 2：服务器页归属与配置分区

文件：`ui/shell/serverpage.go`、`ui/shell/serverpage_test.go`

- `serverDraft` 追加 `Vendor/Region/Company string`、`Tags []string`、`Spec store.ServerSpec`；`serverDraftFor` 装载已存值
- 新增常量表（`serverpage.go` 或新文件 `servermeta.go`）：`cloudVendors`、`commonRegions` 建议列表（设计 §6）
- 「归属」分区（插在「凭据」之后、「管理面板」之前）：
  - 所属公司：`Field` + `TextInput`
  - 云厂商 / 地区：`Field` + `ui.Autocomplete(c, &d.Vendor, cloudVendors)`（可自由填写）
  - 标签：chips（复用项目标签的视觉）+ `TextInput`（`Submitted` 回车添加）；新增 / 移除只改草稿，`App` 增 `serverTagDraft string`
- 「配置」分区：六个 `Field` 短文本（CPU / 内存 / 磁盘 / 带宽 各带单位小字，操作系统 / 到期时间），两行三列
- 页头徽章行：`serverBadges` 追加 `serverAssetSummary(d)` 灰色文本（`公司 · 厂商 · 地区`，缺项跳过，全空不渲染）
- `saveServer`：trim 新字段与标签（去重、忽略空串）后落盘
- `serverDraftDirty`：比较范围扩展到公司 / 厂商 / 地区 / 标签集合（顺序敏感，按位比较）/ 六个 Spec 字段
- 测试：分区与字段渲染、标签回车添加与 × 移除与重复提示、保存落盘、取消丢弃、徽章摘要三态、未保存指示被新字段与标签触发
- 验证：`go test ./ui/shell`

## 步骤 3：侧栏列表显示 IP 与搜索扩展

文件：`ui/shell/sidebar.go`、`ui/shell/rail_test.go`

- `serverSidebar` 列表项：`ui.SidebarItem(...).Children` 追加右侧灰色 `srv.Host` 小字（Host 去空白后为空时不渲染）
- `matchedServers`：匹配范围扩展为 名称 / Host / Vendor / Region / Company / Tags
- 测试：列表项显示 IP（含 Host 为空不显示）、按公司 / 厂商 / 地区 / 标签 / IP 搜索命中
- 验证：`go test ./ui/shell`

## 步骤 4：收尾

- 全量搜索既有断言确认无旧文案需要跟随
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 截图自检（亮 / 暗色、归属与配置分区、侧栏带 IP 的列表）后删除临时测试；提交并请用户按设计 §10 目视验收

## 风险与回退

- `ui.Autocomplete` 在 `Field` 内的宽度与弹出层若表现不佳，退回普通 `TextInput` + placeholder 举例，建议列表移到设计文档备注
- 标签跟随草稿（而非像项目标签那样即时落盘）是刻意的语义差异：服务器页以「保存 / 取消」为单位；若用户希望即时生效，改为复用 `addTag` 的即时写法
- 配置字段用宽松文本（不做数字校验）：避免因「2C4G」这类写法被拒；若后续需要统计，再引入结构化校验