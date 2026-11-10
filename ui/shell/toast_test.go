package shell

import (
	"testing"

	"cc.banmao.portal/portal/internal/ui/widget"
)

// TestToastKindNames 校验三类提示与 ui.Toast.Type 的映射，以及色标的无障碍名。
func TestToastKindNames(t *testing.T) {
	cases := []struct {
		kind  toastKind
		typ   string
		label string
	}{
		{toastInfo, "", "提示"},
		{toastSuccess, "success", "成功"},
		{toastWarning, "warning", "警告"},
		{toastError, "error", "错误"},
	}
	for _, tc := range cases {
		if got := tc.kind.typeName(); got != tc.typ {
			t.Errorf("%d.typeName() = %q，期望 %q", tc.kind, got, tc.typ)
		}
		if got := widget.ToastTypeLabel(tc.typ); got != tc.label {
			t.Errorf("ToastTypeLabel(%q) = %q，期望 %q", tc.typ, got, tc.label)
		}
	}
}

// TestNotifyKindChannels 校验各通知入口写入的类型，以及主窗口与设置窗口互不覆盖。
func TestNotifyKindChannels(t *testing.T) {
	app, _ := testApp(t, config{})

	app.notifyError("保存失败")
	if app.pending != "保存失败" || app.pendingKind != toastError {
		t.Fatalf("notifyError 应写入错误类型：%q / %v", app.pending, app.pendingKind)
	}

	app.notifySuccess("已保存")
	if app.pendingKind != toastSuccess {
		t.Fatalf("notifySuccess 应写入成功类型：%v", app.pendingKind)
	}

	app.notifyWarn("已恢复，但用的是旧备份")
	if app.pendingKind != toastWarning {
		t.Fatalf("notifyWarn 应写入警告类型：%v", app.pendingKind)
	}

	// 带按钮的提示按成功处理，且与主窗口的纯文本提示共用一条通道。
	app.notifyAction("已导出", "打开所在文件夹", func() {})
	if app.pendingKind != toastSuccess || app.pendingAction == "" {
		t.Fatalf("notifyAction 应写入成功类型并保留按钮：%v / %q", app.pendingKind, app.pendingAction)
	}

	// 设置窗口单独一条通道，不应覆盖主窗口待显示的提示。
	app.notifySettingsError("备份失败")
	if app.settingsPendingKind != toastError || app.pending != "已导出" {
		t.Fatalf("设置窗口的提示不应覆盖主窗口：%q / %q", app.pending, app.settingsPending)
	}
}
