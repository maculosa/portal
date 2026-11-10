# 导航三栏层次区分 实现计划

依据：[2026-10-10-portal-nav-hierarchy-design.md](../specs/2026-10-10-portal-nav-hierarchy-design.md)

## 约定

- 只改底色与边框，不动布局/宽度/路由；界面与注释用中文；`gofmt -w`
- 视觉类改动以截图自检为准（亮 / 暗色各一次），测试只保证行为不变

## 步骤 1：模块栏底色与项三态

文件：`ui/shell/rail.go`

- `moduleRail`：`Background(t.Surface)` → `Background(t.SurfaceHover)`；追加 `BorderWidth(0, 1, 0, 0).BorderColor(t.Border)`（1px 右边框作分隔线）
- `moduleRailItem`：`ui.Button` → `ui.ButtonBase`（失去框架默认外观），显式三态：
  - 选中：`Background(t.Accent)`，图标与文字 `t.AccentText`
  - 悬停（`item.Hovered()`，未选中时）：`Background(t.SurfacePressed)`，图标与文字 `t.Text`
  - 默认：不设底色，图标与文字 `t.TextMuted`
- 保留 `Padding(6, 4)`、`Gap(4)`、`Radius(10)`、`Label("切换到" + label)` 与点击行为
- 验证：`go test ./ui/shell`（图标栏用例应全绿）

## 步骤 2：侧栏右边框

文件：`ui/shell/sidebar.go`

- `sidebarShell`：追加 `BorderWidth(0, 1, 0, 0).BorderColor(t.Border)`（右侧 1px 分隔线）
- 验证：`go test ./ui/shell`

## 步骤 3：收尾

- 截图自检：亮 / 暗色、项目与服务器两个模块，确认三档底色与两条分隔线，删除临时测试
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 提交并请用户按设计 §6 目视验收

## 风险与回退

- `ui.ButtonBase` 无框架默认外观，若 rail 项忘记设底色会导致「透明块」；三态已显式覆盖
- 若浅色下 `SurfaceHover` 作 rail 底色偏深、与侧栏对比过强，可退回 `Surface` + 仅靠分隔线区分（一处改动）
- 若深色下 rail 更亮看起来「浮起」不适应，可把 rail 改为 `t.Surface`、侧栏改为 `t.SurfaceHover`（交换两档）