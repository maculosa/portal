// 文件：view_test.go
// 功能：服务器页签纯展示函数的单元测试：部署状态文案、引用行状态与阶段名。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/remotestate"
)

// TestDeployStatusText 验证部署状态文案覆盖未部署、进行中、成功、失败与启动失败。
func TestDeployStatusText(t *testing.T) {
	if got := DeployStatusText(nil); got != "未部署" {
		t.Errorf("未部署时文案应为「未部署」，得到 %q", got)
	}

	now := time.Now()
	running := &remotestate.DeployRun{Status: exec.StatusRunning, Step: remotestate.StepSync, Started: now}
	if got := DeployStatusText(running); !strings.Contains(got, "部署中：上传…") {
		t.Errorf("进行中文案应含阶段名，得到 %q", got)
	}

	done := &remotestate.DeployRun{
		Status: exec.StatusExited, Step: remotestate.StepDone, Started: now, Ended: now.Add(2 * time.Second),
	}
	if got := DeployStatusText(done); !strings.Contains(got, "部署成功 · ") {
		t.Errorf("成功文案应含耗时，得到 %q", got)
	}

	startErr := &remotestate.DeployRun{Status: exec.StatusFailed, Err: "启动失败：构建"}
	if got := DeployStatusText(startErr); !strings.Contains(got, "部署失败：启动失败：构建") {
		t.Errorf("启动失败文案应带原因，得到 %q", got)
	}

	exitErr := &remotestate.DeployRun{
		Status: exec.StatusFailed, Step: remotestate.StepBuild, Code: 1, Started: now, Ended: now,
	}
	if got := DeployStatusText(exitErr); !strings.Contains(got, "部署失败：构建（退出码 1）") {
		t.Errorf("退出码失败文案应含阶段与退出码，得到 %q", got)
	}
}

// TestRemoteRowStatus 验证引用列表行的状态说明：失效引用、连接失败与空闲。
func TestRemoteRowStatus(t *testing.T) {
	if got := remoteRowStatus(false, nil); got != "引用已失效，可一键清理" {
		t.Errorf("失效引用提示不符：%q", got)
	}
	if got := remoteRowStatus(true, nil); got != "" {
		t.Errorf("空闲时不应显示状态，得到 %q", got)
	}

	now := time.Now()
	run := &exec.Run{Status: exec.StatusExited, Code: 255, Started: now, Ended: now.Add(time.Second)}
	if got := remoteRowStatus(true, run); !strings.Contains(got, "连接失败 · ") {
		t.Errorf("连接失败文案应单独标注，得到 %q", got)
	}
}

// TestDeployStepLabel 验证阶段标识还原为中文名，未知标识原样返回。
func TestDeployStepLabel(t *testing.T) {
	cases := map[string]string{
		"build":    "构建",
		"health":   "健康检查",
		"rollback": "回滚",
		"unknown":  "unknown",
	}
	for key, want := range cases {
		if got := deployStepLabel(key); got != want {
			t.Errorf("阶段 %q 的文案应为 %q，得到 %q", key, want, got)
		}
	}
}
