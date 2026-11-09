package shell

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
)

// serverView 打开全局服务器页「详情」页签并返回无窗口测试器。
// 页签状态按服务器记在 App 内存里：这里显式置回详情，避免上一个用例停在管理面板。
// 视口高度放大到一屏容纳整页，使底部动作条可直接点击；
// 生产里长页是滚动可达的，视觉验收另按设计文档执行。
func serverView(t *testing.T, app *App, id string) *ui.Tester {
	t.Helper()
	app.serverCtl.SetTab(id, serverTabDetail)
	app.router.Push(serverRoute(id))
	return ui.NewTester(app.View, 1100, 1600)
}

// serverPanelsView 打开全局服务器页的「管理面板」页签并返回无窗口测试器。
// 页签不走路由：先把页签状态置到管理面板，再按服务器页路由开页。
func serverPanelsView(t *testing.T, app *App, id string) *ui.Tester {
	t.Helper()
	app.serverCtl.SetTab(id, serverTabPanels)
	app.router.Push(serverRoute(id))
	return ui.NewTester(app.View, 1100, 1600)
}

// TestSidebarShowsServers 验证服务器模块侧栏：切到服务器模块后渲染全局库与新建入口，且可点入。
func TestSidebarShowsServers(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器模块：%v", err)
	}
	for _, want := range []string{"服务器", "生产 web 1", "新建服务器"} {
		if !tt.HasText(want) {
			t.Errorf("服务器侧栏应显示 %q：%q", want, tt.Texts())
		}
	}
	if got := app.router.Path(); got != serverRoute(srv.ID) {
		t.Fatalf("切换后应落在第一台服务器页 %q，得到 %q", serverRoute(srv.ID), got)
	}
	if err := tt.Click("生产 web 1"); err != nil {
		t.Fatalf("点击服务器项：%v", err)
	}
	if got := app.router.Path(); got != serverRoute(srv.ID) {
		t.Errorf("应进入服务器页 %q，得到 %q", serverRoute(srv.ID), got)
	}
}

// TestServerPageCreate 验证新建服务器：填写表单、保存并跳到该服务器页。
func TestServerPageCreate(t *testing.T) {
	app, s := testApp(t, config{})
	tt := serverView(t, app, "new")

	if !tt.HasText("新建服务器") || !tt.HasText("保存") {
		t.Fatalf("新建页应有表单：%q", tt.Texts())
	}
	if _, ok := tt.Find("删除服务器"); ok {
		t.Error("新建时不显示删除按钮")
	}

	// 点输入框自身的无障碍标签聚焦（「端口」一行有多个输入框，字段标签不指向具体控件）。
	if err := tt.Click("服务器名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	tt.Type("测试机")
	if err := tt.Click("服务器 IP"); err != nil {
		t.Fatalf("聚焦 IP：%v", err)
	}
	tt.Type("dev-box")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	if len(s.Servers()) != 1 {
		t.Fatalf("应保存 1 台服务器：%+v", s.Servers())
	}
	got := s.Servers()[0]
	if got.Name != "测试机" || got.Host != "dev-box" {
		t.Errorf("服务器字段不符：%+v", got)
	}
	if want := serverRoute(got.ID); app.router.Path() != want {
		t.Errorf("保存后应跳到 %q，得到 %q", want, app.router.Path())
	}
	if !tt.HasText("已保存服务器：测试机") {
		t.Errorf("保存后应提示：%q", tt.Texts())
	}
}

// TestServerPageCreateValidation 验证 IP 不能为空与端口必须合法。
func TestServerPageCreateValidation(t *testing.T) {
	app, s := testApp(t, config{})
	tt := serverView(t, app, "new")

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if len(s.Servers()) != 0 || !tt.HasText("IP 不能为空") {
		t.Errorf("空 IP 应被拒绝并提示：%+v %q", s.Servers(), tt.Texts())
	}

	app.serverCtl.DraftFor("new").Host = "dev-box"
	app.serverCtl.DraftFor("new").Port = "abc"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if len(s.Servers()) != 0 || !tt.HasText("端口需为 1-65535 的数字") {
		t.Errorf("非法端口应被拒绝并提示：%+v %q", s.Servers(), tt.Texts())
	}
}

// TestServerPageSectionsAndHints 验证分区标题、字段标签与紧随控件的小字说明。
func TestServerPageSectionsAndHints(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	for _, want := range []string{
		"连接", "这台机器怎么连", "名称", "IP", "支持 ~/.ssh/config 别名",
		"端口", "留空用 ssh 默认", "用户", "留空用 IP 里的用户", "远端目录", "留空用登录目录",
		"凭据", "密码保存在 macOS 钥匙串", "输入后随「保存」生效",
		"归属", "所属公司、云厂商与地区", "状态", "服务器状态", "所属公司", "云厂商", "地区", "服务器标签",
		"配置", "规格与到期时间", "CPU", "内存", "磁盘", "带宽", "操作系统", "到期时间",
		"备注",
		"更多服务器操作",
	} {
		if !tt.HasText(want) {
			t.Errorf("应显示 %q：%q", want, tt.Texts())
		}
	}
	// 管理面板已独立成页签：详情页只剩页签入口，卡片与添加按钮在面板页签里
	if tt.HasText("添加面板") {
		t.Errorf("详情页签不应显示添加面板按钮：%q", tt.Texts())
	}
	tp := serverPanelsView(t, app, srv.ID)
	for _, want := range []string{"管理面板", "添加面板"} {
		if !tp.HasText(want) {
			t.Errorf("管理面板页签应显示 %q：%q", want, tp.Texts())
		}
	}
	// 原「目标」不再出现
	if tt.HasText("目标") {
		t.Errorf("不应再有「目标」文案：%q", tt.Texts())
	}
}

// TestServerPageTabSwitch 验证页签栏切换路由：详情 ↔ 管理面板，状态落在 URL 里。
func TestServerPageTabSwitch(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)
	if err := tt.Click("管理面板"); err != nil {
		t.Fatalf("切到管理面板页签：%v", err)
	}
	// 页签原地切换、不推路由：路由保持服务器页不变，只有页签状态与内容变。
	if got := app.router.Path(); got != serverRoute(srv.ID) {
		t.Errorf("切页签后路由应保持 %q，得到 %q", serverRoute(srv.ID), got)
	}
	if got := app.serverCtl.TabFor(srv.ID); got != serverTabPanels {
		t.Errorf("页签状态应为管理面板，得到 %q", got)
	}
	if !tt.HasText("添加面板") {
		t.Fatalf("管理面板页签应显示添加面板按钮：%q", tt.Texts())
	}
	// 同一测试器里直接切回（不走路由过场，紧随的点击不会被吞）
	if err := tt.Click("详情"); err != nil {
		t.Fatalf("切回详情页签：%v", err)
	}
	if got := app.serverCtl.TabFor(srv.ID); got != serverTabDetail {
		t.Errorf("页签状态应落回详情，得到 %q", got)
	}
	if tt.HasText("添加面板") {
		t.Errorf("详情页签不应显示添加面板按钮：%q", tt.Texts())
	}
}

