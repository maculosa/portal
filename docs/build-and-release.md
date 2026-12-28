# 构建与发布

Portal 的构建入口统一收敛到根目录的 `Makefile`，脚本位于 `scripts/`。

## 日常

```bash
make help          # 查看全部 target
make doctor        # 检查 Go / mygo / GitCode 令牌 / 签名身份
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
3. 已安装 GitHub CLI（`gh`）且已执行 `gh auth login` 登录（可访问更新仓 `maculosa/portal`）；
4. 更新签名私钥可用：环境变量 `MYGO_UPDATER_PRIVATE_KEY`（存放私钥内容本身，优先）非空，
   或 `mygo.json` 的 `updates.privateKey` 指向存在且非空的私钥文件（支持 `~` 展开，默认
   `~/Library/Application Support/mygo/update-keys/mygo-update.key`）；
5. 签名证书可用（见下文「签名状态」）；打 Windows 安装器需要 `makensis`。

任一条件缺失时 `make release` 会直接报出缺什么并退出，不会静默跳过上传。

发布流程（严格按以下顺序，保证自动更新清单只在安装包就位后才对外生效）：

1. `scripts/package.sh ... -upload` 打包并签名 `.app`，生成签名更新归档
   `portal-<版本>-<target>.tar.gz`、清单 `update-<target>.json` 与 `install.sh`，并把更新产物
   上传到 GitHub Releases **草稿** release（tag `v<版本>`，先传归档文件，最后传 `update-*.json`）；
2. `scripts/publish-gitcode.sh` 查询 GitCode tag `v<版本>` 的发行版（不存在时按 CHANGELOG 同版本小节创建），
   逐个上传安装包，同名附件已存在时跳过（单次运行内上传成功的同名附件也会跳过），可重复执行；
   两个 macOS dmg 同名，附件名会追加 `-darwin-amd64` / `-darwin-arm64` 区分；
3. `gh release edit v<版本> --repo maculosa/portal --draft=false --latest` 把草稿正式发布并设为 latest
   （幂等，重跑安全）。App 轮询的 `releases/latest/download/update-<target>.json` 直到此刻才切到新版本。

GitCode 发行版地址：`https://gitcode.com/maculosa/portal-mygo/releases/tag/v<版本>`。

## 应用内自动更新（双渠道架构）

- **源码主仓与手动下载安装包**：GitCode `maculosa/portal-mygo`。`scripts/publish-gitcode.sh` 只上传
  安装包：`darwin-*` 只收 `.dmg`（不上传 macOS 的 `.tar.gz` 和 `install.sh`），`windows-*` 收 `.exe`
  （有 `.zip` 时也收），`linux-*` 收 `.deb`、`.tar.gz`，并只收一份 `install.sh`（优先 `linux-amd64`，
  否则取首个 `linux-*` 的），避免和 macOS 同名脚本或更新归档冲突。
- **应用内自动更新源**：GitHub 公开仓 `maculosa/portal`（`mygo.json` 的 `updates.github`）。开启
  `updates` 后，`mygo build` 会把 feed 与公钥通过 ldflags 烧入二进制（`updater.Enabled()` 因此为真），
  并为各平台生成签名更新归档与 manifest：
  - App 固定轮询的清单地址：`https://github.com/maculosa/portal/releases/latest/download/update-<target>.json`
  - 清单内版本化归档地址：`https://github.com/maculosa/portal/releases/download/v<版本>/portal-<版本>-<target>.tar.gz`
- **签名与密钥**：更新包用 Ed25519 私钥签名。`mygo build` 读取私钥的顺序是：环境变量
  `MYGO_UPDATER_PRIVATE_KEY`（私钥内容本身）优先，其次 `updates.privateKey` 路径。私钥绝不能提交进
  仓库、写进代码或打印到日志；公钥（`updates.publicKey`）可以公开。`CHANGELOG.md` 必须有与 `version`
  对应的小节（如 `## [1.9.0] - 日期`），否则生成签名归档时会报错。
- **更新窗口语言**：`cmd/portal/main.go` 用 `mygo.Use(native.New(updater.Options{Language: "zh-Hans"}))`
  注册原生更新窗口，固定显示简体中文；设置页「关于 Portal → 检查更新」与后台自动检查共用同一入口。

注意事项：

- **旧版本无法直接升级到新渠道**：1.8.0 及更早不带 `updates` 编译的旧包，二进制里没有烧入更新源与公钥，
  本身不具备应用内自更新能力，无法自动升级到首个带更新的版本；用户需手动下载新版安装包覆盖安装一次。
- **macOS 安装位置**：自动更新会在 `.app` 所在目录写临时文件并替换 bundle，请把 `Portal.app` 放到用户可写的
  安装目录（如 `/Applications`）后再运行，不要直接在挂载的 DMG 上运行。自签名证书（如 `Portal Dev`）
  还能保证覆盖安装后系统授权记录稳定。
- **Windows 自更新**：当前本机无 `makensis` 时 Windows 仍产出便携 `Portal.exe`；mygo 的 Windows 自更新
  直接按更新归档的文件列表替换 exe 所在目录的文件（不依赖 NSIS 安装器）。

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
