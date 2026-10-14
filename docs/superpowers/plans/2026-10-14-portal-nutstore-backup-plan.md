# Portal 坚果云备份实现计划

日期：2026-10-14
对应设计：[2026-10-14-portal-nutstore-backup-design.md](../specs/2026-10-14-portal-nutstore-backup-design.md)

## 步骤

1. **store/model.go + store/secretref.go**：`Settings.NutstoreAccount / NutstoreAutoBackup /
   LastBackupAt / LastBackupOK`；常量 `NutstoreSecretRef`。
2. **store/backup.go**：信封 `BackupDoc`（`BackupFormat` / `BackupVersion`）、
   `Backup(includeSecrets, lookup) BackupResult`（枚举引用名读密码、缺失计数、坚果云字段置零）、
   `Restore(data, write) RestoreResult`（格式与版本校验、迁移、`.bak` 兜底、替换并落盘、
   写回密码计数、保留本机坚果云配置）与 `ErrNotBackupFile` / `ErrBackupTooNew`。
3. **store/backup_test.go**：信封与置零、缺失计数、恢复成功与 `.bak`、格式 / 版本错误、
   写密码失败计数、v1 备份迁移、坚果云配置保留。
4. **core/webdav.go**：`NutstoreAuth` / `RemoteFile` / `NutstoreBackend` / `NewNutstore`；
   `nutstoreClient`（Basic Auth、30s 超时、`MKCOL` 逐级幂等、`PUT`、`PROPFIND` XML 解析、
   `GET`、`DELETE` 幂等）；错误 `ErrNutstoreAuth` / `ErrNutstoreNotFound`；
   同包构造 `newNutstoreAt(baseURL)` 供测试。
5. **core/webdav_test.go**：`httptest` 假 WebDAV 全部动词与错误分类。
6. **ui/shell：注入与状态**：`config.nutstore` + `App.nutstore`；会话态
   `backupSecrets` / `backupRunning` / `backupList` / `backupListLoaded` / `restoreRunning` /
   `nutstorePasswordDraft`；`App.resetSession()`。
7. **ui/shell/backup.go**（新增）：`backupNow()`（含密码二次确认、上传、保留 7 份、状态与提示）、
   `loadBackupList()`、`restoreFromBackup(file)`（确认 → 下载 → `store.Restore` → 重置 + 导航）、
   `nutstoreErrText(err)`、`needAutoBackup(...)`、`backupFileName(t)`、
   `startAutoBackupLoop()` / `stopAutoBackupLoop()`。
8. **ui/shell/settingspage.go**：设置窗口新增「坚果云备份」卡片（说明、账号、`passwordRow`
   应用密码、包含密码、立即备份 + 上次备份状态、每天自动备份、查看云端备份 + 恢复列表）。
9. **ui/shell/shell.go + main.go**：`Flush` 里停自动备份 goroutine；启动时启动 ticker。
10. **测试（ui/shell）**：卡片渲染与禁用、立即备份（注入 fake 断言内容 / 文件名 / 删除第 8 份）、
    含密码确认、列表与空态、恢复确认 + 重置 + 导航、`needAutoBackup` 边界、既有设置用例适配。
11. **全量验证**：gofmt → vet → 测试 → race → 交叉编译 → headless 导图抽查
    （设置窗口的坚果云卡片、备份列表展开态）。

## 决策备忘

- 目录 `Portal/`、文件名 `portal-backup-<日期>.json`、保留 7 份、同一天同名的 PUT 覆盖。
- 「包含密码」默认关、勾选后备份前二次确认（沿用导出的既有约定）。
- 坚果云配置字段不随备份搬运；恢复时保留本机现值。
- 自动备份用 30 分钟 tick + `needAutoBackup` 判断，避免长定时器；成败都写 `LastBackupAt`。
- 恢复先写 `portal.json.pre-restore.bak`（固定名，只留最近一次），失败则中止恢复。
- 复用既有 `passwordRow`（草稿 + 保存 / 清除密码）与 `askConfirm`（默认按钮落取消）。

## 实现记录（补充）

- 新增文件：`store/backup.go`、`store/backup_test.go`、`core/webdav.go`、`core/webdav_test.go`、
  `ui/shell/backup.go`、`ui/shell/backup_test.go`。
- `BackupDoc.Document` 存 `json.RawMessage`，恢复时按与 `Load` 相同的路径解析并跑 `migrateV1`，
  旧结构备份也能恢复；`document.version` 高于当前结构版本时按 `ErrBackupTooNew` 拒绝。
- 应用密码行没有复用 `a.passwordRow`：它的提示通道固定在主窗口、也没有「保存」按钮，
  于是单独写了 `nutstorePasswordRow`（保存 / 复制 / 清除，提示留在设置窗口）。
- 设置窗口卡片用行内布局（固定宽标签 + 控件同行）省高度；`settingsWindowHeight` 由 780 提到
  **820**，让「立即备份」这一行落在首屏内（展开后的列表仍滚动查看）。
- `shell` 用例驱动 `app.settingsView` 用 **620×920** 视口：被滚动区裁掉的元素点不到，
  视口高一点即可整页驱动（设置窗口在 780/820 下末张卡片会滚动）。
- `testApp` 缺省注入内存版 `fakeNutstore`，单元测试不发真实网络请求。
- 验证：gofmt / vet / 全量测试 / `-race`（core、store、shell）/ 三平台交叉编译 / 渲染抽查
  （设置窗口 620×820 的坚果云卡片，含展开的云端备份列表）。
