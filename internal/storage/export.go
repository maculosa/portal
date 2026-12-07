package storage

import (
	"cc.banmao.portal/portal/internal/domain"
	"encoding/json"
	"slices"
	"time"
)

// 导出格式的标识与版本：写入导出文件的 format / version 字段。
// 它独立于 portal.json 的 Version，形状变化时递增。
const (
	// ExportFormatServers 是服务器导出文件的 format 值。
	ExportFormatServers = "portal-servers"
	// ExportFormatAccounts 是账号导出文件的 format 值。
	ExportFormatAccounts = "portal-accounts"
	// ExportFormatHistory 是任务运行历史导出文件的 format 值。
	ExportFormatHistory = "portal-history"
	// ExportVersion 是当前导出格式版本。
	ExportVersion = 1
)

// SecretLookup 按钥匙串引用名读取密码（生产注入 platform.SecretStore.Get）。
// 返回错误（含「没有这一项」）或空密码都按「读不到」处理：该项留空并计数。
type SecretLookup func(ref string) (string, error)

// ExportResult 是一次导出的产物与统计。
type ExportResult struct {
	// Data 是 JSON 文本（两空格缩进 + 末尾换行），可直接写入文件。
	Data []byte
	// Count 是导出的条目数（服务器台数或账号个数）。
	Count int
	// MissingSecrets 是未读到的密码项数（含从未设置过的）。
	MissingSecrets int
}

// ServersDoc 是服务器导出文件的根结构（format = portal-servers）。
type ServersDoc struct {
	// Format 固定为 ExportFormatServers，供消费方识别文件类型。
	Format string `json:"format"`
	// Version 是导出格式版本（ExportVersion）。
	Version int `json:"version"`
	// ExportedAt 是导出时间。
	ExportedAt time.Time `json:"exportedAt"`
	// IncludeSecrets 表明文件里是否带明文密码。
	IncludeSecrets bool `json:"includeSecrets"`
	// Servers 是导出的服务器清单，顺序与库内一致。
	Servers []ServerExport `json:"servers"`
}

// ServerExport 是一台服务器的导出投影：库内字段原样嵌入（Server 没有
// 内部字段），勾选「包含密码」时附上 secrets。
type ServerExport struct {
	domain.Server
	// Secrets 是这台服务器读到的明文密码；一台都没读到时为 nil（省略）。
	Secrets *ServerSecrets `json:"secrets,omitempty"`
}

// ServerSecrets 是一台服务器导出的明文密码。
type ServerSecrets struct {
	// SSH 是 SSH 密码；读不到或未设置时为空（省略）。
	SSH string `json:"ssh,omitempty"`
	// Panels 是面板密码，键为面板的稳定 ID（与 panels[].id 对应）。
	Panels map[string]string `json:"panels,omitempty"`
}

// AccountsDoc 是账号导出文件的根结构（format = portal-accounts）。
type AccountsDoc struct {
	// Format 固定为 ExportFormatAccounts，供消费方识别文件类型。
	Format string `json:"format"`
	// Version 是导出格式版本（ExportVersion）。
	Version int `json:"version"`
	// ExportedAt 是导出时间。
	ExportedAt time.Time `json:"exportedAt"`
	// IncludeSecrets 表明文件里是否带明文密码。
	IncludeSecrets bool `json:"includeSecrets"`
	// Accounts 是导出的账号清单，顺序与库内一致。
	Accounts []AccountExport `json:"accounts"`
}

// AccountExport 是一个账号的导出投影。这里显式列字段而不嵌入 Account：
// 凭据里的 SecretRef 是 v1 迁移的内部细节（旧钥匙串引用名），不应出现在导出文件里。
type AccountExport struct {
	// ID 是账号的稳定标识（供日后导入还原引用）。
	ID string `json:"id"`
	// Name 是服务名。
	Name string `json:"name"`
	// URL 是域名或地址，可为空。
	URL string `json:"url,omitempty"`
	// Credentials 是登录凭据；勾选「包含密码」时每条附 password。
	Credentials []CredentialExport `json:"credentials,omitempty"`
	// ServerID 是关联服务器的稳定标识，可为空。
	ServerID string `json:"serverId,omitempty"`
	// Group 是账号管理侧栏的分组名，未分组时省略。
	Group string `json:"group,omitempty"`
	// PinnedAt 是置顶时间，未置顶时省略。
	PinnedAt time.Time `json:"pinnedAt,omitzero"`
}

// CredentialExport 是一条登录凭据的导出投影。
type CredentialExport struct {
	// ID 是凭据的稳定标识。
	ID string `json:"id"`
	// Account 是登录账号，可为空。
	Account string `json:"account,omitempty"`
	// Notes 是一句话备注，可为空。
	Notes string `json:"notes,omitempty"`
	// Password 是明文密码，仅勾选「包含密码」且读到时有值。
	Password string `json:"password,omitempty"`
}

// ServerSnapshot 返回服务器库的深拷贝，供后台导出期间脱离 Store 的可变状态。
// 调用方可以在主线程取得快照后交给后台协程；后续增删服务器、面板或标签不会影响快照。
//
// 返回：与当前库内容独立的服务器切片。
func (s *Store) ServerSnapshot() []domain.Server {
	servers := slices.Clone(s.doc.Servers)
	for i := range servers {
		servers[i].Panels = slices.Clone(servers[i].Panels)
		servers[i].Tags = slices.Clone(servers[i].Tags)
	}
	return servers
}

// AccountSnapshot 返回账号库的深拷贝，供后台导出期间脱离 Store 的可变状态。
// 凭据切片一并复制，后续编辑账号不会改写已取得的快照。
//
// 返回：与当前库内容独立的账号切片。
func (s *Store) AccountSnapshot() []domain.Account {
	accounts := slices.Clone(s.doc.Accounts)
	for i := range accounts {
		accounts[i].Credentials = slices.Clone(accounts[i].Credentials)
	}
	return accounts
}

