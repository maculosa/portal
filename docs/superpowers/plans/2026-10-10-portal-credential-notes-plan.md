# Portal 凭据备注 实现计划

依据：[2026-10-10-portal-credential-notes-design.md](../specs/2026-10-10-portal-credential-notes-design.md)

## 约定

- 小改动：一个提交即可（store + ui 一起），提交前 `go build ./... && go test ./...`
- 备注是明文字段，不进钥匙串；不改变既有密码与复制语义
- 界面与注释用中文；`gofmt -w` 涉及文件

## 步骤 1：store 字段

文件：`store/model.go`、`store/store_test.go`

- `Credential` 增 `Notes string `json:"notes,omitempty"``
- `TestAccountCredentialsRoundTrip`：给一条凭据加备注，断言往返一致；用 JSON 解析确认无备注的凭据不写出 `notes` 键
- 验证：`go test ./store`

## 步骤 2：界面

文件：`ui/shell/accountpage.go`、`ui/shell/accountpage_test.go`

- `credentialDraft` 增 `Notes string`；`beginEditAccount` 复制备注
- 编辑态：每条凭据改为 `ui.Column(Key=凭据 ID)`，第一行「账号 + 密码 + 移除」，
  第二行备注单行输入（`Label("凭据备注 N")`、宽 400、占位「备注，如「仅后台使用」，可空」）
- 详情态：账号之后追加灰色备注文本（空则不显示）
- `saveAccount`：备注 `TrimSpace` 后写入；空白判定改为「账号、密码、备注都为空才丢弃」
- 测试：
  - 编辑态填备注、保存落盘（含首尾空白被裁掉）
  - 详情态显示备注；备注为空不显示
  - 只填备注的行被丢弃
- 验证：`go test ./ui/shell`

## 步骤 3：收尾

- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 渲染截图自检（详情态含备注、编辑态两行凭据），提交并请用户按设计 §5 目视验收

## 风险

- 凭据行由一行变两行会改变其后「＋ 添加凭据」「保存」等元素的位置：
  行容器仍以凭据 ID 作 `Key`，点击身份按凭据固定；测试若出现点击错位，先检查 Key 是否仍在行容器上