// 文件：deployplan.go
// 功能：部署预检的项目/服务器解析与共享计划构造。
// 作者：Portal
// 日期：2026-12-05

package service

import (
	"fmt"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/deploy"
	"cc.banmao.portal/portal/internal/domain"
)

// ResolveServer 按 ID 或唯一名称定位服务器。
//
// 参数：
//   - ref：服务器 ID 或名称。
//
// 返回：服务器指针；不存在或名称重复时返回明确错误。
func (c *Core) ResolveServer(ref string) (*domain.Server, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("服务器不能为空")
	}
	if server, ok := c.store.ServerByID(ref); ok {
		return server, nil
	}
	servers := c.store.Servers()
	var match *domain.Server
	nameMatches := 0
	for i := range servers {
		if servers[i].Name != ref {
			continue
		}
		nameMatches++
		match = &servers[i]
	}
	if nameMatches == 0 {
		return nil, fmt.Errorf("服务器不存在：%s", ref)
	}
	if nameMatches > 1 {
		return nil, fmt.Errorf("服务器名称 %q 不唯一，请使用服务器 ID", ref)
	}
	return match, nil
}

// NewDeployPlan 解析项目与服务器引用并构造部署计划。
// 本函数不访问网络、不执行命令、不读取 Git，也不修改 Store。
//
// 参数：
//   - projectRef：项目 ID 或唯一名称；
//   - serverRef：服务器 ID 或唯一名称；
//   - at：release 目录使用的发布时刻。
//
// 返回：共享部署计划；项目/服务器不存在、重名、未引用或目标配置非法时返回错误。
func (c *Core) NewDeployPlan(projectRef, serverRef string, at time.Time) (*deploy.Plan, error) {
	project, err := c.findProject(projectRef)
	if err != nil {
		return nil, err
	}
	server, err := c.ResolveServer(serverRef)
	if err != nil {
		return nil, err
	}
	ref, ok := deploy.ProjectRefOf(project, server.ID)
	if !ok {
		return nil, fmt.Errorf("项目 %s 没有引用服务器 %s", project.Name, server.Name)
	}
	return deploy.NewPlan(project, server, ref, at)
}
