# Portal 开发计划（M0 → M4）

- 依据：`maculosa/portal-mygo` main@`9588b73`（2026-12-04），含 `CONTRIBUTING.md`「下一阶段计划」
- 生成日期：2026-12-05
- 适用分支：main；所有改动遵循项目约定（conventional commits、每步 `make check`、交棒前 `make ci`）

## 0. 基线数据（本计划的量化起点）

| 指标 | 当前值 | 说明 |
| --- | --- | --- |
| shell 根目录生产代码 | 78 个文件 / 11,708 行 | `internal/ui/shell/*.go`（不含 _test） |
| shell 根目录测试代码 | 16,969 行 | 随模块迁移 |
| `App` 结构体字段 | 约 88 个 | `internal/ui/shell/shell.go` |
| `contracts.go` | 137 行 | 含未被消费的 `moduleHost` 总接口 |
| pages 模块 | 13 个 | accounts/doc/git/help/onboard/overview/palette/runview/server/servers/settings/tasks/vault |
| state 包 | 10 个 | account/doc/git/onboard/palette/remote/server/settings/task/vault |
| shell 子目录 | 8 个 | apps/backup/forms/layout/nav/notes/probe/shortcut |
| service 层 | 6 个文件 | backup/deploy/project/task/update/vault |
| cmd 入口 | portal、uishot | portalctl 尚不存在 |
| CHANGELOG「[未发布]」 | 空 | 1.7.3 后 16 个提交未写发布说明 |

## 1. 总体路线

```
M0 发版 v1.8.0 ──► M1 Shell 模块化收敛 ──► M2 portalctl 只读 CLI
                                                │
                              M3 跨进程锁/IPC（规格先行）
                                                │
                                                ▼
                                       M4 portalctl 写操作
```

依赖关系：M0 独立可先做；M1 与 M2 可部分并行（M2 不依赖 shell，只依赖 service/storage）；
M4 强依赖 M3 完成，**在 M3 验收前不开放任何写入命令**。

## 2. M0：发布 v1.8.0（预计 0.5–1 天）

1.7.3 之后已落地但未发版：Graphite v2 设计令牌与面板材质、概览/Git/文档/服务器/账号/设置全页面改版、
帮助模块、全局状态栏、首次引导视觉更新、不可变快照备份修复、uishot 截图验证工具。

任务清单：

- [ ] 整理 CHANGELOG「[未发布]」小节：按「新增 / 变更 / 修复 / 重构」归类上述 16 个提交的用户可见变化
      （参考 `git log 8924dac..9588b73` 与既有小节写法；更新窗口直接读取该小节，文案即发布说明）。
- [ ] `make bump` 升版本至 1.8.0（只改 `mygo.json` + CHANGELOG，要求干净工作树；先提交代码再 bump）。
- [ ] `make check` 全量通过（gofmt + vet + 测试）。
- [ ] `make ci`（含 depguard、lint、覆盖率 ≥85%）在交棒/打 tag 前通过。
- [ ] **交互式 macOS 终端**执行 `make package`（codesign 在后台会话会报 `errSecInternalComponent`），
      产出四平台安装包；缺 `makensis` 时 Windows 产物降级为便携 `.exe` 属已知行为。
- [ ] `make release`：打 tag `v1.8.0`，上传发行版（需 `GITCODE_TOKEN` 或 `~/.config/gitcode/token`）。
- [ ] 验证应用内更新说明能读到 1.8.0 小节（mygo build 取 `mygo.json` version 对应小节）。

验收：tag `v1.8.0` 存在且发行版产物齐全；更新窗口显示新发布说明；`mygo.json` version 与 CHANGELOG 一致。

## 3. M1：Shell 模块化收敛（预计 6–10 天，可穿插进行）

### 3.1 原则（摘自 CONTRIBUTING「下一阶段计划」，不得偏离）

1. 以现有 `pages/<module>` 与 `<module>state` 为边界迁出；`App` 只保留装配、路由与跨模块协调。
2. `contracts.go` 中未被实际消费的 `moduleHost` 总接口**不再扩张**，改为各模块小接口。
3. 每迁移一个模块执行 `make check`，并在 `.golangci.yml` 增加该模块的依赖约束（depguard）。
4. 验收指标：**shell 根目录生产代码行数、`App` 字段数不再增长**；不做一次性重写。

### 3.2 迁移清单（38 个可迁文件 → 11 个去向）

