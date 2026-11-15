#!/usr/bin/env bash
# 文件：scripts/build.sh
# 功能：构建并签名 Portal 的本地可执行文件。
# 说明：macOS 的签名身份会影响系统授权与自动更新的稳定性。ad-hoc 签名的身份是每次
#       编译都会变化的 cdhash；这里优先使用固定在钥匙串里的自签名证书（Portal Dev）
#       与固定标识 cc.banmao.portal，与 .app 打包保持一致。证书缺失时依次退回
#       Apple Development 与 ad-hoc，保证换一台机器也能构建。
#       Linux 没有代码签名概念，直接构建零 cgo 的二进制。
#       产物固定放在 bin/，避免可执行文件与工作目录同名时被 codesign 误判成旧式 bundle。
# 用法：./scripts/build.sh，运行：./bin/portal
set -euo pipefail

# 切换到项目根目录，保证产物统一输出到 bin/。
cd "$(dirname "$0")/.."

# pick_identity 选择可用的代码签名身份。
# 参数：无。
# 返回值：输出到标准输出的身份名称；只能 ad-hoc 时输出 "-"。
# 异常：security 查询失败时按没有证书处理，不影响后续 ad-hoc 构建。
pick_identity() {
    local list apple
    list=$(security find-identity -v -p codesigning 2>/dev/null || true)

    if printf '%s\n' "$list" | grep -q '"Portal Dev"'; then
        echo "Portal Dev"
        return
    fi

    apple=$(printf '%s\n' "$list" |
        sed -n 's/.*"\(Apple Development: [^"]*\)".*/\1/p' |
        head -n 1)
    if [ -n "$apple" ]; then
        echo "$apple"
        return
    fi

    echo "-"
}

mkdir -p bin

# 非 macOS：跳过签名，直接构建并替换正式产物。
if [ "$(uname -s)" != "Darwin" ]; then
    CGO_ENABLED=0 go build -o bin/portal.tmp ./cmd/portal
    mv -f bin/portal.tmp bin/portal
    echo "已构建 bin/portal（$(uname -s)，无需代码签名）"
    exit 0
fi

IDENTITY=$(pick_identity)

CGO_ENABLED=0 go build -o bin/portal.tmp ./cmd/portal

# 构建或签名失败时不留下半成品，避免下次误用旧的临时文件。
trap 'rm -f bin/portal.tmp' EXIT

codesign --force --sign "$IDENTITY" --identifier cc.banmao.portal bin/portal.tmp
codesign --verify --strict bin/portal.tmp
mv -f bin/portal.tmp bin/portal
trap - EXIT
codesign --verify --strict bin/portal

case "$IDENTITY" in
"-")
    echo "已构建 bin/portal（ad-hoc 签名：身份随代码变化，系统授权与自动更新链路可能不稳定）"
    ;;
*)
    echo "已构建并签名 bin/portal（签名身份：$IDENTITY / cc.banmao.portal）"
    ;;
esac
