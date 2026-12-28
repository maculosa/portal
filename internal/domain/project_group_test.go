// 文件：internal/domain/project_group_test.go
// 功能：项目内三类分组的规范化、新建、重命名、解散、指派与保留名/重名错误规则测试。
// 作者：Portal
// 日期：2026-12-28

package domain

import (
	"reflect"
	"testing"
)

func TestNormalizeProjectGroup(t *testing.T) {
	cases := map[string]string{
		"":             "",
		"   ":          "",
		" 开发 ":         "开发",
		UngroupedTitle: "",
		" 未分组  ":       "",
	}
	for in, want := range cases {
		if got := NormalizeProjectGroup(in); got != want {
			t.Errorf("NormalizeProjectGroup(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTaskGroupCRUDAndMembers(t *testing.T) {
	p := Project{
		TaskGroups: []string{"开发", " 空组 ", "未分组", ""},
		Tasks: []Task{
			{ID: "t1", Name: "编译", Group: "开发"},
			{ID: "t2", Name: "自测", Group: " 测试 "}, // 未注册但成员在用，应并入分组名
			{ID: "t3", Name: "杂事", Group: "  "},
		},
	}
	if got, want := p.TaskGroupNames(), []string{"开发", "测试", "空组"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("TaskGroupNames = %v, want %v", got, want)
	}

	// 新建分组：保留已有空组，拒绝空名、保留名和仅成员使用的组名。
	if err := p.CreateTaskGroup(" 部署 "); err != nil {
		t.Fatalf("新建合法分组失败：%v", err)
	}
	for _, bad := range []string{"", "  ", "未分组", " 开发 ", "测试", "部署"} {
		if err := p.CreateTaskGroup(bad); err == nil {
			t.Errorf("新建非法/重名分组 %q 应报错", bad)
		}
	}

	// 重命名同步成员；同名无操作；不存在/重名/保留名报错。
	if err := p.RenameTaskGroup("开发", "研发"); err != nil {
		t.Fatalf("重命名失败：%v", err)
	}
	if p.Tasks[0].Group != "研发" {
		t.Errorf("重命名后任务 t1 分组应同步为研发，实际 %q", p.Tasks[0].Group)
	}
	if !containsGroup(p.TaskGroups, "研发") || containsGroup(p.TaskGroups, "开发") {
		t.Errorf("注册表应替换为研发：%v", p.TaskGroups)
	}
	if err := p.RenameTaskGroup("研发", " 研发 "); err != nil {
		t.Errorf("新旧规范化后相同应无操作成功：%v", err)
	}
	for _, tc := range [][2]string{
		{"不存在组", "新名"}, {"研发", "空组"}, {"研发", ""}, {"研发", "未分组"}, {"", "新名"},
	} {
		if err := p.RenameTaskGroup(tc[0], tc[1]); err == nil {
			t.Errorf("重命名 %v 应报错", tc)
		}
	}
	// 对只存在于成员上的未注册组重命名，也应写入注册表并同步成员。
	if err := p.RenameTaskGroup("测试", "质量"); err != nil {
		t.Fatalf("重命名未注册成员分组：%v", err)
	}
	if p.Tasks[1].Group != "质量" || !containsGroup(p.TaskGroups, "质量") {
		t.Errorf("未注册组重命名应补入注册表并同步成员：%+v", p.TaskGroups)
	}

	// 指派：未知 ID 报错；指派新分组自动登记注册表；指派「未分组」清空 Group。
	if err := p.AssignTaskGroup("missing", "研发"); err == nil {
		t.Error("指派不存在的任务应报错")
	}
	if err := p.AssignTaskGroup("t3", " 研发 "); err != nil {
		t.Fatalf("指派任务分组：%v", err)
	}
	if p.Tasks[2].Group != "研发" {
		t.Errorf("t3 应指派到研发：%q", p.Tasks[2].Group)
	}
	if err := p.AssignTaskGroup("t2", "临时组"); err != nil || !containsGroup(p.TaskGroups, "临时组") {
		t.Errorf("指派新分组应顺手加入注册表：%v %v", p.TaskGroups, err)
	}
	if err := p.AssignTaskGroup("t2", UngroupedTitle); err != nil || p.Tasks[1].Group != "" {
		t.Errorf("指派未分组应清空 Group：%q %v", p.Tasks[1].Group, err)
	}

	// 解散：清空成员 Group 且不删除任务；空组也可解散。
	beforeTasks := len(p.Tasks)
	if !p.DissolveTaskGroup("研发") {
		t.Error("解散存在的分组应返回 true")
	}
	if p.DissolveTaskGroup("研发") {
		t.Error("重复解散已不存在的分组应返回 false")
	}
	if p.DissolveTaskGroup(UngroupedTitle) {
		t.Error("未分组不能被解散")
	}
	if len(p.Tasks) != beforeTasks {
		t.Fatalf("解散绝不能删除任务：%d -> %d", beforeTasks, len(p.Tasks))
	}
	if containsGroup(p.TaskGroups, "研发") {
		t.Errorf("解散后注册表不应含研发：%v", p.TaskGroups)
	}
	for _, task := range p.Tasks {
		if NormalizeProjectGroup(task.Group) == "研发" {
			t.Errorf("解散后仍有成员属于研发：%+v", task)
		}
	}
	if !p.DissolveTaskGroup("空组") || containsGroup(p.TaskGroups, "空组") {
		// 空组存在于注册表，第一次调用应返回 true；上面刚执行完第一次再判断会错。
		t.Errorf("空组应从注册表移除：%v", p.TaskGroups)
	}
}

func TestDissolveEmptyRegisteredGroup(t *testing.T) {
	p := Project{TaskGroups: []string{"空组"}}
	if !p.DissolveTaskGroup("空组") {
		t.Fatal("注册表里的空组应能被解散并返回 true")
	}
	if len(p.TaskGroups) != 0 {
		t.Fatalf("空组应从注册表移除：%v", p.TaskGroups)
	}
}

func TestServerAndAccountProjectGroups(t *testing.T) {
	p := Project{
		Servers: []ProjectServer{{ServerID: "s1", Group: "生产"}, {ServerID: "s2", Group: "  "}},
		Accounts: []ProjectAccount{
			{AccountID: "a1", Group: "工作"},
			{AccountID: "a2", Group: "工作"},
		},
	}
	if got := p.ServerGroupNames(); !reflect.DeepEqual(got, []string{"生产"}) {
		t.Fatalf("ServerGroupNames: %v", got)
	}
	if err := p.CreateServerGroup("测试机"); err != nil {
		t.Fatal(err)
	}
	if err := p.CreateServerGroup("生产"); err == nil {
		t.Error("服务器分组重名应报错")
	}
	if err := p.CreateServerGroup("未分组"); err == nil {
		t.Error("服务器分组不能用保留名")
	}
	if err := p.RenameServerGroup("生产", "正式"); err != nil || p.Servers[0].Group != "正式" {
		t.Fatalf("服务器分组重命名失败：%v", err)
	}
	if err := p.RenameServerGroup("缺失", "x"); err == nil {
		t.Error("重命名不存在的服务器分组应报错")
	}
	if err := p.AssignServerGroup("s2", "测试机"); err != nil || p.Servers[1].Group != "测试机" {
		t.Fatalf("指派服务器引用分组：%v", err)
	}
	if err := p.AssignServerGroup("missing", "正式"); err == nil {
		t.Error("指派不存在的服务器引用应报错")
	}
	if !p.DissolveProjectServerGroup("正式") || len(p.Servers) != 2 || p.Servers[0].Group != "" {
		t.Errorf("解散服务器分组不应删除引用：%+v", p.Servers)
	}

	// 账号引用分组与全局 Account.Group 完全隔离。
	globalAcc := Account{ID: "a1", Group: "全局组"}
	if got := p.AccountGroupNames(); !reflect.DeepEqual(got, []string{"工作"}) {
		t.Fatalf("AccountGroupNames: %v", got)
	}
	if err := p.CreateAccountGroup("测试环境"); err != nil {
		t.Fatal(err)
	}
	if err := p.CreateAccountGroup("测试环境"); err == nil {
		t.Error("账号分组重名应报错")
	}
	if err := p.RenameAccountGroup("工作", "客户"); err != nil {
		t.Fatal(err)
	}
	if p.Accounts[0].Group != "客户" || p.Accounts[1].Group != "客户" {
		t.Errorf("重命名应同步所有引用：%+v", p.Accounts)
	}
	if err := p.AssignAccountGroup("a1", "测试环境"); err != nil || p.Accounts[0].Group != "测试环境" {
		t.Fatalf("指派账号引用分组：%v", err)
	}
	if err := p.AssignAccountGroup("missing", "客户"); err == nil {
		t.Error("指派不存在的账号引用应报错")
	}
	if !p.DissolveProjectAccountGroup("客户") || len(p.Accounts) != 2 {
		t.Errorf("解散项目账号分组不应删除引用：%+v", p.Accounts)
	}
	if globalAcc.Group != "全局组" {
		t.Errorf("项目分组操作绝不能改全局 Account.Group：%q", globalAcc.Group)
	}
	if err := p.RenameAccountGroup("测试环境", "其他"); err != nil || p.Accounts[0].Group != "其他" {
		t.Errorf("重命名剩余分组：%v", err)
	}
	if err := p.CreateAccountGroup("冲突组"); err != nil {
		t.Fatal(err)
	}
	if err := p.RenameAccountGroup("其他", "冲突组"); err == nil {
		t.Error("账号分组重命名撞名应报错")
	}
	if err := p.RenameAccountGroup("冲突组", "未分组"); err == nil {
		t.Error("账号分组重命名为保留名应报错")
	}
	// 验证指定 ID 指派注册表不重复追加已有组。
	if err := p.AssignAccountGroup("a2", "客户"); err != nil {
		t.Fatal(err)
	}
	countClient := 0
	for _, g := range p.AccountGroups {
		if g == "客户" {
			countClient++
		}
	}
	if countClient != 1 {
		t.Errorf("指派已有注册分组不应重复写入注册表：%v", p.AccountGroups)
	}
}