| 批次 | 模块 | 待迁文件（shell 根目录） | 去向 | 依赖的 state 包 | 难度 |
| --- | --- | --- | --- | --- | --- |
| 1 | help | helpviewhost.go | pages/help + helpstate（新建） | 无（helpState 现为 App 内联字段） | 低 |
| 1 | onboard | onboardpage.go、onboardviewhost.go | pages/onboard | onboardstate ✅ | 低 |
| 1 | palette | palettehost.go、paletteviewhost.go | pages/palette | palettestate ✅ | 低 |
| 2 | accounts | acchost.go、accountviewhost.go、accountlibmenu.go、sidebaraccounts.go | pages/accounts + accountstate 扩展 | accountstate ✅ | 中 |
| 2 | doc | dochost.go、docviewhost.go | pages/doc | docstate ✅ | 低 |
| 2 | git | githost.go、gitviewhost.go、gitmeta.go | pages/git | gitstate ✅ | 中 |
| 2 | tasks | taskhost.go、taskviewhost.go、execrecord.go | pages/tasks | taskstate ✅ | 中 |
| 3 | servers | serverhost.go、serverviewhost.go、serversviewhost.go、servermeta.go、serverroute.go、remotehost.go | pages/server + pages/servers | serverstate ✅、remotestate ✅ | 高 |
| 3 | overview | overview.go、overviewmeta.go、overviewnotes.go、overviewviewhost.go | pages/overview + overviewstate（新建） | 无（ovWindow 等为 App 内联字段） | 中 |
| 4 | settings | settingspage.go、settingsviewhost.go、settingsfields.go、settingsnutstore.go、settingsowner.go | pages/settings | settingsstate ✅ | 高 |
| 4 | vault | vault.go、vaultview.go、vaultviewhost.go、vaultmodal.go、vaultsecret.go、secrets.go | pages/vault + vaultstate 扩展 | vaultstate ✅ | 高 |

共享宿主归位（随批次穿插，迁入既有 shell 子目录）：

- [ ] backuphost.go → `shell/backup/`；noteshost.go → `shell/notes/`；probehost.go → `shell/probe/`
- [x] shortcuthost.go、shortcuts.go、shortcutsview.go 的可独立逻辑 → `shell/shortcut/`
      （2026-12-05：动作、键位编解码、冲突校验与设置快照已迁入；shell 保留路由和跨模块动作）
- [ ] webview.go、clipboard.go 等跨模块设施留在 shell 根（属「跨模块协调」），但收敛为小接口注入

### 3.3 每个模块的标准步骤（模板）

1. 在模块包内定义**小 Host 接口**（只含该视图真正调用的方法），替换对 `moduleHost` 的引用。
2. 把 `*viewhost.go` / `*host.go` 迁入模块包（或对应 shell 子目录），`*App` 侧只留薄适配。
3. 把 App 内联的该模块状态字段（如 `helpState`、`ovWindow`）下沉为 `*state` 包的 Controller 字段。
4. 迁移对应测试（测试随代码走，保持 85% 覆盖率口径 `-coverpkg=./internal/...`）。
5. 在 `.golangci.yml` 增加该模块的 depguard 约束（如 `pages/<module>` 禁止引用 shell 根新增符号）。
6. `make check` + `make deps` 通过；小步提交（`refactor(<module>): …`）。
7. 记录指标：shell 根目录生产行数、App 字段数（写入本计划 §3.6 表格）。

### 3.4 批次顺序理由

- 批次 1（help/onboard/palette）：文件少、state 已存在或极简，先跑通迁移模板与 depguard 写法。
- 批次 2（accounts/doc/git/tasks）：中等规模，state 包齐全，是迁移主力。
- 批次 3（servers/overview）：servers 文件多且横跨 server/servers/remote 三块；overview 需新建 state。
- 批次 4（settings/vault）：涉及钥匙串、密码库、多窗口与防抖落盘，耦合最深，放最后并允许拆更小的子步骤。

### 3.5 contracts.go 收尾

- [ ] 每迁完一个模块，删除 `moduleHost` 中该模块已无人消费的方法声明。
- [ ] 全部完成后：`moduleHost` 若已无实际消费者则整体删除；`contracts.go` 只保留各模块小接口的注册点。

### 3.6 M1 验收指标

| 指标 | 基线 | 目标（M1 完成时） |
| --- | --- | --- |
| shell 根目录生产文件数 | 78 | ≤ 45（38 个迁出 + 共享宿主归位后剩余核心） |
| shell 根目录生产行数 | 11,708 | ≤ 7,000 |
| App 字段数 | ~88 | ≤ 55（模块状态全部下沉为 Controller 字段） |
| moduleHost 未消费方法 | 存在 | 0（删除或仅剩被消费接口） |
| depguard 模块约束 | 部分 | 13 个 pages 模块全覆盖 |
| make ci | 通过 | 通过（每批次结束即跑） |

