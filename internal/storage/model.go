// Package storage 定义 Portal 自身数据的持久化：portal.json 与各类独立历史文件。
// 领域模型（Project、Server、Task、Settings 等）在 internal/domain 包，本包只负责读写。
//
// 所有方法都必须从主线程调用（与视图同一线程），因此内部不加锁。
package storage

import "cc.banmao.portal/portal/internal/domain"

// newDocument 返回带默认值的空文档。
func newDocument() domain.Document {
	return domain.Document{
		Version:  domain.Version,
		Settings: domain.Settings{Editor: "code"},
		Projects: []domain.Project{},
		Servers:  []domain.Server{},
		Accounts: []domain.Account{},
	}
}