// TestServerPageRefsBadge 验证引用徽章：展开清单、进入项目；无引用时显示灰字提示。
func TestServerPageRefsBadge(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "被引用的项目"))
	pid := s.Projects()[0].ID
	srv := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
	s.Update(pid, func(p *storage.Project) {
		p.Servers = []storage.ProjectServer{{ServerID: srv.ID, Dir: "/srv/app"}}
	})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("被 1 个项目引用"); err != nil {
		t.Fatalf("展开引用清单：%v", err)
	}
	if !tt.HasText("被引用的项目（/srv/app）") {
		t.Fatalf("展开后应列出项目与目录：%q", tt.Texts())
	}
	if err := tt.Click("进入项目 被引用的项目"); err != nil {
		t.Fatalf("进入项目：%v", err)
	}
	if got, want := app.router.Path(), projectRoute(pid, "overview"); got != want {
		t.Errorf("应进入项目 %q，得到 %q", want, got)
	}

	// 没有引用时显示灰字提示，不可点击（点了也不会出现清单）
	srv2 := s.AddServer(storage.Server{Name: "闲置", Host: "dev-box"})
	tt2 := serverView(t, app, srv2.ID)
	if !tt2.HasText("暂无项目引用") {
		t.Fatalf("无引用应显示灰字提示：%q", tt2.Texts())
	}
	if err := tt2.Click("暂无项目引用"); err != nil {
		t.Fatalf("点击灰字提示：%v", err)
	}
	if tt2.HasText("进入项目") {
		t.Errorf("无引用时不应展开清单：%q", tt2.Texts())
	}
}