注：行数字段目标是「不再增长」的量化下限，允许迁移过程中因接口薄适配略高，但**任何批次合入后
两项指标不得高于上一批次**——这是 CONTRIBUTING 约定的硬验收。

## 4. M2：portalctl 只读 CLI（预计 3–5 天，可与 M1 批次 1–2 并行）

### 4.1 目标与非目标

- 目标：新增独立入口 `cmd/portalctl`，复用 `service` / `storage` / `domain` / `platform`，
  **不启动 mygo 窗口**；第一批只做只读命令，支持文本与 `--json` 输出。
- 非目标（本阶段明确不做）：任何写操作（`task run`、`deploy`、增删改）——见 M3/M4。
- 用例编排先下沉到 `service`，**避免复制 shell 中的部署与任务逻辑**（CONTRIBUTING 原话）。

### 4.2 任务清单

- [ ] 骨架：`cmd/portalctl/main.go`，标准库 `flag` 或轻量子命令分派；不 import mygo / ui 任何包。
- [ ] depguard：在 `.golangci.yml` 增加 `cmd/portalctl` 约束——禁止引用 `internal/ui/**`。
- [ ] 只读数据访问：`storage.Store` 当前以读写方式打开 `portal.json`；为 CLI 增加只读加载路径
      （或直接复用现有 Load，但**绝不触发 persist()**），并在代码注释中写明只读契约。
- [ ] 命令一：`projects list [--json]`——项目名、路径、标签、归属人、置顶状态。
- [ ] 命令二：`servers list [--json]`——服务器名、主机、端口、备注、引用项目数。
- [ ] 命令三：`tasks list [--project <name>] [--json]`——任务名、命令、分组、计划/重试配置。
- [ ] 命令四：`deploy history [--server <name>] [--limit N] [--json]`——读 `deploy-history.json`，
      输出批次号、台号、结果、失败阶段、关联 git HEAD、各阶段耗时。
- [ ] （可选，同批）`task history`——读 `history.json`，运行记录回看；与 deploy history 同构。
- [ ] 输出层：统一 `--json` 序列化（结构体带 json tag，复用 domain 模型）与人类可读表格两种渲染；
      退出码约定：0 成功、1 数据文件缺失/损坏、2 参数错误。
- [ ] 测试：临时目录造 `portal.json` / `deploy-history.json` fixture，覆盖空库、缺文件、损坏文件、
      正常数据四种情形；JSON 输出做往返一致性断言；覆盖率计入 85% 门槛。
- [ ] 文档：README「快速开始」旁增加 portalctl 小节；`docs/architecture.md` 补 CLI 层说明；
      AGENTS.md 增加 `make` 目标或命令示例。

### 4.3 M2 验收

- `portalctl projects list` 等四条命令在真实用户数据目录上只读运行，**运行前后 portal.json
  的 mtime 与内容不变**（测试中显式断言）。
- `--json` 输出可被 `jq` 解析；损坏数据文件给出可读中文错误而非 panic。
- `make ci` 通过（含新 depguard 规则与覆盖率门槛）。

## 5. M3：跨进程安全（写操作的前置，预计 2–4 天规格 + 实施）

当前 `storage.Store` 没有跨进程文件锁：CLI 或第二个 App 实例同时写 `portal.json` 会互相覆盖。
CONTRIBUTING 已明确——**在此之前不开放 CLI 写入**。本阶段交付规格与基础设施。

### 5.1 任务清单

- [ ] 规格先行（沿用项目 spec → tasks 流程）：`docs/specs/<日期>-storage-cross-process-lock/spec.md`，
      对比两条路线并给出决策：
      - 路线 A：`flock`/`O_EXCL` 锁文件（`portal.json.lock`），写者持锁期间读者等待或读旧快照；
      - 路线 B：单实例检测 + 与运行中 App 的 IPC（mygo 是否提供单实例原语需先核实）。
      决策依据：CLI 只读命令已可并发安全（M2 保证），写命令频率低，倾向路线 A 起步。
- [~] 实施（本批完成 App/CLI 生命周期锁，未把每次 `Save()` 改为独立加锁）：`storage` 增加
      DataLock/AppLock；App 启动持有到 flush，CLI 写操作在锁内重新加载；原子 Save 保持原样。
      获取/超时/释放语义见 `docs/architecture.md`。
- [x] App 侧：新版 App 启动检测到已有 App 或 CLI 持锁时返回可读错误；锁文件残留本身不阻止启动，
      OS 会在进程退出后释放。
