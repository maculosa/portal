# 文件：Makefile
# 功能：Portal 的统一构建入口，覆盖开发、质量检查、签名、打包与发布。
# 说明：由 skill go-macos-app-build 落地。版本号唯一来源为 mygo.json，与打包器
#       命名产物、更新窗口读取发布说明的行为保持一致。
#       本文件是项目中唯一使用 Tab 缩进的文件，其余 Go 代码遵循 4 空格。
# 用法：make help

# 打开本地文件的命令：macOS 用 open，Linux 用 xdg-open。
OPEN_CMD      ?= $(shell command -v open 2>/dev/null || command -v xdg-open 2>/dev/null || echo true)

# ---- 项目信息 ---------------------------------------------------------
# 本地二进制名用小写 portal；对外产品名由 mygo.json 的 name 决定（Portal）。
APP_NAME      := portal
BUNDLE_ID     := cc.banmao.portal
# 入口包：进程入口集中在 cmd/portal，internal 只放可复用实现。
PKG           := ./cmd/portal
CLI_PKG       := ./cmd/portalctl
CLI_NAME      := portalctl
# 专用自签名证书；当前机器尚未创建，缺失时会降级到 Apple Development 或 ad-hoc。
SIGN_IDENTITY ?= Portal Dev

# ---- 版本号：唯一来源 mygo.json ---------------------------------------
VERSION_FILE  ?= mygo.json
VERSION       ?= $(shell sed -n 's/.*"version" *: *"\([^"]*\)".*/\1/p' $(VERSION_FILE) 2>/dev/null | head -n 1)
VERSION       := $(if $(VERSION),$(VERSION),0.0.0)

# ---- 版本升级参数：NEW_VERSION 优先于 BUMP -----------------------------
BUMP          ?= patch
NEW_VERSION   ?=

# ---- 产物目录 ---------------------------------------------------------
BIN_DIR       := bin
RELEASE_DIR   := release
COVER_FILE    := coverage.out

# ---- 交叉编译与打包目标 -----------------------------------------------
CROSS_TARGETS ?= darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64
# 发布时覆盖 macOS 双架构、Windows 与 Linux 双架构安装包。
PLATFORMS     ?= darwin/amd64,darwin/arm64,windows/amd64,linux/amd64,linux/arm64
RELEASE_ARGS  ?=

# 纯 Go 项目，始终保持零 cgo 依赖。
export CGO_ENABLED := 0

.DEFAULT_GOAL := help
.PHONY: help doctor fmt fmt-check vet deps test test-race cover cover-check cover-packages cover-html check lint ci hooks \
        dev run build cli package release notes bump cross clean

## 帮助

help: ## 显示所有可用指令及说明
	@printf "%s 构建指令（版本 %s）\n\n" "$(APP_NAME)" "$(VERSION)"
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@printf "\n日常：make check / dev / run / build    发布：make bump / package / release\n"

## 环境与质量

doctor: ## 检查 Go、mygo、GitCode 令牌与签名身份是否就绪
	@printf "系统："; uname -s
	@printf "Go："; go version
	@printf "mygo："; go tool mygo version 2>/dev/null || printf "不可用（检查 go.mod 的 tool 指令）\n"
	@printf "GitCode 令牌："; \
	if [ -n "$${GITCODE_TOKEN:-}" ]; then \
		printf "已设置（环境变量）\n"; \
	elif [ -f "$${GITCODE_TOKEN_FILE:-$$HOME/.config/gitcode/token}" ]; then \
		printf "已就绪（%s）\n" "$${GITCODE_TOKEN_FILE:-$$HOME/.config/gitcode/token}"; \
	else \
		printf "未配置（make release 需要）\n"; \
	fi
	@if [ "$$(uname -s)" = "Darwin" ]; then \
		printf "签名身份 %s：" "$(SIGN_IDENTITY)"; \
		if security find-identity -v -p codesigning 2>/dev/null | grep -q "$(SIGN_IDENTITY)"; then \
			printf "已安装\n"; \
		else \
			printf "未安装（构建会降级到 Apple Development 或 ad-hoc）\n"; \
		fi; \
	else \
		printf "签名身份：不适用（%s 无需代码签名）\n" "$$(uname -s)"; \
	fi

fmt: ## 使用 gofmt 格式化全部 Go 代码
	gofmt -w -s .

fmt-check: ## 校验代码格式，存在差异时返回非零退出码
	@out=$$(gofmt -l -s .); \
	if [ -n "$$out" ]; then printf "以下文件格式不符合规范：\n%s\n" "$$out"; exit 1; fi; \
	printf "代码格式检查通过\n"

