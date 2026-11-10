# Portal UI/UE 修正（第二批）实现计划

依据：[2026-10-10-portal-uiux-fixes-second-design.md](../specs/2026-10-10-portal-uiux-fixes-second-design.md)

## 约定

- 小步推进：每步单独跑测试，全绿再进下一步；文案改动同步更新测试断言
- 界面与注释中文；`gofmt -w` 涉及文件；新增函数写函数级注释
- 不做项（对比度 / 日期阈值 / 全页快捷键）按设计文档的说明留在后续

## 步骤 1：列表状态与建议区（§1 §2）

文件：`ui/shell/exec.go`、`ui/shell/taskpage.go`、`ui/shell/servers.go` 及各 `_test.go`

- `exec.go` 新增 `listStatusText(run)`：nil / `statusIdle` 返回空串，其余走 `statusText`
- `taskRow` 与 `remoteStatusText` 改用它；工具栏与小节标题保持完整状态
- `suggestionCard`：按钮「＋」→「导入」；标题行右侧「共 N 条」（N > 5 追加「，可滚动查看」）
- 测试：更新 `countText「未运行」` 等断言；新增建议区条数断言
- 验证：`go test ./ui/shell`

## 步骤 2：文档重新加载确认（§3）

文件：`ui/shell/docpage.go`、`ui/shell/docpage_test.go`

- `docToolbar`：「重新加载」在 `s.dirty && !s.conflict` 时 `askConfirm`（「放弃并重载」）；冲突态保持直接重载
- 测试：注入 confirm，断言「取消不重载、草稿保留；确认后重载」
- 验证：`go test ./ui/shell -run TestDocPage`

## 步骤 3：账号页（§4 §5）

文件：`ui/shell/accountpage.go`、`ui/shell/accountpage_test.go`

- 详情动作行加「删除账号…」（危险色，走 `askDeleteAccount`）
- 凭据数 > 1 时每条上方加灰字「凭据 N」
- 测试：详情删除的取消 / 确认两段；序号出现
- 验证：`go test ./ui/shell -run TestAccount`

## 步骤 4：Git 页（§6 §9）

文件：`ui/shell/gitpage.go`、`ui/shell/git.go`（gitState）、`ui/shell/git_test.go`

- `gitState` 加 `branchFilter string`、`collapsedSections map[string]bool`
- 面板顶部加过滤框；`branchItems` 委托 `branchItemsFiltered(branches, filter, collapsed)`（过滤 + 折叠）；过滤无命中显示「没有匹配的分支」
- 分节标题行改可点击（▾ / ▸），点击切换折叠
- placeholder 改「搜索提交或作者」；`logEmptyHint` 的搜索分支补机制说明
- 测试：过滤命中 / 无命中；折叠后远程分支消失、再点恢复
- 验证：`go test ./ui/shell -run TestGit`

## 步骤 5：侧栏与概览（§7 §8 §10）

文件：`ui/shell/sidebar.go`、`ui/shell/overview.go`，空态文案四处（taskpage / accountpage / servertab / docpage）及测试

- 侧栏：渲染前统计名称次数，重名项 `Wrap()` + 第二行父目录名（`filepath.Base(filepath.Dir(path))`）
- 空态统一为「点左侧选择{任务|账号|服务器|文件}，查看{输出|详情}…」主动句式
- 概览页三个打开按钮上方加「快捷操作」小标题
- 测试：重名两行断言；空态文案断言更新
- 验证：`go test ./ui/shell`

## 步骤 6：窗口标题（§11）

文件：`ui/shell/shell.go`、`ui/shell/pages.go`、`ui/shell/serverpage.go`

- `App` 加 `windowTitle string`；新增 `setPageTitle(r *ui.Route, title)`：设路由标题并同步 `win.SetTitle`（相同值不重复设置）
- 6 处 `r.Title(...)` 替换为 `a.setPageTitle(r, ...)`
- 验证：`go test ./ui/shell`（测试无窗口，`win == nil` 时只设路由标题）+ 收尾目视

## 步骤 7：收尾

- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- headless 导图抽查（任务列表、Git 分支面板、侧栏重名、账号凭据序号）
- 提交并汇报

## 风险

- 服务器引用列表行的状态改动会命中 `countText「未运行」` 断言（servertab_test），需同步
- 分支面板的过滤 / 折叠会改变 items 下标：`branchItemIndex` 与选中联动按生成后的 items 计算，保持「行选中 → 查看分支」的逻辑
- 窗口标题在无窗口测试里不可观测，靠集成目视验收