- [x] 测试：同进程/子进程竞争、等待/取消、强杀恢复、锁内重新加载避免丢失更新均有自动化覆盖；
      最终 race 证据以本批 tasks.md 记录为准。
- [x] 兼容性：已在 `docs/architecture.md` 明确旧版本 App 不识别锁文件，新旧混跑仍可能覆盖；
      锁文件保留不代表持锁，进程退出由 OS 自动释放。

### 5.2 M3 验收

- 两个进程并发 `Save()` 不产生 torn write / 丢失更新（测试证明）。
- `make test-race` 通过；覆盖率门槛保持。

## 6. M4：portalctl 写操作（预计 3–5 天，强依赖 M3）

### 6.1 任务清单

- [x] 规格：`.trae/specs/2026-12-05-shell-cli-write/spec.md` 已冻结本批范围，定义语义、
      冲突行为和历史审计；真实 deploy/回滚/任务停止/数据增删改明确不在本批。
- [x] 命令一（2026-12-05 本批）：`task run <项目> <任务> [--wait] [--timeout] [--json]`——
      复用 `service` 的目录、env、重试与历史规则；实时日志写 stderr；退出码反映任务退出码，
      超时 124、取消 130。
- [~] 命令二（部分完成）：`deploy <server> --project <project> --dry-run` 已开放，复用
      `internal/deploy` 的 releases+current 路径与阶段定义；真实部署、健康检查执行和回滚
      仍未开放，未带 `--dry-run` 以退出码 2 拒绝，避免复制一套未经验证的部署流水线。
- [x] 写路径统一走本批 OS 锁；新版 App 运行时立即拒绝 CLI 写，其他 CLI 按 `--lock-timeout`
      等待；`task run` 锁内重载且只写 history。旧版 App 不识别锁，新旧混跑仍有覆盖风险。
- [~] 测试：本批已覆盖假 Runner、真实 shell 任务、跨进程锁竞争/恢复、CLI 退出码与 JSON；
      真实 deploy 的 fake ssh/rsync 仍随真实部署能力留待后续。
- [~] 文档：`CONTRIBUTING.md` 与 `docs/architecture.md` 已更新 CLI 写操作安全说明；
      CHANGELOG 与 README 的面向用户用法留待发版整理，本批未改版本或发布说明。

### 6.2 M4 验收

- 写命令在「App 未运行」「App 运行中」「两 CLI 并发」三种场景下行为符合规格且无数据损坏。
- `make ci` 通过；发布说明包含 CLI 用法。

## 7. 里程碑总览与节奏建议

| 里程碑 | 内容 | 预计工作量 | 依赖 | 建议顺序 |
| --- | --- | --- | --- | --- |
| M0 | 发版 v1.8.0 | 0.5–1 天 | 无 | 最先（代码已就绪，只差 CHANGELOG 与发布流程） |
| M1 | Shell 模块化收敛（4 批次 11 模块） | 6–10 天 | 无 | M0 后启动；批次 1 先跑通模板 |
| M2 | portalctl 只读 CLI | 3–5 天 | 无（只依赖 service/storage） | 与 M1 批次 1–2 并行 |
| M3 | 跨进程锁/IPC 规格与实施 | 2–4 天 | 无 | M2 期间或之后尽早做（不阻塞只读 CLI） |
| M4 | portalctl 写操作 | 3–5 天 | M3 验收 | 最后 |

总计约 15–25 个工作日。两条硬规则贯穿全程：

1. **指标只降不升**：M1 每批次合入后，shell 根目录行数与 App 字段数不得高于上一批次。
2. **写入未锁不开放**：M3 验收前，portalctl 不得出现任何写命令（CONTRIBUTING 原话）。

## 8. 风险与对策

| 风险 | 影响 | 对策 |
| --- | --- | --- |
| M1 批次 3/4（servers/settings/vault）耦合深，迁移反复 | 进度滑移 | 允许拆更小Steps；每步 `make check` 保绿；不做大爆炸重写 |
| mygo 框架破坏性变更（如 v0.8.0 的 Element 值化） | UI 层返工 | 升级单独成 commit（`build(deps):`），避开 M1 迁移中途 |
| 覆盖率门槛被迁移中的新适配层拉低 | CI 红 | 薄适配层用 `ui.Tester` 无头断言覆盖；迁移完成即补测 |
| 发布链单人依赖（交互式 codesign、自建 Runner） | M0 卡住 | 提前确认 token 与 macOS 终端可用；Runner 排队属已知行为不阻塞 |
| CLI 写操作与 App 并发覆盖 portal.json | 数据损坏 | M3 锁先行；M2 只读命令以「不触发 persist」为硬契约并测试断言 |