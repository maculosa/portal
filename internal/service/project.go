// 文件：project.go
// 功能：定义 service 层的单核心结构体 Core，持持久化入口与平台句柄，
//       按域分文件挂用例方法（backup / update / project / task / deploy / vault）。
// 作者：Portal
// 日期：2026-11-10

// Package service 是 Portal 的用例编排层：向上为 UI 层提供业务操作，
// 向下组合 storage 与 platform 的能力。本层只返回 error，不触碰任何 UI 状态
// （提示、确认框、路由均由 UI 层在拿到结果后处理）。
package service

import (
	"errors"
	"os"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
)

// ErrNotDirectory 表示路径不存在或不是目录，不能添加为项目。
var ErrNotDirectory = errors.New("service: 不是有效的目录")

// Core 是 service 层的单核心结构体：所有用例方法挂在 *Core 上，按域拆分到
// backup.go、update.go、project.go、task.go、deploy.go、vault.go 等文件。
//
// 成员变量：
//   - store：数据与持久化入口（portal.json / 历史文件）；
//   - updateCheck：「检查更新」入口；nil 表示未接入（见 update.go）。
type Core struct {
	store       *storage.Store
	updateCheck func()
}

// New 构造 Core。
//
// 参数：
//   - store：已加载的数据存储（由 UI 层或 main 装配时传入）。
//
// 返回：组装好的 Core 实例。
func New(store *storage.Store) *Core {
	return &Core{store: store}
}

// Store 返回底层数据存储，供需要直接读写的调用方使用。
//
// 返回：Core 持有的 storage.Store。
func (c *Core) Store() *storage.Store {
	return c.store
}

// AddProject 校验目录、去重并追加项目到清单（只改内存，落盘由调用方 persist）。
//
// 参数：
//   - path：项目目录路径。
//
// 返回：
//   - 新增的项目；
//   - 路径不存在或不是目录时为 ErrNotDirectory；
//   - 路径已在清单中时为 storage.ErrDuplicatePath（调用方可用 ByPath 找回已有项目）。
func (c *Core) AddProject(path string) (*domain.Project, error) {
	fi, err := os.Stat(path)
	if err != nil || !fi.IsDir() {
		return nil, ErrNotDirectory
	}
	return c.store.Add(path, "")
}

// RemoveProject 从清单移除项目；未找到返回 false（历史清理由调用方按需执行）。
//
// 参数：
//   - id：项目 ID。
//
// 返回：项目存在并已移除时为 true。
func (c *Core) RemoveProject(id string) bool {
	return c.store.Remove(id)
}

// RemoveProjectRuns 清理某项目的全部任务运行历史。
//
// 参数：
//   - projectID：项目 ID。
//
// 返回：清理的记录条数。
func (c *Core) RemoveProjectRuns(projectID string) int {
	return c.store.RemoveProjectRuns(projectID)
}

// RemoveProjectDeploys 清理某项目的全部部署历史。
//
// 参数：
//   - projectID：项目 ID。
//
// 返回：清理的记录条数。
func (c *Core) RemoveProjectDeploys(projectID string) int {
	return c.store.RemoveProjectDeploys(projectID)
}

// TouchProject 记录项目最近打开时间；未找到返回 false（落盘由调用方 persist）。
//
// 参数：
//   - id：项目 ID。
//
// 返回：项目存在并已记录时为 true。
func (c *Core) TouchProject(id string) bool {
	return c.store.Touch(id)
}
