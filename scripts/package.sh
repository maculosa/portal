#!/usr/bin/env bash
# 文件：scripts/package.sh
# 功能：用 MyGo 打包 Portal 的 .app 与 .dmg，并校验代码签名。
# 说明：签名身份优先使用钥匙串里固定的自签名证书（Portal Dev），使每次重装新版本都
#       复用同一条系统授权记录；证书缺失时依次退回 Apple Development 与 ad-hoc。
#       所有参数原样透传给 `go tool mygo build`，例如 -skip-dmg、-platform、-upload。
# 用法：./scripts/package.sh                       # 打包 .app 与 .dmg
#       ./scripts/package.sh -skip-dmg             # 只打包 .app
#       ./scripts/package.sh -platform darwin/universal -upload
# 参数：$@ 透传给 mygo build
# 返回：mygo build 的退出码；签名校验失败时返回非 0

set -euo pipefail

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

# verify_apps 校验构建产物的代码签名。
# 参数：$1 产物目录。
# 返回值：全部通过返回 0；校验失败返回非 0。
# 异常：目录不存在或没有 .app 时直接返回，不视为错误。
verify_apps() {
    local out_dir="$1"
    local app

    if [ ! -d "$out_dir" ]; then
        return 0
    fi

    while IFS= read -r app; do
        [ -n "$app" ] || continue
        if ! codesign --verify --strict "$app"; then
            printf "签名校验失败：%s\n" "$app" >&2
            return 1
        fi
    done < <(find "$out_dir" -maxdepth 3 -type d -name "*.app")
}

# resolve_out_dir 解析 mygo build 的输出目录。
# 参数：$@ 透传给 mygo build 的参数。
# 返回值：标准输出打印输出目录；优先 -o 参数，其次 mygo.json 的 out，最后 build。
# 异常：无。
resolve_out_dir() {
    local args=("$@")
    local i out=""

    for ((i = 0; i < ${#args[@]}; i++)); do
        case "${args[i]}" in
        -o)
            out="${args[i + 1]:-}"
            ;;
        -o=*)
            out="${args[i]#-o=}"
            ;;
        esac
    done

    if [ -n "$out" ]; then
        printf "%s" "$out"
        return
    fi

    out=$(sed -n 's/.*"out"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json 2>/dev/null | head -n 1)
    printf "%s" "${out:-build}"
}

if ! go tool mygo version >/dev/null 2>&1; then
    printf "错误：go.mod 未声明 MyGo tool，或工具链未就绪。\n" >&2
    printf "      请在 go.mod 中加入 tool github.com/egoist/mygo/cmd/mygo 并执行 go mod tidy。\n" >&2
    exit 1
fi

IDENTITY=$(pick_identity)
OUT_DIR=$(resolve_out_dir "$@")

go tool mygo build -sign "$IDENTITY" "$@"
verify_apps "$OUT_DIR"

case "$IDENTITY" in
"-")
    printf "打包完成（ad-hoc 签名：身份随代码变化，系统授权与自动更新链路可能不稳定）\n"
    ;;
*)
    printf "打包完成（签名身份：%s，固定身份可复用已有授权）\n" "$IDENTITY"
    ;;
esac