// TestServerCompanyOrphanKept 验证服务器上的旧公司名不在清单时：下拉选项并入该值，
// 保存后仍保留原值（清单条目被删过也不丢数据）。
func TestServerCompanyOrphanKept(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "旧机", Host: "old", Company: "旧公司"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("所属公司"); err != nil {
		t.Fatalf("展开所属公司：%v", err)
	}
	if !tt.HasText("旧公司") {
		t.Fatalf("下拉选项应并入旧值：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	app.serverCtl.DraftFor(srv.ID).Region = "华南" // 造一处改动，保存按钮才会出现
	tt.Frame()                                   // 保存按钮只在有改动时出现，改动后重渲染一帧
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if got, _ := s.ServerByID(srv.ID); got.Company != "旧公司" {
		t.Errorf("保存后应保留旧值：%q", got.Company)
	}
}

// TestServerPageAssetEditing 验证「归属」与「配置」分区：字段与标签编辑后随「保存」落盘。
func TestServerPageAssetEditing(t *testing.T) {
	app, s := testApp(t, config{})
	if !s.AddOwner("宸阳") { // 所属公司改成从设置页维护的归属清单里选，先预置清单
		t.Fatal("预置归属清单失败")
	}
	srv := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
	sid := srv.ID
	tt := serverView(t, app, sid)

	for _, field := range []struct{ label, text string }{
		{"地区", "华南（广州）"},
		{"CPU", "2"},
		{"内存", "4"},
		{"磁盘", "80"},
		{"带宽", "5"},
		{"操作系统", "CentOS 7.9"},
		{"到期时间", "2026-12-31"},
	} {
		if err := tt.Click(field.label); err != nil {
			t.Fatalf("聚焦 %s：%v", field.label, err)
		}
		tt.Type(field.text)
	}

	// 所属公司：从归属清单里选（与项目「所属」共用同一份清单）
	if err := tt.Click("所属公司"); err != nil {
		t.Fatalf("展开所属公司：%v", err)
	}
	tt.Key(0, ui.KeyDown)
	if err := tt.Click("宸阳"); err != nil {
		t.Fatalf("选择所属公司：%v", err)
	}
	if got := app.serverCtl.DraftFor(sid).Company; got != "宸阳" {
		t.Fatalf("所属公司草稿不符：%q", got)
	}

	// 云厂商与状态：厂商是建议输入框直接键入，状态从下拉里选
	if err := tt.Click("云厂商"); err != nil {
		t.Fatalf("聚焦云厂商：%v", err)
	}
	tt.Type("腾讯云")
	if err := tt.Click("服务器状态"); err != nil {
		t.Fatalf("打开状态下拉：%v", err)
	}
	if err := tt.Click("维护中"); err != nil {
		t.Fatalf("选择状态：%v", err)
	}

	// 标签：回车添加两条
	if err := tt.Click("服务器标签"); err != nil {
		t.Fatalf("聚焦标签：%v", err)
	}
	tt.Type("生产")
	tt.Key(0, ui.KeyEnter)
	tt.Type("核心")
	tt.Key(0, ui.KeyEnter)
	if got := app.serverCtl.DraftFor(sid).Tags; len(got) != 2 || got[0] != "生产" || got[1] != "核心" {
		t.Fatalf("标签草稿不符：%q", got)
	}

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ := s.ServerByID(sid)
	if got.Company != "宸阳" || got.Vendor != "腾讯云" || got.Region != "华南（广州）" {
		t.Errorf("资产文本字段未落盘：%+v", got)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "生产" || got.Tags[1] != "核心" {
		t.Errorf("标签未落盘：%q", got.Tags)
	}
	want := storage.ServerSpec{CPU: "2", Memory: "4", Disk: "80", Bandwidth: "5", OS: "CentOS 7.9", Expiry: "2026-12-31"}
	if got.Spec != want {
		t.Errorf("配置规格未落盘：%+v", got.Spec)
	}
	if got.Status != storage.ServerStatusMaintenance {
		t.Errorf("状态未落盘：%q", got.Status)
	}
}

// TestServerPageAssetTagRemoveAndCancel 验证标签的移除与「取消」丢弃：
// 点 × 只改草稿、「保存」后生效；「取消」恢复已存标签。
func TestServerPageAssetTagRemoveAndCancel(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box", Tags: []string{"生产", "核心"}})
	sid := srv.ID
	tt := serverView(t, app, sid)

	if err := tt.Click("Remove 生产"); err != nil {
		t.Fatalf("移除标签：%v", err)
	}
	if got := app.serverCtl.DraftFor(sid).Tags; len(got) != 1 || got[0] != "核心" {
		t.Fatalf("移除应只改草稿：%q", got)
	}
	if got, _ := s.ServerByID(sid); len(got.Tags) != 2 {
		t.Fatalf("保存前不应改已存数据：%q", got.Tags)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if got, _ := s.ServerByID(sid); len(got.Tags) != 1 || got.Tags[0] != "核心" {
		t.Errorf("保存后应只剩「核心」：%q", got.Tags)
	}

	// 取消：新增标签被丢弃
	if err := tt.Click("服务器标签"); err != nil {
		t.Fatalf("聚焦标签：%v", err)
	}
	tt.Type("临时")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if got, _ := s.ServerByID(sid); len(got.Tags) != 1 || got.Tags[0] != "核心" {
		t.Errorf("取消后标签应恢复已存值：%q", got.Tags)
	}
	if got := app.serverCtl.DraftFor(sid).Tags; len(got) != 1 || got[0] != "核心" {
		t.Errorf("取消后草稿应恢复已存值：%q", got)
	}
}

// TestServerPageAssetBadge 验证页头资产摘要：公司 · 厂商 · 地区，缺项跳过、全空不显示。
func TestServerPageAssetBadge(t *testing.T) {
	app, s := testApp(t, config{})
	full := s.AddServer(storage.Server{
		Name: "全信息", Host: "dev-box", Company: "宸阳", Vendor: "阿里云", Region: "华东1（杭州）",
	})
	tt := serverView(t, app, full.ID)
	if !tt.HasText("宸阳 · 阿里云 · 华东1（杭州）") {
		t.Errorf("应显示完整资产摘要：%q", tt.Texts())
	}

	partial := s.AddServer(storage.Server{Name: "部分信息", Host: "dev-box", Vendor: "腾讯云"})
	tt2 := serverView(t, app, partial.ID)
	if !tt2.HasText("腾讯云") {
		t.Errorf("应显示已有项：%q", tt2.Texts())
	}
	if tt2.HasText(" · 腾讯云") || tt2.HasText("腾讯云 · ") {
		t.Errorf("缺项不应留下多余分隔：%q", tt2.Texts())
	}

	empty := s.AddServer(storage.Server{Name: "无信息", Host: "dev-box"})
	tt3 := serverView(t, app, empty.ID)
	if tt3.HasText(" · ") {
		t.Errorf("全空时不应显示摘要：%q", tt3.Texts())
	}
}

// TestServerPageAssetDirty 验证未保存指示被资产字段与标签触发。
func TestServerPageAssetDirty(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	sid := srv.ID
	tt := serverView(t, app, sid)

	app.serverCtl.DraftFor(sid).Vendor = "阿里云"
	tt.Frame()
	if !tt.HasText("有未保存的更改") {
		t.Fatalf("改厂商后应显示未保存指示：%q", tt.Texts())
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if tt.HasText("有未保存的更改") {
		t.Errorf("保存后未保存指示应消失：%q", tt.Texts())
	}

	app.serverCtl.DraftFor(sid).Tags = []string{"临时"}
	tt.Frame()
	if !tt.HasText("有未保存的更改") {
		t.Errorf("改标签后应显示未保存指示：%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if tt.HasText("有未保存的更改") {
		t.Errorf("取消后未保存指示应消失：%q", tt.Texts())
	}

	// 改状态触发，取消后回到已存状态
	if err := tt.Click("服务器状态"); err != nil {
		t.Fatalf("打开状态下拉：%v", err)
	}
	if err := tt.Click("已下线"); err != nil {
		t.Fatalf("选择状态：%v", err)
	}
	if !tt.HasText("有未保存的更改") {
		t.Errorf("改状态后应显示未保存指示：%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if got := app.serverCtl.DraftFor(sid).Status; got != "运行中" {
		t.Errorf("取消后状态应恢复已存值，得到 %q", got)
	}
}

// TestServerPageDirtyIndicator 验证未保存指示：改字段 / 改面板 / 填密码三种触发，
// 保存与取消后消失；新建页不显示。
func TestServerPageDirtyIndicator(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, URL: "http://a", Account: "admin"},
	}})
	sid := srv.ID
	tt := serverView(t, app, sid)

	if tt.HasText("有未保存的更改") {
		t.Fatalf("初始不应显示未保存指示：%q", tt.Texts())
	}

	// 改字段触发，保存后消失
	if err := tt.Click("服务器名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	tt.Type("2")
	if !tt.HasText("● 有未保存的更改") {
		t.Fatalf("改名称后应显示未保存指示：%q", tt.Texts())
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if tt.HasText("有未保存的更改") {
		t.Errorf("保存后未保存指示应消失：%q", tt.Texts())
	}

	// 再改字段后取消：指示消失，草稿恢复已存值
	if err := tt.Click("服务器名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	tt.Type("3")
	if !tt.HasText("有未保存的更改") {
		t.Fatalf("改名称后应显示未保存指示：%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if tt.HasText("有未保存的更改") {
		t.Errorf("取消后未保存指示应消失：%q", tt.Texts())
	}
	saved, _ := s.ServerByID(sid)
	if got := app.serverCtl.DraftFor(sid).Name; got != saved.Name {
		t.Errorf("取消后草稿应恢复已存值 %q，得到 %q", saved.Name, got)
	}

	// 改面板触发（管理面板是独立页签；无头环境里切路由后的过场动画会吞掉紧随的点击，
	// 所以每个页签阶段用独立测试器——草稿是应用级状态，跨测试器共享）
	tp := serverPanelsView(t, app, sid)
	if err := tp.Click("编辑 宝塔面板"); err != nil {
		t.Fatalf("展开面板：%v", err)
	}
	if err := tp.Click("面板账号 宝塔面板"); err != nil {
		t.Fatalf("聚焦账号：%v", err)
	}
	tp.Type("x")
	if !tp.HasText("有未保存的更改") {
		t.Fatalf("改面板后应显示未保存指示：%q", tp.Texts())
	}
	if err := tp.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}

	// 填密码触发（详情页签），保存后随密码草稿清空而消失
	tt = serverView(t, app, sid)
	if err := tt.Click("输入 SSH 密码"); err != nil {
		t.Fatalf("聚焦密码：%v", err)
	}
	tt.Type("pwd")
	if !tt.HasText("有未保存的更改") {
		t.Fatalf("填密码后应显示未保存指示：%q", tt.Texts())
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if tt.HasText("有未保存的更改") {
		t.Errorf("保存后未保存指示应消失：%q", tt.Texts())
	}

	// 新建页不显示未保存指示
	ttNew := serverView(t, app, "new")
	if err := ttNew.Click("服务器名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	ttNew.Type("新机器")
	if ttNew.HasText("有未保存的更改") {
		t.Errorf("新建页不应显示未保存指示：%q", ttNew.Texts())
	}
}

// TestServerPageEditCancelAndDelete 验证编辑保存、取消回退与删除（含引用提示）。
func TestServerPageEditCancelAndDelete(t *testing.T) {
	var messages []string
	app, s := testApp(t, config{confirm: func(title, message string) bool {
		messages = append(messages, message)
		return true
	}})
	app.AddProject(mkProject(t, "被引用的项目"))
	pid := s.Projects()[0].ID

	srv := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box", Dir: "~/apps"})
	sid := srv.ID
	app.store.Update(pid, func(p *storage.Project) {
		p.Servers = []storage.ProjectServer{{ServerID: sid, Dir: "/srv/app"}}
	})
	tt := serverView(t, app, sid)

	if !tt.HasText("被 1 个项目引用") {
		t.Fatalf("应显示引用数徽章：%q", tt.Texts())
	}
	if tt.HasText("被引用的项目（/srv/app）") {
		t.Fatalf("引用清单默认应折叠：%q", tt.Texts())
	}
	if err := tt.Click("被 1 个项目引用"); err != nil {
		t.Fatalf("展开引用清单：%v", err)
	}
	if !tt.HasText("被引用的项目（/srv/app）") {
		t.Fatalf("展开后应显示被引用项目与目录：%q", tt.Texts())
	}
	if !tt.HasText("未测试") {
		t.Errorf("未测试时应显示「未测试」：%q", tt.Texts())
	}
	if !tt.HasText("更多服务器操作") {
		t.Errorf("页头应提供 ⋯ 菜单：%q", tt.Texts())
	}

	// 编辑保存
	app.serverCtl.DraftFor(sid).Host = "dev-box-2"
	tt.Frame() // 保存按钮只在有改动时出现，改动后重渲染一帧
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if got, _ := s.ServerByID(sid); got.Host != "dev-box-2" {
		t.Errorf("保存后目标应为 dev-box-2，得到 %q", got.Host)
	}

	// 取消：草稿被丢弃并按已存数据重新装载
	app.serverCtl.DraftFor(sid).Host = "会被丢弃"
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if got := app.serverCtl.DraftFor(sid).Host; got != "dev-box-2" {
		t.Errorf("取消后草稿应恢复已存值，得到 %q", got)
	}

	// 删除：确认框提示引用数，删除后引用被清理并回到欢迎页（入口在页头 ⋯ 里）
	if err := tt.Click("更多服务器操作"); err != nil {
		t.Fatalf("打开服务器操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除服务器"); err != nil {
		t.Fatalf("点击删除：%v", err)
	}
	if len(messages) != 1 || !strings.Contains(messages[0], "1 个项目正在引用") {
		t.Errorf("确认框应提示引用数，得到 %q", messages)
	}
	if len(s.Servers()) != 0 {
		t.Errorf("删除后不应再有服务器：%+v", s.Servers())
	}
	proj, _ := s.ByID(pid)
	if len(proj.Servers) != 0 {
		t.Errorf("删除后项目引用应被清理：%+v", proj.Servers)
	}
	if app.router.Path() != pathWelcome {
		t.Errorf("删除后应回到欢迎页，得到 %q", app.router.Path())
	}
}

// TestServerPageDeleteCancel 验证取消删除时不删除服务器。
func TestServerPageDeleteCancel(t *testing.T) {
	app, s := testApp(t, config{confirm: func(string, string) bool { return false }})
	srv := s.AddServer(storage.Server{Name: "保留", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("更多服务器操作"); err != nil {
		t.Fatalf("打开服务器操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除服务器"); err != nil {
		t.Fatalf("点击删除：%v", err)
	}
	if len(s.Servers()) != 1 {
		t.Errorf("取消确认后不应删除服务器：%+v", s.Servers())
	}
}

// TestServerPageTestConnection 验证「测试连接」徽章显示连接正常（含耗时）与失败原因。
func TestServerPageTestConnection(t *testing.T) {
	remote := &fakeRemote{lines: []string{"portal-ok"}}
	app, s := testApp(t, config{remote: remote})
	srv := s.AddServer(storage.Server{Name: "可达", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接：%v", err)
	}
	if got := app.serverCtl.TestOf(srv.ID); got == nil || got.Err != "" {
		t.Fatalf("测试结果应成功：%+v", got)
	}
	if !tt.HasText("连接正常 · ") {
		t.Errorf("成功应显示「连接正常 · 耗时」：%q", tt.Texts())
	}

	// 失败：显示可读原因
	remote2 := &fakeRemote{code: 255}
	app2, s2 := testApp(t, config{remote: remote2})
	srv2 := s2.AddServer(storage.Server{Name: "不可达", Host: "bad-host"})
	tt2 := serverView(t, app2, srv2.ID)
	if err := tt2.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接：%v", err)
	}
	if !tt2.HasText("失败：退出码 255") {
		t.Errorf("失败应显示原因：%q", tt2.Texts())
	}
}

// TestServerPageOpenTerminal 验证「在终端中打开」把目标交给终端打开器。
func TestServerPageOpenTerminal(t *testing.T) {
	term := &fakeSSHTerminal{}
	app, s := testApp(t, config{sshTerminal: term})
	srv := s.AddServer(storage.Server{Name: "调试机", Host: "10.0.0.8", Port: 2222, User: "deploy"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("在终端中打开"); err != nil {
		t.Fatalf("点击在终端中打开：%v", err)
	}
	if len(term.calls) != 1 {
		t.Fatalf("应打开一次终端，得到 %d", len(term.calls))
	}
	if got := term.calls[0]; got.Host != "10.0.0.8" || got.Port != 2222 || got.User != "deploy" {
		t.Errorf("打开的目标不符：%+v", got)
	}
}

// TestServerPageSecretRow 验证 SSH 密码行：填写后保存写入钥匙串、复制进剪贴板、清除删除。
func TestServerPageSecretRow(t *testing.T) {
	secrets := &fakeSecrets{}
	confirmed := false
	app, s := testApp(t, config{secrets: secrets, confirm: func(string, string) bool { return confirmed }})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if !tt.HasText("密码保存在 macOS 钥匙串") {
		t.Fatalf("应说明密码存在钥匙串：%q", tt.Texts())
	}

	// 输入并保存：密码进钥匙串，输入框清空（留空表示不改动）
	if err := tt.Click("输入 SSH 密码"); err != nil {
		t.Fatalf("聚焦密码输入：%v", err)
	}
	tt.Type("ssh-pwd")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if want := "server:" + srv.ID + ":ssh=ssh-pwd"; !slices.Contains(secrets.sets, want) {
		t.Errorf("写入为 %q，期望含 %q", secrets.sets, want)
	}
	if got := app.serverCtl.DraftFor(srv.ID).SSHPassword; got != "" {
		t.Errorf("保存成功后应清空密码输入，得到 %q", got)
	}

	// 复制：从钥匙串读出并写入剪贴板
	if err := tt.Click("复制 SSH 密码"); err != nil {
		t.Fatalf("点击复制：%v", err)
	}
	if got := app.clipboardText(); got != "ssh-pwd" {
		t.Errorf("剪贴板为 %q，期望 ssh-pwd", got)
	}
	if !tt.HasText("SSH 密码已复制到剪贴板") {
		t.Errorf("复制后应提示：%q", tt.Texts())
	}

	// 清除：先取消确认（不删），再确认（删钥匙串项）；入口在密码行尾的 ⋯ 里
	if err := tt.Click("更多密码操作 SSH 密码"); err != nil {
		t.Fatalf("打开密码操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("清除 SSH 密码"); err != nil {
		t.Fatalf("点击清除：%v", err)
	}
	if len(secrets.deletes) != 0 {
		t.Errorf("取消确认后不应删除钥匙串项：%q", secrets.deletes)
	}
	confirmed = true
	if err := tt.Click("更多密码操作 SSH 密码"); err != nil {
		t.Fatalf("再次打开密码操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("清除 SSH 密码"); err != nil {
		t.Fatalf("再次点击清除：%v", err)
	}
	if want := "server:" + srv.ID + ":ssh"; !slices.Contains(secrets.deletes, want) {
		t.Errorf("删除为 %q，期望含 %q", secrets.deletes, want)
	}
	if !tt.HasText("已清除：SSH 密码") {
		t.Errorf("清除后应提示：%q", tt.Texts())
	}
}

// TestServerPageCopyMissingSecret 验证钥匙串里没有密码时「复制密码」按钮禁用。
func TestServerPageCopyMissingSecret(t *testing.T) {
	app, s := testApp(t, config{secrets: &fakeSecrets{}})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	// 钥匙串里没有密码时复制 / 清除收起：按钮不出现，剪贴板也不变。
	if _, ok := tt.Find("复制 SSH 密码"); ok {
		t.Errorf("钥匙串没有密码时不应显示「复制密码」：%q", tt.Texts())
	}
	if _, ok := tt.Find("清除 SSH 密码"); ok {
		t.Errorf("钥匙串没有密码时不应显示「清除密码」：%q", tt.Texts())
	}
	if app.clipboardText() != "" {
		t.Errorf("未找到时不应写入剪贴板：%q", app.clipboardText())
	}
}

// TestServerPageCopySecretError 验证读取钥匙串失败（如授权被拒）时提示原因。
func TestServerPageCopySecretError(t *testing.T) {
	secrets := &fakeSecrets{err: errors.New("用户拒绝了钥匙串访问")}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	// 预置密码到钥匙串，让 Has 返回 true，按钮可点击。
	secrets.seed(storage.SSHSecretRef(srv.ID), "ssh-pwd")
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("复制 SSH 密码"); err != nil {
		t.Fatalf("点击复制：%v", err)
	}
	if !tt.HasText("读取钥匙串失败：用户拒绝了钥匙串访问") {
		t.Errorf("应提示读取失败原因：%q", tt.Texts())
	}
}

// TestServerPagePanelCard 验证面板卡片：添加、保存（写钥匙串、补 scheme）、打开与删除。
func TestServerPagePanelCard(t *testing.T) {
	secrets := &fakeSecrets{}
	opener := &fakeOpener{}
	app, s := testApp(t, config{secrets: secrets, opener: opener})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	sid := srv.ID
	tt := serverPanelsView(t, app, sid)

	if err := tt.Click("添加面板"); err != nil {
		t.Fatalf("添加面板：%v", err)
	}
	d := app.serverCtl.DraftFor(sid)
	if len(d.Panels) != 1 {
		t.Fatalf("应有 1 张面板卡片：%+v", d.Panels)
	}
	// 地址为空时「打开面板」收起：按钮不出现，也不产生打开调用
	if _, ok := tt.Find("打开面板 宝塔面板"); ok {
		t.Fatalf("地址为空时不应显示「打开面板」：%q", tt.Texts())
	}
	if len(opener.calls) != 0 {
		t.Fatalf("地址为空时不应打开，得到 %q", opener.calls)
	}
	// 直接填草稿（多字段表单在测试里不逐个敲键盘）
	pid := d.Panels[0].ID
	d.Panels[0].URL = "1.2.3.4:8888/abc"
	d.Panels[0].Account = "admin"
	d.Panels[0].Password = "panel-pwd"

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ := s.ServerByID(sid)
	if len(got.Panels) != 1 {
		t.Fatalf("面板未落盘：%+v", got.Panels)
	}
	if got.Panels[0].URL != "http://1.2.3.4:8888/abc" {
		t.Errorf("地址应补 scheme：%q", got.Panels[0].URL)
	}
	if want := storage.PanelSecretRef(sid, pid) + "=panel-pwd"; !slices.Contains(secrets.sets, want) {
		t.Errorf("面板密码应写入钥匙串：%q", secrets.sets)
	}

	// 打开面板：走系统浏览器
	if err := tt.Click("打开面板 宝塔面板"); err != nil {
		t.Fatalf("打开面板：%v", err)
	}
	if want := "url:http://1.2.3.4:8888/abc"; !slices.Contains(opener.calls, want) {
		t.Errorf("打开调用为 %q，期望含 %q", opener.calls, want)
	}

	// 移除面板：先确认，只从草稿移除，保存后落盘并清理钥匙串项
	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("更多面板操作 宝塔面板"); err != nil {
		t.Fatalf("打开面板操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除面板"); err != nil {
		t.Fatalf("移除面板：%v", err)
	}
	if !tt.HasText("点「保存」后生效") || len(app.serverCtl.DraftFor(sid).Panels) != 0 {
		t.Fatalf("移除应只改草稿并提示：%+v %q", app.serverCtl.DraftFor(sid).Panels, tt.Texts())
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ = s.ServerByID(sid)
	if len(got.Panels) != 0 {
		t.Errorf("保存后面板应被移除：%+v", got.Panels)
	}
	if !slices.Contains(secrets.deletes, storage.PanelSecretRef(sid, pid)) {
		t.Errorf("被删面板的钥匙串项应被清理：%q", secrets.deletes)
	}
}

// TestServerPagePanelSummary 验证面板默认折叠成一行摘要：类型 · 地址 · 账号，缺项显示灰色占位。
func TestServerPagePanelSummary(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, URL: "https://1.2.3.4:8888/abc", Account: "admin"},
		{ID: "p2", Kind: storage.PanelKind1Panel},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	for _, want := range []string{"宝塔", "https://1.2.3.4:8888/abc", "账号 admin", "1Panel", "未填地址", "未填账号"} {
		if !tt.HasText(want) {
			t.Errorf("摘要行应显示 %q：%q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("面板地址 宝塔面板"); ok {
		t.Errorf("默认应折叠字段区：%q", tt.Texts())
	}
}

// TestServerPagePanelExpandCollapse 验证面板字段区的展开 / 收起，新建的面板默认展开。
func TestServerPagePanelExpandCollapse(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, URL: "http://a", Account: "admin"},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("编辑 宝塔面板"); err != nil {
		t.Fatalf("展开面板：%v", err)
	}
	if !tt.HasText("显示名") || !tt.HasText("面板地址 宝塔面板") {
		t.Fatalf("展开后应显示字段：%q", tt.Texts())
	}
	if err := tt.Click("收起 宝塔面板"); err != nil {
		t.Fatalf("收起面板：%v", err)
	}
	if tt.HasText("面板地址 宝塔面板") {
		t.Errorf("收起后不应显示字段：%q", tt.Texts())
	}

	if err := tt.Click("添加面板"); err != nil {
		t.Fatalf("添加面板：%v", err)
	}
	if !tt.HasText("面板地址 宝塔面板") || !tt.HasText("收起 宝塔面板") {
		t.Errorf("新建面板应默认展开：%q", tt.Texts())
	}
}

// TestServerPagePanelEditPersists 验证展开后编辑字段并随「保存」落盘。
func TestServerPagePanelEditPersists(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, URL: "http://a", Account: "admin"},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("编辑 宝塔面板"); err != nil {
		t.Fatalf("展开面板：%v", err)
	}
	if err := tt.Click("面板显示名 宝塔面板"); err != nil {
		t.Fatalf("聚焦显示名：%v", err)
	}
	tt.Type("现网宝塔")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ := s.ServerByID(srv.ID)
	if len(got.Panels) != 1 || got.Panels[0].Label != "现网宝塔" {
		t.Errorf("显示名未落盘：%+v", got.Panels)
	}
}

// TestServerPagePanelCopyPassword 验证摘要行复制密码：有密码进剪贴板，没有时给出可读提示。
func TestServerPagePanelCopyPassword(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, URL: "http://a", Account: "admin"},
	}})
	secrets.seed(storage.PanelSecretRef(srv.ID, "p1"), "panel-pwd")
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("复制密码 宝塔面板"); err != nil {
		t.Fatalf("复制密码：%v", err)
	}
	if got := app.clipboardText(); got != "panel-pwd" {
		t.Errorf("剪贴板为 %q，期望 panel-pwd", got)
	}
	if !tt.HasText("宝塔面板的密码已复制到剪贴板") {
		t.Errorf("应提示复制成功：%q", tt.Texts())
	}

	// 钥匙串里没有：按钮禁用，点击不应写入剪贴板
	app2, s2 := testApp(t, config{secrets: &fakeSecrets{}})
	srv2 := s2.AddServer(storage.Server{Name: "生产", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT},
	}})
	tt2 := serverPanelsView(t, app2, srv2.ID)
	// 钥匙串里没有：按钮收起，剪贴板不变
	if _, ok := tt2.Find("复制密码 宝塔面板"); ok {
		t.Errorf("钥匙串没有密码时不应显示「复制密码」：%q", tt2.Texts())
	}
	if app2.clipboardText() != "" {
		t.Errorf("未找到时不应写剪贴板：%q", app2.clipboardText())
	}
}

// TestServerPagePanelCopyPasswordDisabledOnCreate 验证新建服务器尚未落盘时，摘要行不出现复制密码。
func TestServerPagePanelCopyPasswordDisabledOnCreate(t *testing.T) {
	secrets := &fakeSecrets{}
	app, _ := testApp(t, config{secrets: secrets})
	tt := serverPanelsView(t, app, "new")

	if err := tt.Click("添加面板"); err != nil {
		t.Fatalf("添加面板：%v", err)
	}
	// 尚未落盘没有钥匙串引用：复制密码收起，也不读写钥匙串
	if _, ok := tt.Find("复制密码 宝塔面板"); ok {
		t.Fatalf("新建未落盘时不应显示「复制密码」：%q", tt.Texts())
	}
	if len(secrets.sets)+len(secrets.deletes) != 0 {
		t.Errorf("新建时不应读写钥匙串：%q %q", secrets.sets, secrets.deletes)
	}
}

// TestServerPageCopyPanelAccount 验证复制面板账号进剪贴板。
func TestServerPageCopyPanelAccount(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, Label: "宝塔", URL: "http://a", Account: "admin"},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("复制账号 宝塔"); err != nil {
		t.Fatalf("点击复制账号：%v", err)
	}
	if got := tt.Clipboard(); got != "admin" {
		t.Errorf("剪贴板为 %q，期望 admin", got)
	}
	if !tt.HasText("宝塔的账号已复制到剪贴板") {
		t.Errorf("应提示复制成功：%q", tt.Texts())
	}
}

// TestServerPageNotes 验证备注文本区随保存落盘。
func TestServerPageNotes(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("服务器备注"); err != nil {
		t.Fatalf("聚焦备注：%v", err)
	}
	tt.Type("面板入口在 8888")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ := s.ServerByID(srv.ID)
	if got.Notes != "面板入口在 8888" {
		t.Errorf("备注未落盘：%q", got.Notes)
	}
}

// TestServerPageSecretsUnsupported 验证不支持钥匙串时密码控件降级。
func TestServerPageSecretsUnsupported(t *testing.T) {
	secrets := &fakeSecrets{unsupported: true}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(storage.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if !tt.HasText("当前平台不支持系统钥匙串，密码请用系统工具管理") {
		t.Fatalf("应说明平台限制：%q", tt.Texts())
	}
	// 复制 / 清除收起：不支持钥匙串时不放失效按钮
	if _, ok := tt.Find("复制 SSH 密码"); ok {
		t.Fatalf("不支持钥匙串时不应显示「复制密码」：%q", tt.Texts())
	}
	if _, ok := tt.Find("清除 SSH 密码"); ok {
		t.Fatalf("不支持钥匙串时不应显示「清除密码」：%q", tt.Texts())
	}
	if len(secrets.sets)+len(secrets.deletes) != 0 {
		t.Errorf("不支持时不应调用钥匙串：%q %q", secrets.sets, secrets.deletes)
	}
	// 输入框禁用：输入不进入草稿
	if err := tt.Click("输入 SSH 密码"); err != nil {
		t.Fatalf("点击密码输入：%v", err)
	}
	tt.Type("x")
	if got := app.serverCtl.DraftFor(srv.ID).SSHPassword; got != "" {
		t.Errorf("禁用时输入不应进入草稿，得到 %q", got)
	}
}

// TestServerPageMissing 验证路由指向已删除的服务器时显示不存在页。
func TestServerPageMissing(t *testing.T) {
	app, _ := testApp(t, config{})
	app.router.Push(serverRoute("不存在"))
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("服务器不存在或已被移除") {
		t.Errorf("应显示服务器不存在页：%q", tt.Texts())
	}
}
