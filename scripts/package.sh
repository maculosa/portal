#!/usr/bin/env bash
# 文件：scripts/package.sh
# 功能：用 MyGo 打包 Portal 的各平台安装包；macOS 额外校验代码签名并在 dmg 内附说明。
# 说明：macOS 签名身份优先使用钥匙串里固定的自签名证书（Portal Dev），使每次重装新版本都
#       复用同一条系统授权记录；证书缺失时依次退回 Apple Development 与 ad-hoc。
#       自签名安装包首次打开会被 Gatekeeper 拦截，因此 dmg 内固定放入一份放行说明，
#       内容维护在 resources/首次打开说明.txt。
#       Linux 由 mygo 直接生成 .deb、tar.gz 与 install.sh，没有签名步骤。
#       所有参数原样透传给 `go tool mygo build`，例如 -skip-dmg、-platform、-upload。
# 用法：./scripts/package.sh                       # 打包当前平台的全部产物
#       ./scripts/package.sh -skip-dmg             # macOS 只打包 .app
#       ./scripts/package.sh -platform darwin/universal -upload
#       ./scripts/package.sh -platform linux/amd64 # 只打包 Linux 产物
# 参数：$@ 透传给 mygo build
# 返回：mygo build 的退出码；macOS 签名校验失败时返回非 0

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

# decorate_dmg 往 dmg 内放入「首次打开说明」，随后重新压回只读镜像并用同一身份签名。
# 参数：$1 dmg 路径；$2 说明文件路径；$3 签名身份（"-" 表示 ad-hoc）。
# 返回值：成功返回 0。
# 异常：挂载、复制、转换或签名失败时返回非 0；失败路径也会卸载并清理临时目录。
decorate_dmg() {
    local dmg="$1" note="$2" identity="$3"
    local work mnt

    work=$(mktemp -d)
    mnt="$work/mnt"

    # cleanup 卸载镜像并删除临时目录，成功与失败路径共用。
    cleanup() {
        hdiutil detach "$mnt" >/dev/null 2>&1 || true
        rm -rf "$work"
    }

    if ! mkdir -p "$mnt" ||
        ! hdiutil convert "$dmg" -format UDRW -o "$work/rw" >/dev/null ||
        ! hdiutil attach "$work/rw.dmg" -nobrowse -mountpoint "$mnt" >/dev/null; then
        cleanup
        printf "说明注入失败（无法挂载）：%s\n" "$dmg" >&2
        return 1
    fi

    cp "$note" "$mnt/$(basename "$note")"

    if ! hdiutil detach "$mnt" >/dev/null ||
        ! hdiutil convert "$work/rw.dmg" -format UDZO -imagekey zlib-level=9 -o "$work/final" >/dev/null ||
        ! codesign --force --sign "$identity" "$work/final.dmg"; then
        cleanup
        printf "说明注入失败（无法重压或签名）：%s\n" "$dmg" >&2
        return 1
    fi

    mv "$work/final.dmg" "$dmg"
    cleanup
}

# decorate_dmgs 给产物目录下所有 dmg 注入首次打开说明。
# 参数：$1 产物目录；$2 签名身份。
# 返回值：全部处理成功返回 0；说明文件缺失时跳过并返回 0。
# 异常：任意一个 dmg 处理失败时返回非 0（set -e 会中止后续步骤）。
decorate_dmgs() {
    local out_dir="$1" identity="$2"
    local note="resources/首次打开说明.txt"
    local dmg

    if [ ! -d "$out_dir" ]; then
        return 0
    fi

    if [ ! -f "$note" ]; then
        printf "跳过首次打开说明：缺少 %s\n" "$note" >&2
        return 0
    fi

    while IFS= read -r dmg; do
        [ -n "$dmg" ] || continue
        decorate_dmg "$dmg" "$note" "$identity"
    done < <(find "$out_dir" -maxdepth 2 -type f -name "*.dmg")
}

if ! go tool mygo version >/dev/null 2>&1; then
    printf "错误：go.mod 未声明 MyGo tool，或工具链未就绪。\n" >&2
    printf "      请在 go.mod 中加入 tool github.com/egoist/mygo/cmd/mygo 并执行 go mod tidy。\n" >&2
    exit 1
fi

OUT_DIR=$(resolve_out_dir "$@")

# 非 macOS 没有代码签名与 dmg 说明注入，直接交给 mygo 生成各平台产物。
if [ "$(uname -s)" != "Darwin" ]; then
    go tool mygo build "$@"
    printf "打包完成（%s，无需代码签名）\n" "$(uname -s)"
    exit 0
fi

IDENTITY=$(pick_identity)

go tool mygo build -sign "$IDENTITY" "$@"
verify_apps "$OUT_DIR"
decorate_dmgs "$OUT_DIR" "$IDENTITY"

case "$IDENTITY" in
"-")
    printf "打包完成（ad-hoc 签名：身份随代码变化，系统授权与自动更新链路可能不稳定）\n"
    ;;
*)
    printf "打包完成（签名身份：%s，固定身份可复用已有授权）\n" "$IDENTITY"
    ;;
esac