// ExportServers 构建服务器导出文档。
//
// includeSecrets 为真时逐项读取 SSH 与面板密码（引用名见 SSHSecretRef /
// PanelSecretRef）；读不到的项留空并计入 MissingSecrets，导出继续。
// includeSecrets 为假时不调用 lookup，MissingSecrets 为 0。
// 只在序列化失败时返回错误（正常结构不会失败）。
func (s *Store) ExportServers(includeSecrets bool, lookup SecretLookup) (ExportResult, error) {
	return ExportServersFrom(s.doc.Servers, includeSecrets, lookup)
}

// ExportServersFrom 根据服务器快照构建导出文档。
// 调用方应通过 ServerSnapshot 取得独立数据，再在后台读取密码与序列化。
//
// 参数：
//   - servers：导出使用的服务器快照；
//   - includeSecrets：是否读取并写入明文密码；
//   - lookup：按引用名读取密码的函数，可为 nil（视为全部读不到）。
//
// 返回：导出数据与统计；JSON 序列化失败时返回错误。
func ExportServersFrom(servers []domain.Server, includeSecrets bool, lookup SecretLookup) (ExportResult, error) {
	res := ExportResult{Count: len(servers)}
	doc := ServersDoc{
		Format:         ExportFormatServers,
		Version:        ExportVersion,
		ExportedAt:     time.Now(),
		IncludeSecrets: includeSecrets,
		Servers:        make([]ServerExport, 0, len(servers)),
	}
	for _, srv := range servers {
		item := ServerExport{Server: srv}
		if includeSecrets {
			secrets, missing := readServerSecrets(srv, lookup)
			item.Secrets = secrets
			res.MissingSecrets += missing
		}
		doc.Servers = append(doc.Servers, item)
	}
	return finishExport(doc, res)
}

// ExportAccounts 构建账号导出文档。
//
// includeSecrets 为真时逐条读取凭据密码（引用名见 Credential.SecretRefName）；
// 读不到的项留空并计入 MissingSecrets，导出继续。
// includeSecrets 为假时不调用 lookup，MissingSecrets 为 0。
func (s *Store) ExportAccounts(includeSecrets bool, lookup SecretLookup) (ExportResult, error) {
	return ExportAccountsFrom(s.doc.Accounts, includeSecrets, lookup)
}

// ExportAccountsFrom 根据账号快照构建导出文档。
// 调用方应通过 AccountSnapshot 取得独立数据，再在后台读取密码与序列化。
//
// 参数：
//   - accounts：导出使用的账号快照；
//   - includeSecrets：是否读取并写入明文密码；
//   - lookup：按引用名读取密码的函数，可为 nil（视为全部读不到）。
//
// 返回：导出数据与统计；JSON 序列化失败时返回错误。
func ExportAccountsFrom(accounts []domain.Account, includeSecrets bool, lookup SecretLookup) (ExportResult, error) {
	res := ExportResult{Count: len(accounts)}
	doc := AccountsDoc{
		Format:         ExportFormatAccounts,
		Version:        ExportVersion,
		ExportedAt:     time.Now(),
		IncludeSecrets: includeSecrets,
		Accounts:       make([]AccountExport, 0, len(accounts)),
	}
	for _, acc := range accounts {
		item := AccountExport{
			ID:       acc.ID,
			Name:     acc.Name,
			URL:      acc.URL,
			ServerID: acc.ServerID,
			Group:    acc.Group,
			PinnedAt: acc.PinnedAt,
		}
		for _, cred := range acc.Credentials {
			ce := CredentialExport{ID: cred.ID, Account: cred.Account, Notes: cred.Notes}
			if includeSecrets {
				if pwd, ok := readSecret(lookup, cred.SecretRefName()); ok {
					ce.Password = pwd
				} else {
					res.MissingSecrets++
				}
			}
			item.Credentials = append(item.Credentials, ce)
		}
		doc.Accounts = append(doc.Accounts, item)
	}
	return finishExport(doc, res)
}

// readServerSecrets 读取一台服务器的 SSH 与各面板密码。
// 返回的 Secrets 在一项都没读到时为 nil；missing 是未读到的项数。
func readServerSecrets(srv domain.Server, lookup SecretLookup) (*ServerSecrets, int) {
	out := ServerSecrets{}
	missing := 0
	if pwd, ok := readSecret(lookup, domain.SSHSecretRef(srv.ID)); ok {
		out.SSH = pwd
	} else {
		missing++
	}
	for _, p := range srv.Panels {
		pwd, ok := readSecret(lookup, domain.PanelSecretRef(srv.ID, p.ID))
		if !ok {
			missing++
			continue
		}
		if out.Panels == nil {
			out.Panels = make(map[string]string, len(srv.Panels))
		}
		out.Panels[p.ID] = pwd
	}
	if out.SSH == "" && len(out.Panels) == 0 {
		return nil, missing
	}
	return &out, missing
}

// readSecret 经 lookup 读取一项密码；lookup 为 nil、返回错误或空密码都视为读不到。
func readSecret(lookup SecretLookup, ref string) (string, bool) {
	if lookup == nil {
		return "", false
	}
	pwd, err := lookup(ref)
	if err != nil || pwd == "" {
		return "", false
	}
	return pwd, true
}

// finishExport 把导出文档序列化为可写入文件的 JSON 文本（缩进 + 末尾换行）。
func finishExport(doc any, res ExportResult) (ExportResult, error) {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportResult{}, err
	}
	res.Data = append(data, '\n')
	return res, nil
}
