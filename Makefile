# 文件：Makefile
# 功能：Portal 的统一构建入口，覆盖开发、质量检查、签名、打包与发布。
# 说明：由 skill go-macos-app-build 落地。版本号唯一来源为 mygo.json，与打包器
#       命名产物、更新窗口读取发布说明的行为保持一致。
#       本文件是项目中唯一使用 Tab 缩进的文件，其余 Go 代码遵循 4 空格。
# 用法：make help

# ---- 项目信息 ---------------------------------------------------------
# 本地二进制名用小写 portal；对外产品名由 mygo.json 的 name 决定（Portal）。
APP_NAME      := portal
BUNDLE_ID     := cc.banmao.portal
PKG           := .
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
CROSS_TARGETS ?= darwin/arm64 darwin/amd64 linux/amd64 windows/amd64
PLATFORMS     ?= darwin/universal
RELEASE_ARGS  ?=

# 纯 Go 项目，始终保持零 cgo 依赖。
export CGO_ENABLED := 0

.DEFAULT_GOAL := help
.PHONY: help doctor fmt fmt-check vet test cover cover-html check dev run build \
        package release notes bump cross clean

## 帮助

help: ## 显示所有可用指令及说明
	@printf "%s 构建指令（版本 %s）\n\n" "$(APP_NAME)" "$(VERSION)"
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@printf "\n日常：make check / dev / run / build    发布：make bump / package / release\n"

## 环境与质量

doctor: ## 检查 Go、mygo、R2 凭据与更新私钥是否就绪
	@printf "Go："; go version
	@printf "mygo："; go tool mygo version 2>/dev/null || printf "不可用（检查 go.mod 的 tool 指令）\n"
	@printf "R2 凭据："; \
	if [ -n "$${AWS_ACCESS_KEY_ID:-}" ] && [ -n "$${AWS_SECRET_ACCESS_KEY:-}" ]; then \
		printf "已设置\n"; \
	else \
		printf "未设置（make release 需要 AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY）\n"; \
	fi
	@printf "更新私钥："; \
	if [ -n "$${MYGO_UPDATER_PRIVATE_KEY:-}" ]; then \
		printf "已通过环境变量提供\n"; \
	elif [ -f "$$HOME/Library/Application Support/mygo/update-keys/mygo-update.key" ]; then \
		printf "已存在\n"; \
	else \
		printf "缺失（执行 go tool mygo keygen 生成）\n"; \
	fi
	@printf "签名身份 %s：" "$(SIGN_IDENTITY)"; \
	if security find-identity -v -p codesigning 2>/dev/null | grep -q "$(SIGN_IDENTITY)"; then \
		printf "已安装\n"; \
	else \
		printf "未安装（构建会降级到 Apple Development 或 ad-hoc）\n"; \
	fi

fmt: ## 使用 gofmt 格式化全部 Go 代码
	gofmt -w -s .

fmt-check: ## 校验代码格式，存在差异时返回非零退出码
	@out=$$(gofmt -l -s .); \
	if [ -n "$$out" ]; then printf "以下文件格式不符合规范：\n%s\n" "$$out"; exit 1; fi; \
	printf "代码格式检查通过\n"

vet: ## 运行 go vet 静态检查
	go vet ./...

test: ## 运行全部单元测试
	go test ./...

cover: ## 运行测试并输出函数级覆盖率统计
	go test -coverprofile=$(COVER_FILE) ./...
	go tool cover -func=$(COVER_FILE) | tail -n 1

cover-html: cover ## 生成 HTML 覆盖率报告并尝试在浏览器打开
	go tool cover -html=$(COVER_FILE) -o $(COVER_FILE:.out=.html)
	@open $(COVER_FILE:.out=.html) 2>/dev/null || printf "报告已生成：%s\n" "$(COVER_FILE:.out=.html)"

check: fmt-check vet test ## 提交前一次性执行格式校验、静态检查和测试

## 开发与运行

dev: ## 启动 mygo 开发模式（热重载）
	go tool mygo dev

run: build ## 构建签名后的二进制并立即运行
	./$(BIN_DIR)/$(APP_NAME)

## 构建与打包

build: ## 构建并用固定证书签名的本地二进制（bin/portal）
	./scripts/build.sh

package: ## 打包 .app 与 .dmg 到 release/<版本>（本机签名，不上传）
	./scripts/package.sh -o "$(RELEASE_DIR)/$(VERSION)" $(RELEASE_ARGS)

## 版本与变更记录

notes: ## 输出上次 tag 以来的变更草稿，可粘贴到 CHANGELOG
	./scripts/release.sh notes

bump: ## 升级版本并更新 CHANGELOG（只改文件，不提交、不打 tag）
	GIT_COMMIT=0 ./scripts/release.sh bump $(if $(NEW_VERSION),$(NEW_VERSION),$(BUMP))

## 发布

release: ## 打包并上传到 Cloudflare R2（要求 tag、S3 凭据与更新私钥）
	@if ! git rev-parse -q --verify "refs/tags/v$(VERSION)" >/dev/null; then \
		printf "错误：v%s 尚未打 tag，请先执行 make bump 并提交、打 tag\n" "$(VERSION)"; exit 1; \
	fi
	@if [ -z "$${AWS_ACCESS_KEY_ID:-}" ] || [ -z "$${AWS_SECRET_ACCESS_KEY:-}" ]; then \
		printf "错误：未设置 AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY，无法上传更新包到 R2。\n"; \
		printf "      请在 Cloudflare 控制台创建 R2 的 S3 API 令牌，并导出其 Access Key ID 与 Secret Access Key。\n"; exit 1; \
	fi
	@if [ -z "$${MYGO_UPDATER_PRIVATE_KEY:-}" ] && \
		[ ! -f "$$HOME/Library/Application Support/mygo/update-keys/mygo-update.key" ]; then \
		printf "错误：缺少更新签名私钥，无法生成签名更新包。\n"; \
		printf "      执行 go tool mygo keygen 生成，或用 MYGO_UPDATER_PRIVATE_KEY 提供。\n"; exit 1; \
	fi
	./scripts/package.sh -upload -platform "$(PLATFORMS)" -o "$(RELEASE_DIR)/$(VERSION)" $(RELEASE_ARGS)

cross: ## 生成纯 Go 交叉编译二进制，验证多平台可编译性
	@set -e; \
	for target in $(CROSS_TARGETS); do \
		os=$${target%/*}; arch=$${target#*/}; \
		suffix=""; [ "$$os" = "windows" ] && suffix=".exe"; \
		out="$(BIN_DIR)/$$os-$$arch/$(APP_NAME)$$suffix"; \
		mkdir -p "$$(dirname $$out)"; \
		printf "编译 %s/%s -> %s\n" "$$os" "$$arch" "$$out"; \
		GOOS=$$os GOARCH=$$arch go build -o "$$out" $(PKG); \
	done

## 清理

clean: ## 清理构建产物与覆盖率报告
	rm -rf $(BIN_DIR) $(RELEASE_DIR) build build-* $(COVER_FILE) $(COVER_FILE:.out=.html)
	@printf "已清理本地构建产物\n"