vet: ## 运行 go vet 静态检查
	go vet ./...

test: ## 运行全部单元测试（禁用结果缓存，避免误判）
	go test -count=1 ./...

test-race: ## 运行带数据竞争检测的测试（较慢，提交前或 CI 使用）
	go test -race -count=1 ./...

# ---- 覆盖率口径 -------------------------------------------------------
# 统一用 -coverpkg 统计 internal 全部包，避免「被别的包测试间接覆盖的包显示 0%」。
COVER_PKG     := ./internal/...
# 总覆盖率下限（百分比）；低于该值 cover-check 失败，用于 CI 守门。
COVER_MIN     ?= 85

# golangci-lint 可执行文件：优先 PATH，其次 GOPATH/bin（go install 的默认落点）。
LINT_BIN      ?= $(shell command -v golangci-lint 2>/dev/null || printf "%s/bin/golangci-lint" "$$(go env GOPATH)")

cover: ## 运行测试并输出总覆盖率（统计 internal 全部包）
	go test -count=1 -coverpkg=$(COVER_PKG) -coverprofile=$(COVER_FILE) ./...
	go tool cover -func=$(COVER_FILE) | tail -n 1

cover-packages: ## 打印每个 internal 包的测试覆盖率（包级口径，不做阈值判断）
	@go test -count=1 -cover ./internal/... 2>/dev/null | \
		sed -n 's#.*\(cc\.banmao\.portal/portal/internal/[^[:space:]]*\).*coverage: \([0-9.]*\)%.*#  \1  \2%#p'

cover-check: cover ## 校验总覆盖率不低于 COVER_MIN（默认 85）
	@total=$$(go tool cover -func=$(COVER_FILE) | tail -n 1 | grep -oE '[0-9]+(\.[0-9]+)?%' | tr -d '%'); \
	if [ -z "$$total" ]; then printf "错误：未能从 $(COVER_FILE) 解析总覆盖率\n"; exit 1; fi; \
	awk -v t="$$total" -v m="$(COVER_MIN)" 'BEGIN { \
		if (t + 0 < m + 0) { \
			printf "总覆盖率 %.1f%% 低于阈值 %.1f%%\n", t, m; exit 1; \
		} \
		printf "总覆盖率 %.1f%%（阈值 %.1f%%）通过\n", t, m; \
	}'

cover-html: cover ## 生成 HTML 覆盖率报告并尝试在浏览器打开
	go tool cover -html=$(COVER_FILE) -o $(COVER_FILE:.out=.html)
	@$(OPEN_CMD) $(COVER_FILE:.out=.html) 2>/dev/null || printf "报告已生成：%s\n" "$(COVER_FILE:.out=.html)"

check: fmt-check vet test ## 提交前一次性执行格式校验、静态检查和测试

deps: ## 校验分层依赖方向（规则见 .golangci.yml 的 depguard）
	@if [ ! -x "$(LINT_BIN)" ]; then \
		printf "未找到 golangci-lint，请先安装：go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest\n"; \
		exit 1; \
	fi
	$(LINT_BIN) run --enable-only depguard ./...

hooks: ## 启用仓库内的 Git 钩子（提交前格式 + vet，推送前测试 + 依赖检查）
	git config core.hooksPath .githooks
	chmod +x .githooks/pre-commit .githooks/pre-push
	@printf "已启用 .githooks：pre-commit = fmt-check + vet，pre-push = test + deps\n"

lint: ## 运行 golangci-lint（规则见 .golangci.yml，需先安装该工具）
	@if [ ! -x "$(LINT_BIN)" ]; then \
		printf "未找到 golangci-lint，请先安装：go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest\n"; \
		exit 1; \
	fi
	$(LINT_BIN) run ./...

ci: fmt-check vet deps lint cover-check ## CI 入口：格式、静态检查、依赖方向、lint 与覆盖率阈值

## 开发与运行

dev: ## 启动 mygo 开发模式（热重载）
	go tool mygo dev

run: build ## 构建签名后的二进制并立即运行
	./$(BIN_DIR)/$(APP_NAME)

## 构建与打包

build: ## 构建本地二进制（macOS 自动签名，Linux 直接构建）
	./scripts/build.sh

cli: ## 构建只读命令行 portalctl 到 bin/portalctl
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(CLI_NAME) $(CLI_PKG)

package: ## 打包各平台安装包到 release/<版本>（macOS 本机签名，Linux 无需签名）
	./scripts/package.sh -platform "$(PLATFORMS)" -o "$(RELEASE_DIR)/$(VERSION)" $(RELEASE_ARGS)

## 版本与变更记录

