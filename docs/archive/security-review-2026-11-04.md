# Portal 安全审计报告

- 审计日期：2026-11-04
- 审计范围：仓库内全部 Go 源码（`core/`、`store/`、`ui/shell/`、`main.go`），不含 `*_test.go`、文档与构建产物
- 审计方式：静态数据流分析（输入来源 → 汇点）+ 一处运行时验证
- 威胁模型：单用户 macOS 本地应用；外部不可信输入为「云端备份/恢复数据」「用户打开的项目目录内容」「文件选择器返回的路径」

## 一、结论

| 编号 | 严重度 | 问题 | 状态 |
|---|---|---|---|
| 1 | 高 | 项目探测会执行恶意仓库自带 git 配置中的 `core.fsmonitor`，形成自动远程代码执行 | 已修复 |
| 2 | 低 | 恢复备份未校验 `credentials[].secretRef`，可让账号密码指向钥匙串中的主密码/坚果云密码 | 已修复 |

另有 3 条硬化建议与 2 条既定设计取舍，见第四、五节。

## 二、发现

| # | 类别 | 标题 | 严重度 | 置信度 | 证据（来源 → 汇点） | 建议 | 位置 |
|---|---|---|---|---|---|---|---|
| 1 | os_command_injection | 项目自动探测执行仓库本地 git 配置的钩子 | 高 | 0.90 | 用户添加/打开的项目目录（`AddProject` → `openProject` → `startProbe`）→ `Prober.Probe` → `git -C <dir> status --porcelain` → git 执行该仓库 `.git/config` 中的 `core.fsmonitor` 所指向的可执行文件（无需用户再点任何“运行/信任”动作） | 探测类 git 调用应显式屏蔽来自仓库配置的执行入口（把 `core.fsmonitor` 覆盖为关闭，并只使用只读查询），或换用不触发 fsmonitor 的方式判断工作区是否有改动；同时不要在没有用户确认的情况下对刚加入的目录执行 `git status` | [probe.go](file:///Users/macmini/GolandProjects/my-app/core/probe.go#L95-L121) |
| 2 | sensitive_data_exposure | 备份恢复的凭据引用名未做范围校验 | 低 | 0.82 | 云端备份中的 `accounts[].credentials[].secretRef`（`Restore` 原样接受，`applyDefaults` 不清洗）→ `Credential.SecretRefName()` 直接返回该值 → `SecretRouter.Get(ref)` → 钥匙串读取 → 账号页“复制密码”把结果写入剪贴板 / 导出时写入文件 | 恢复时只接受符合 `project:<项目ID>:account:<凭据ID>` 形态的旧引用名，其余一律清空并改写为 `account:<凭据ID>`；或在密码路由层校验引用名前缀，拒绝 `vault:`、`nutstore:` 这类内部条目被业务字段引用 | [secretref.go](file:///Users/macmini/GolandProjects/my-app/store/secretref.go#L21-L26)、[backup.go](file:///Users/macmini/GolandProjects/my-app/store/backup.go#L177-L199)、[secret_router.go](file:///Users/macmini/GolandProjects/my-app/core/secret_router.go#L80-L92) |

### 发现 1 细节

触发链：

1. [actions.go](file:///Users/macmini/GolandProjects/my-app/ui/shell/actions.go#L85) 中 `openProject` 无条件调用 `startProbe`；[overview.go](file:///Users/macmini/GolandProjects/my-app/ui/shell/overview.go#L30) 首次进入项目页也会自动探测。用户拖入文件夹、从选择器添加项目、或打开最近项目都会触发。
2. [probe.go](file:///Users/macmini/GolandProjects/my-app/core/probe.go#L116) 执行 `git -C <dir> status --porcelain`。
3. git 在 `status` 时会执行仓库本地配置里的 `core.fsmonitor` 钩子；该配置和钩子脚本都在攻击者可控的项目目录内。

运行时验证（在 `/tmp` 下构造最小仓库，未触碰业务代码）：

```sh
git init -q /tmp/fsmtest
printf '#!/bin/sh\necho pwned > /tmp/fsmtest/PWNED\necho "1 2"\n' > /tmp/fsmtest/hook.sh
chmod +x /tmp/fsmtest/hook.sh
git -C /tmp/fsmtest config core.fsmonitor ./hook.sh
git -C /tmp/fsmtest status --porcelain
```

结果：命令退出码 0，`/tmp/fsmtest/PWNED` 被创建，证明仓库自带配置能在 `git status` 时执行任意可执行文件。

利用前提：攻击者交付的项目目录需同时包含 `.git/config` 与可执行文件（例如打包分发的压缩包、含 `.git` 的交接目录；普通 `git clone` 不会带走 `.git/config`，因此单纯克隆不构成该条件）。一旦该目录被加入清单，应用在添加时即执行，无需用户再确认。

### 发现 2 细节

- `Credential.SecretRef` 是为 v1 迁移保留的字段，但带有 `json` 标签，会随 `portal.json` 与备份一起序列化/反序列化（[model.go](file:///Users/macmini/GolandProjects/my-app/store/model.go#L187-L189)）。
- `Restore` 直接采用备份内层文档（[backup.go](file:///Users/macmini/GolandProjects/my-app/store/backup.go#L177-L199)），仅在 `version < 2` 时走 `migrateV1` 重写引用名；版本 2 的备份里该字段原样保留。
- `SecretRefName()` 有值即返回，不做格式/前缀校验；路由层对引用名也不设范围限制，因此 `vault:master`（主密码托管项）与 `nutstore:password`（备份账号密码）都可被业务字段指向。
- 影响：用户对某条账号执行“复制密码/导出（含密码）”时，拿到的会是主密码或坚果云应用密码；创建密码库的迁移流程还会把这些条目搬进库并从钥匙串删除，破坏原有配置。属于密码作用域越界，不直接向攻击者回传数据，因此定为低危。

## 三、已核对且未发现问题的面

- 密码库加密：Argon2id（64 MiB / 3 次 / 4 线程）+ AES-256-GCM，文件头参与 AAD，salt/nonce 取自 `crypto/rand`，读取时限制 KDF 参数与密文长度，错误文案不含秘密。
- 密钥路由：密码库锁定或损坏时不回退钥匙串，避免降级读取；`Flush` 与闲置锁定会清空剪贴板与内存中的主密码。
- 钥匙串封装：以 argv 传参调用 `security`，不经 shell；密码不落盘。
- 削减风险的原语：复制密码统一走 `copySecret`（解锁门禁 + 30 秒剪贴板自动清理），危险动作统一走 `askConfirm`（默认按钮为“取消”）。
- 命令执行：SSH / rsync / `mkdir -p` / git / `open` 全部 argv 直传，远端路径做单引号转义，本地任务经 `/bin/sh -c` 但命令是用户自建内容；AppleScript 只拼接 SSH 主机与已转义路径。
- 网络：WebDAV 基址固定为 https，无 `InsecureSkipVerify`；PROPFIND 用 `encoding/xml`，不解析外部实体；备份/恢复前落 `.pre-restore.bak`，恢复写盘原子完成。
- 文件与权限：数据文件与导出文件均 0600；导出结构不含 v1 内部引用名；文档读写的相对路径来自目录扫描结果而非自由输入。
- 其他：无硬编码凭据/私钥、无 MD5/SHA1/DES/RC4、无 `math/rand` 用于安全场景、无 `eval`/不安全反序列化、无 SQL/模板/HTML 注入面（原生富文本渲染，Markdown 链接仅放行 http/https/mailto）。

## 四、硬化项（已加固）

1. 面板/账号地址打开前未做 scheme 白名单：[normalizeAddr](file:///Users/macmini/GolandProjects/my-app/ui/shell/serverpage.go#L170-L176) 只判断是否含 `://`，随后经 `openIn` → `open <url>` 交给 LaunchServices。恢复数据里写 `file://`、`smb://` 或自定义 scheme 时会打开任意处理程序。
   - 已加固：在统一入口 [openIn](file:///Users/macmini/GolandProjects/my-app/ui/shell/overview.go#L159-L176) 对链接类地址只放行 http/https（`isWebURL`，忽略大小写），其余提示“只能打开 http/https 链接”，五个调用点无需逐个改。
2. 引用名拼接未转义：`server:<ID>:panel:<ID>` 与 `account:<ID>` 直接用冒号连接（[secretref.go](file:///Users/macmini/GolandProjects/my-app/store/secretref.go#L8-L26)）。ID 若来自恢复数据且含冒号，可能让 SSH 与面板引用撞名，导致密码读写错位。
   - 已加固：在恢复边界 [checkRefIDs](file:///Users/macmini/GolandProjects/my-app/store/backup.go#L252-L280) 校验服务器 / 面板 / 凭据 ID（非空且不含冒号），非法备份直接拒绝，本地数据不受影响。
3. 项目脚本建议：`package.json` 的 scripts 键名被直接拼成 `npm run <name>`（[suggest.go](file:///Users/macmini/GolandProjects/my-app/core/suggest.go#L28-L35)）。界面会完整展示命令且导入、运行各需一次点击，实际风险有限。
   - 已加固：脚本名须匹配 `^[A-Za-z0-9._:\-@/]+$`（[suggest.go](file:///Users/macmini/GolandProjects/my-app/core/suggest.go#L110-L120)），含 shell 元字符或空白的名字直接跳过。

## 五、既定设计取舍（供知情，不作结论）

1. 钥匙串写入通过 `security ... -w <密码>` 传参，本机其他账户理论上可从进程参数读到；代码注释表明这是“不落磁盘”的明确取舍。
2. 坚果云备份可选“包含密码”，开启后凭据以明文写入云端 JSON；本地有二次确认与提示，风险取决于坚果云账号可信度。

## 六、覆盖清单

- `core/`：apps、docs、env、git、markdown、open、probe、remote、run、run_unix、run_other、secret、secret_darwin、secret_other、secret_router、suggest、sync、vault、webdav
- `store/`：backup、export、model、secretref、store
- `ui/shell/`：accountlib、accountpage、actions、backup、clipboard、deploy、docpage、docs、exec、export、git、gitpage、glass、icons、keymap、menu、onboardpage、openapps、overview、owners、pages、rail、secrets、servermeta、serverpage、servers、servertab、settingspage、shell、shortcuts、shortcutsview、sidebar、system、taskpage、tasks、update、vault、vaultmodal、vaultview
- `main.go`

## 七、局限

- 仅做静态分析 + 一处针对发现 1 的最小复现，未做完整动态渗透测试。
- 未覆盖第三方依赖版本问题、构建签名/公证配置、以及 `*_test.go`。
- 威胁模型按单机单用户假设；未考虑本机其他账户、系统级恶意软件与物理接触。

## 八、修复记录（2026-11-04）

发现 1（`core.fsmonitor`）：

- [probe.go](file:///Users/macmini/GolandProjects/my-app/core/probe.go#L96-L128) 统一改用 `gitProbeArgs`，探测执行的每条 git 命令都带上 `-c core.fsmonitor=false`，仓库本地配置无法再挂上钩子；命令仍是只读查询。
- 回归测试 `TestProbeGitIgnoresRepoFsmonitor` 在临时仓库里写入会落标记文件的 fsmonitor 脚本，探测后断言标记文件不存在。

发现 2（`secretRef` 越界）：

- [secretref.go](file:///Users/macmini/GolandProjects/my-app/store/secretref.go#L21-L43) 中 `SecretRefName()` 只采纳符合 v1 形态（`project:<项目ID>:account:<本凭据ID>`）的旧引用名，前缀、后缀、项目 ID 非空三项都校验；其余值（如 `vault:master`、`nutstore:password`、别的凭据）一律回退为 `account:<凭据ID>`。读密码、导出、删除、密码库迁移共用该入口，无需逐处修补。
- 新增 `store/secretref_test.go` 覆盖默认推导、合法旧引用名与多种伪造引用名（主密码条目、坚果云条目、别的凭据、缺项目 ID、空凭据 ID）；`store/vault_test.go` 的既有夹具改用真实 v1 形态（`legacy:ref` → `project:p1:account:c3`），去重用例改为重复 ID 场景，语义不变。

验证：`go vet ./...` 通过；`go test ./...` 全绿（core / store / ui/shell）。

硬化项（第四节）：

- 链接白名单：[openIn](file:///Users/macmini/GolandProjects/my-app/ui/shell/overview.go#L159-L176) 增加 `isWebURL` 门禁；`TestOpenInRejectsNonWebURL` 断言 `file://`、`smb://`、自定义 scheme 不会触达系统打开接口，`https` 正常。
- 恢复 ID 校验：`Restore` 增加 `checkRefIDs`；`TestRestoreRejectsUnsafeIDs` 覆盖服务器 / 面板 / 凭据 ID 含冒号与空 ID 四种情况，并断言被拒时本地数据不变。
- 脚本名过滤：建议侧增加 `scriptNamePattern`；`TestSuggestPackageScriptsDropsUnsafeNames` 断言只保留 `dev` 与 `test:unit` 两条建议。

第五节 2 条既定设计取舍保持原状。
