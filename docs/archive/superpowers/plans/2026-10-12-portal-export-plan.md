# Portal 服务器与账号导出实现计划

日期：2026-10-12
状态：已完成（2026-10-12；实现记录见设计文档 §9）
对应设计：[2026-10-12-portal-export-design.md](../specs/2026-10-12-portal-export-design.md)

## 步骤

1. **store/secretref.go（新增）**：`SSHSecretRef` / `PanelSecretRef` /
   `Credential.SecretRefName`（`SecretRef` 优先，否则 `account:<ID>`）；
   **ui/shell/secrets.go**：删除 `sshSecretRef` / `panelSecretRef` /
   `credentialSecretRef`，调用点（serverpage.go、accountlib.go、accountpage.go
   与各测试）改调 store 版本。
2. **store/export.go（新增）**：`SecretLookup` / `ExportResult` /
   `ServersDoc` / `ServerExport{Server; Secrets}` / `ServerSecrets` /
   `AccountsDoc` / `AccountExport` / `CredentialExport`；
   `ExportServers` / `ExportAccounts`（缩进 JSON + 末尾换行、缺失计数、
   `lookup` nil 防御）。
3. **store/export_test.go**：不含密码（全字段、无 secrets 键、无 secretRef）、
   含密码（落位与缺失计数）、nil lookup，共 4 组用例。
4. **ui/shell/system.go**：`fileSaver` 接口 + `dialogSaver`（`mygo.Dialog.Save`，
   Title `导出服务器/导出账号`、`DefaultPath` 主目录 + 默认文件名、
   Filters json、ButtonLabel `导出`）。
5. **ui/shell/shell.go**：config 加 `fileSaver`；App 加 `fileSaver` 字段与
   两个会话级 bool（`exportServersSecrets` / `exportAccountsSecrets`）；
   `SetWindow` 回填 `dialogSaver.win`（与 `dialogPicker` 一致）。
6. **ui/shell/export.go（新增）**：`exportServers()` / `exportAccounts()`
   入口（含密码先 `askConfirm`）与共用流程 `exportLibrary(kind)`：后台
   另存为 → 构建 → `os.WriteFile(0600)` → toast（含缺失追加、取消静默、
   失败提示、文件名回显）。
7. **ui/shell/settingspage.go**：新增「导出」分区与 `exportSettingRow`
   （标签 64 宽 + `ui.Checkbox` + `ui.Button`（Label 固定）+ 行尾灰色小字；
   为 0 时按钮禁用并改文案）。
8. **测试（ui/shell）**：export_test.go——渲染（分区/开关/按钮/数量/禁用）、
   不含密码导出（注入 fileSaver 记录参数、读回文件校验、toast）、
   含密码确认（取消不落盘 / 确认落盘含 secrets）、另存为取消静默、空库兜底；
   受影响的既有测试（secretref 改名）同步适配。
9. **全量验证**：gofmt → go vet → go test ./... → -race → 交叉编译
   （linux/windows/darwin）→ headless 导图目视抽查（设置页导出分区两行、
   0 条时的禁用态）。
10. **文档回写**：实现与设计有出入时同步更新设计文档；完成后汇报并等待提交
    指令（当前工作区已有六批未提交改动）。

## 决策备忘

- **先选位置再读钥匙串**：`asyncRun` 内顺序为 另存为 → 构建 → 写文件；
  取消保存不发 toast。
- **会话级开关**：两个「包含密码」bool 不落盘，重启回到默认关闭。
- **服务器嵌入、账号显式**：导出结构里服务器直接嵌入 `store.Server`
  （无内部字段），账号显式列字段（排除 `secretRef`）。
- **空库双保险**：按钮禁用 + 动作内兜底提示。
- **不做**：导入、CSV/Markdown、剪贴板、目录记忆、项目数据导出。