notes: ## 输出上次 tag 以来的变更草稿，可粘贴到 CHANGELOG
	./scripts/release.sh notes

bump: ## 升级版本并更新 CHANGELOG（只改文件，不提交、不打 tag）
	GIT_COMMIT=0 ./scripts/release.sh bump $(if $(NEW_VERSION),$(NEW_VERSION),$(BUMP))

## 发布

release: ## 打包并发布到 GitCode（安装包）与 GitHub Releases（应用内自动更新源）
	@if ! git rev-parse -q --verify "refs/tags/v$(VERSION)" >/dev/null; then \
		printf "错误：v%s 尚未打 tag，请先执行 make bump 并提交、打 tag\n" "$(VERSION)"; exit 1; \
	fi
	@if [ -z "$${GITCODE_TOKEN:-}" ] && \
		[ ! -f "$${GITCODE_TOKEN_FILE:-$$HOME/.config/gitcode/token}" ]; then \
		printf "错误：缺少 GitCode 访问令牌，无法创建发行版并上传安装包。\n"; \
		printf "      请导出 GITCODE_TOKEN，或把令牌写入 ~/.config/gitcode/token。\n"; exit 1; \
	fi
	@command -v gh >/dev/null 2>&1 || { \
		printf "错误：未找到 GitHub CLI（gh），无法上传应用内自动更新产物。\n"; \
		printf "      请先安装 gh（macOS 可执行 brew install gh）后重试。\n"; exit 1; \
	}
	@gh auth status >/dev/null 2>&1 || { \
		printf "错误：gh 尚未登录 GitHub，无法上传应用内自动更新产物。\n"; \
		printf "      请先执行 gh auth login 完成登录后重试。\n"; exit 1; \
	}
	@if [ -z "$${MYGO_UPDATER_PRIVATE_KEY:-}" ]; then \
		key_path=$$(python3 -c 'import json, os; print(os.path.expanduser(json.load(open("$(VERSION_FILE)"))["updates"].get("privateKey", "")))'); \
		if [ -z "$$key_path" ] || [ ! -s "$$key_path" ]; then \
			printf "错误：找不到更新签名私钥，无法签名更新包。\n"; \
			printf "      请设置 MYGO_UPDATER_PRIVATE_KEY（私钥内容），或确认 mygo.json 的 updates.privateKey 指向可读取的非空文件。\n"; exit 1; \
		fi; \
	fi
	@set -e; \
	UPDATE_GH_REPO=$$(python3 -c 'import json; print(json.load(open("$(VERSION_FILE)"))["updates"]["github"])'); \
	TAG_PREFIX=$$(python3 -c 'import json; print(json.load(open("$(VERSION_FILE)"))["updates"].get("tagPrefix") or "v")'); \
	./scripts/package.sh -platform "$(PLATFORMS)" -o "$(RELEASE_DIR)/$(VERSION)" -upload $(RELEASE_ARGS); \
	./scripts/publish-gitcode.sh -o "$(RELEASE_DIR)/$(VERSION)"; \
	gh release edit "$${TAG_PREFIX}$(VERSION)" --repo "$$UPDATE_GH_REPO" --draft=false --latest; \
	printf "\n发布成功！\n  GitCode 安装包：https://gitcode.com/maculosa/portal-mygo/releases/tag/v$(VERSION)\n  自动更新源：https://github.com/%s/releases/latest\n" "$$UPDATE_GH_REPO"

cross: ## 生成纯 Go 交叉编译二进制，验证多平台可编译性
	@set -e; \
	for target in $(CROSS_TARGETS); do \
		os=$${target%/*}; arch=$${target#*/}; \
		suffix=""; [ "$$os" = "windows" ] && suffix=".exe"; \
		out="$(BIN_DIR)/$$os-$$arch/$(APP_NAME)$$suffix"; \
		cli_out="$(BIN_DIR)/$$os-$$arch/$(CLI_NAME)$$suffix"; \
		mkdir -p "$$(dirname $$out)"; \
		printf "编译 %s/%s -> %s\n" "$$os" "$$arch" "$$out"; \
		GOOS=$$os GOARCH=$$arch go build -o "$$out" $(PKG); \
		printf "编译 %s/%s -> %s\n" "$$os" "$$arch" "$$cli_out"; \
		GOOS=$$os GOARCH=$$arch go build -o "$$cli_out" $(CLI_PKG); \
	done

## 清理

clean: ## 清理构建产物与覆盖率报告
	rm -rf $(BIN_DIR) $(RELEASE_DIR) build build-* $(COVER_FILE) $(COVER_FILE:.out=.html)
	@printf "已清理本地构建产物\n"
