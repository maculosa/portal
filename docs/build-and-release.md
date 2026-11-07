# 构建与发布

Portal 的构建入口统一收敛到根目录的 `Makefile`，脚本位于 `scripts/`。

## 日常

```bash
make help          # 查看全部 target
make doctor        # 检查 Go / mygo / gh / 签名身份
make check         # gofmt 校验 + go vet + go test
make dev           # mygo 开发模式（热重载）
make build         # 构建并签名本地二进制 bin/portal
make run           # 构建后立即运行
```

`make build` 产出的是命令行启动的裸二进制，适合快速验证编译与签名；
正式的本机应用形态（`.app` / `.dmg`）用 `make package`。

## 打包

```bash
make package                          # release/<版本>/ 下生成 Portal.app 与 Portal <版本>.dmg
make package PLATFORMS=darwin/arm64   # 只打某个平台
```

打包由 `go tool mygo build` 完成，参数与 `mygo.json` 一致。`.app` 打包完成后脚本会
逐个执行 `codesign --verify --strict`，不通过即失败。

## 版本号

唯一来源是 `mygo.json` 的 `version` 字段。产物命名、更新窗口读取的发布说明都依赖它，
因此不要再引入第二个 `VERSION` 文件。

```bash
make notes                 # 输出上次 tag 以来的 CHANGELOG 草稿
make bump BUMP=minor       # 只改 mygo.json 与 CHANGELOG.md，不提交、不打 tag
make bump NEW_VERSION=1.2.0
```

`bump` 默认 `GIT_COMMIT=0`，由人确认后手动提交并 `git tag -a v<版本>`，避免把构建
改动和开发中的代码混进同一个提交。执行前要求工作区干净（无未提交改动）。

## 发布

```bash
make release
```

前置条件：

1. 当前版本已有 tag：`v<mygo.json 的 version>`；
2. 安装 GitHub CLI 并登录：`gh auth login`；
3. 设置更新签名私钥：`export MYGO_UPDATER_PRIVATE_KEY=<mygo-update.key 内容>`。

任一条件缺失时 `make release` 会直接报出缺什么并退出，不会静默跳过上传。上传目标是
`mygo.json` 中 `updates.github` 指向仓库的草稿发布。

## 签名状态

`mygo.json` 尚未配置 `macos.signingIdentity`，钥匙串里也还没有 `Portal Dev` 证书。
当前构建会依次降级：

1. `Portal Dev`（自签名，推荐）；
2. `Apple Development`；
3. ad-hoc（每次构建身份都会变化）。

要让覆盖安装复用同一条系统授权，请按 skill `go-macos-app-build` 的
`references/signing.md`（`~/.trae-cn/skills/go-macos-app-build/references/signing.md`）
创建 `Portal Dev` 证书，并在 `mygo.json` 增加：

```json
"macos": {
  "signingIdentity": "Portal Dev"
}
```

证书创建后 `make doctor` 应显示「已安装」，并且连续两次 `make build` 的
`codesign -d --requirements - bin/portal` 输出必须一致。
