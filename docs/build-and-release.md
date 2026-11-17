# 构建与发布

Portal 的构建入口统一收敛到根目录的 `Makefile`，脚本位于 `scripts/`。

## 日常

```bash
make help          # 查看全部 target
make doctor        # 检查 Go / mygo / R2 凭据 / 更新私钥 / 签名身份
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
make package PLATFORMS=linux/amd64    # 只打 Linux 产物
```

打包由 `go tool mygo build` 完成，参数与 `mygo.json` 一致。`.app` 打包完成后脚本会
逐个执行 `codesign --verify --strict`，不通过即失败。

Linux 上执行 `make package` 不涉及代码签名与 dmg 说明注入，mygo 直接生成
`.deb`、`Portal-<版本>-linux-<架构>.tar.gz` 与 `install.sh`；也可在 macOS 上交叉打包
Linux 产物。运行 Linux 版本需要 GTK 3、WebKitGTK 与 `xdg-utils`，详情见 README。
`make build` 在 Linux 上就是普通的零 cgo 构建，产物为 `bin/portal`。

Windows 产物同样可以在 macOS / Linux 上交叉打包：

```bash
make package PLATFORMS=windows/amd64
make cross                          # 只交叉编译各平台二进制，验证可编译性
```

`go tool mygo build` 在安装 NSIS（`makensis`）时生成 `Portal-Setup-<版本>.exe`，
否则退化为免安装的 `Portal.exe`。Windows 构建没有代码签名步骤，首次运行可能触发
SmartScreen 提示。`make build` / `make package` 本身是 Bash 脚本，在 Windows 上开发时
经 WSL 或 Git Bash 执行。

macOS 上用 `brew install makensis` 安装 NSIS。国内网络下载 bottle 很慢时，可切到镜像源：

```bash
HOMEBREW_NO_AUTO_UPDATE=1 \
HOMEBREW_API_DOMAIN="https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles/api" \
HOMEBREW_BOTTLE_DOMAIN="https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles" \
brew install makensis
makensis -VERSION                   # 确认安装成功
```

清华源不稳定时可把两个变量里的 `https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles`
前缀换成 `https://mirrors.ustc.edu.cn/homebrew-bottles`（中科大）。
需要长期生效就把上面的 `HOMEBREW_*` 变量写进 `~/.zshrc`。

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

安装包发布到 GitCode 的仓库发行版（Release），`make release` 会一次打出四个平台产物再上传：

| 平台 | 产物 |
| --- | --- |
| macOS Intel | `Portal <版本>-darwin-amd64.dmg` |
| macOS Apple Silicon | `Portal <版本>-darwin-arm64.dmg` |
| Windows x64 | `Portal-Setup-<版本>.exe`（缺 makensis 时退化为免安装 `Portal.exe`） |
| Linux x64 | `.deb`、`.tar.gz` 与 `install.sh` |

平台清单由 `PLATFORMS` 控制，默认 `darwin/amd64,darwin/arm64,windows/amd64,linux/amd64`；
需要临时覆盖时传 `RELEASE_ARGS`，例如 `make release RELEASE_ARGS="-platform darwin/universal"`。

前置条件：

1. 当前版本已有 tag：`v<mygo.json 的 version>`；
2. 提供 GitCode 个人访问令牌：导出 `GITCODE_TOKEN`，或写入 `~/.config/gitcode/token`；
3. 签名证书可用（见下文「签名状态」）；打 Windows 安装器需要 `makensis`。

任一条件缺失时 `make release` 会直接报出缺什么并退出，不会静默跳过上传。

发布流程：

1. `scripts/package.sh` 生成 `release/<版本>/<平台>/` 下的各平台产物；
2. `scripts/publish-gitcode.sh` 查询 tag 对应的发行版，不存在时按 CHANGELOG 同版本小节创建；
3. 逐个申请上传地址并用 `PUT` 上传安装包，同名附件已存在时跳过，可重复执行；
   两个 macOS dmg 同名，附件名会追加 `-darwin-amd64` / `-darwin-arm64` 区分。

发行版地址：`https://gitcode.com/maculosa/portal-mygo/releases/tag/v<版本>`。

GitCode 的附件地址按 tag 区分，没有稳定的 latest 地址，因此 `mygo.json` 不再配置
`updates`，应用内自动更新暂不启用；后续有固定 HTTPS 目录可托管更新清单时，再补回
`updates.url` 与签名私钥即可恢复。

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
