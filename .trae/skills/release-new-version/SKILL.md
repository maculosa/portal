---
name: release-new-version
description: 拉取最新代码并按项目流程发布 Portal 新版本到 GitCode 发行版。当用户要求发版、发布新版本、拉取代码后发布、打 tag 并上传安装包时使用。
---

# 发布新版本

按顺序执行，任一步失败即停止并汇报，不要跳过校验直接上传。

## 0. 前置确认

- 确认当前目录是仓库根目录，远程为 `git@gitcode.com:maculosa/portal-mygo.git`。
- 向用户确认版本升级级别（`patch` / `minor` / `major` / 具体版本号）。用户未指定时默认 `patch`，并在动手前告知。
- 签名必须在**交互式前台终端**执行：非交互会话或后台终端拿不到钥匙串授权，`codesign` 会报 `errSecInternalComponent`，即使关闭命令沙箱也一样。
- 需要由代理驱动时，用 AppleScript 在你的 Terminal 窗口里启动，而不是直接跑命令：

```bash
osascript -e 'tell application "Terminal" to do script "cd /Users/mo19/Workspaces/banmao/portal-mygo && make release; echo ===RELEASE_EXIT:$?==="'
osascript -e 'tell application "Terminal" to get contents of selected tab of front window'
```

  最后一条用于读取终端输出判断成败，看 `===RELEASE_EXIT:0===`。

## 1. 拉取代码

```bash
git status --porcelain
git pull --ff-only
```

- 工作区有未提交改动时先停下，让用户决定提交还是暂存；`make bump` 也要求工作区干净。
- 拉取后检查 `git log --oneline -3` 与 `git tag --sort=-creatordate | head -3`，确认本地已是最新且目标版本号未被占用。

## 2. 环境与质量校验

```bash
make doctor
make check
```

- `make doctor` 需要：Go、`go tool mygo`、GitCode 令牌（`GITCODE_TOKEN` 或 `~/.config/gitcode/token`）、macOS 签名身份。
- `make check` = 格式校验 + `go vet` + 全量测试。失败就修，不要用跳过测试换速度。
- 打 Windows 安装器需要 `makensis`；缺失时会退化为免安装 `Portal.exe`，需在汇报中说明。

## 3. 升级版本

```bash
make bump BUMP=patch        # 或 BUMP=minor / BUMP=major
make bump NEW_VERSION=1.8.0 # 指定版本
```

- 版本唯一来源是 `mygo.json` 的 `version`，不要新建 VERSION 文件。
- `bump` 只改 `mygo.json` 与 `CHANGELOG.md`，默认不提交、不打 tag。
- 执行后检查 `CHANGELOG.md` 顶部新增的版本小节：标题形如 `## [x.y.z] - YYYY-MM-DD`，条目来自上次 tag 以来的约定式提交。内容为空或分类错误时先修文案，再继续。

## 4. 提交并打 tag

先向用户展示将要提交的文件与 CHANGELOG 新小节，得到确认后执行：

```bash
git add mygo.json CHANGELOG.md
git commit -m "chore(release): v<版本>"
git tag -a v<版本> -m "Portal v<版本>"
git push origin HEAD --tags
```

- 只暂存这两个文件，不要用 `git add -A`。
- 不要使用 `--force` 推送。
- 推送后用 `git ls-remote --tags origin "v<版本>"` 确认 tag 已到远端。

## 5. 打包并发布

```bash
make release
```

`make release` 会先校验 `v<版本>` 本地 tag 与 GitCode 令牌，然后：

1. `scripts/package.sh` 在 `release/<版本>/` 生成 macOS 双架构 dmg、Windows 安装器、Linux deb/tar.gz/install.sh；
2. `scripts/publish-gitcode.sh` 创建或复用发行版，逐个上传附件。

注意：

- 必须在前台终端运行，原因同第 0 步（签名）。
- 过程可重复执行：发行版已存在会复用，同名附件会跳过，失败后修复再跑不会重复上传。
- 不要删除 `release/<版本>/`，重跑会复用已生成的安装包。
- 打 Windows 安装器需要 `makensis`；macOS 13 及更早无法用 Homebrew 预编译 bottle，源码构建依赖多且易失败，缺失时直接退化为免安装 `Portal.exe`，不要为此卡住发版。

### macOS 13 及更早的打包垫片

mygo v0.8.0 依赖新系统工具能力，旧版 macOS 会中断打包，需把技能自带的垫片前置到 `PATH`：

```bash
PATH="$PWD/.trae/skills/release-new-version/scripts:$PATH" make release
```

- `ditto` 垫片：去掉本机不支持的 `--noclone`，等价于普通拷贝，不影响签名。
- `diskutil` 垫片：让 `diskutil image create from -h` 探测返回失败，回退到 `hdiutil convert`，避免 `Unknown option '--format'`。

垫片只影响本次命令的 `PATH`，不改仓库与系统配置，macOS 14 及以上可直接 `make release`。

## 6. 验收

- 访问 `https://gitcode.com/maculosa/portal-mygo/releases/tag/v<版本>`，确认发行版存在且附件齐全（含两个 macOS dmg、Windows 安装器、Linux 三件套）。
- 汇报：版本号、升级级别、提交哈希、各平台产物名、发行版链接、以及被跳过的步骤（如缺 `makensis` 退化为 `Portal.exe`）。

## 禁止事项

- 不要在 `make check` 失败时继续发布。
- 不要手工编辑 `mygo.json` 的版本号绕过 `make bump`，否则 CHANGELOG 不会同步。
- 不要在未打 tag 时执行 `make release`，脚本会直接报错。
- 不要把 GitCode 令牌写入仓库文件或提交。
