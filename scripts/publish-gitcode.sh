#!/usr/bin/env bash
# 文件：scripts/publish-gitcode.sh
# 功能：把当前版本的安装包发布到 GitCode 仓库发行版（Release），面向用户手动下载分发。
# 说明：GitCode 分发安装包（dmg / exe / zip / deb / linux tar.gz / linux install.sh）；
#       应用内自动更新源走 GitHub Releases（mygo.json 的 updates.github），因此 macOS 的
#       更新专用 .tar.gz 与 install.sh 不会上传到 GitCode。脚本可重复执行：发行版已存在
#       时复用，同名附件已存在时跳过，不会重复上传。
# 用法：./scripts/publish-gitcode.sh [-o 产物目录] [-f 附加文件]...
# 环境变量：
#   GITCODE_TOKEN       个人访问令牌（优先使用）
#   GITCODE_TOKEN_FILE  令牌文件路径，默认 ~/.config/gitcode/token
#   GITCODE_OWNER       仓库所属空间，默认 maculosa
#   GITCODE_REPO        仓库路径，默认 portal-mygo
# 返回：0 表示发行版与附件全部就绪；非 0 表示前置校验或上传失败。

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
readonly ROOT_DIR
readonly API_BASE="https://api.gitcode.com/api/v5"
readonly VERSION_FILE="$ROOT_DIR/mygo.json"
readonly CHANGELOG_FILE="$ROOT_DIR/CHANGELOG.md"
readonly OWNER="${GITCODE_OWNER:-maculosa}"
readonly REPO="${GITCODE_REPO:-portal-mygo}"
readonly DEFAULT_TOKEN_FILE="$HOME/.config/gitcode/token"

OUT_DIR=""
declare -a EXTRA_FILES=()

# 函数：currentVersion
# 功能：读取 mygo.json 中的当前版本号。
# 参数：无
# 返回：标准输出打印版本号；解析失败时返回非 0。
currentVersion() {
    local version
    version="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([0-9][0-9.]*\)".*/\1/p' "$VERSION_FILE" |
        head -n 1)"
    if [ -z "$version" ]; then
        printf "无法从 %s 解析版本号\n" "$VERSION_FILE" >&2
        return 1
    fi
    printf "%s" "$version"
}

# 函数：readToken
# 功能：读取 GitCode 访问令牌，环境变量优先，其次读取令牌文件。
# 参数：无
# 返回：标准输出打印令牌；都不可用时返回非 0。
readToken() {
    local token_file="${GITCODE_TOKEN_FILE:-$DEFAULT_TOKEN_FILE}"
    if [ -n "${GITCODE_TOKEN:-}" ]; then
        printf "%s" "$GITCODE_TOKEN"
        return 0
    fi
    if [ -f "$token_file" ]; then
        tr -d '\r\n' < "$token_file"
        return 0
    fi
    printf "错误：缺少 GitCode 访问令牌。\n" >&2
    printf "      请导出 GITCODE_TOKEN，或把令牌写入 %s。\n" "$token_file" >&2
    return 1
}

# 函数：releaseNotes
# 功能：从 CHANGELOG 中提取指定版本的发布说明，作为发行版描述。
# 参数：$1 版本号
# 返回：标准输出打印发布说明；没有对应小节时输出空串。
releaseNotes() {
    local version="$1"
    awk -v version="$version" '
        /^## / {
            if (found) exit
            line = $0
            sub(/^## +/, "", line)
            split(line, fields, " ")
            ver = fields[1]
            gsub(/[\[\]]/, "", ver)
            sub(/^v/, "", ver)
            found = (ver == version)
            next
        }
        found { print }
    ' "$CHANGELOG_FILE"
}

# 函数：ensureRelease
# 功能：确保 tag 对应的发行版存在，不存在时按 CHANGELOG 说明创建。
# 参数：$1 令牌；$2 tag；$3 版本号；$4 发布说明
# 返回：成功返回 0；查询或创建失败返回非 0。
ensureRelease() {
    local token="$1" tag="$2" version="$3" notes="$4"
    local resp code payload

    resp="$(curl -sS --get "$API_BASE/repos/$OWNER/$REPO/releases/tags/$tag" \
        --data-urlencode "access_token=$token" -w '\n%{http_code}')" || {
        printf "查询发行版失败，请检查网络或令牌权限\n" >&2
        return 1
    }
    code="$(printf "%s" "$resp" | tail -n 1)"

    if [ "$code" = "200" ]; then
        printf "发行版 %s 已存在，复用\n" "$tag"
        return 0
    fi
    if [ "$code" != "404" ]; then
        printf "查询发行版失败（HTTP %s）：%s\n" "$code" "$(printf "%s" "$resp" | sed '$d')" >&2
        return 1
    fi

    payload="$(python3 - "$tag" "Portal $version" "$notes" <<'PY'
import json
import sys

print(json.dumps({
    "tag_name": sys.argv[1],
    "name": sys.argv[2],
    "body": sys.argv[3],
    "target_commitish": "main",
}, ensure_ascii=False))
PY
)"

    curl -sS -f -X POST "$API_BASE/repos/$OWNER/$REPO/releases?access_token=$token" \
        -H "Content-Type: application/json" \
        -d "$payload" >/dev/null || {
        printf "创建发行版 %s 失败\n" "$tag" >&2
        return 1
    }
    printf "已创建发行版 %s\n" "$tag"
}

# 函数：releaseAssets
# 功能：列出发行版已上传的附件名称，用于跳过重复上传。
# 参数：$1 令牌；$2 tag
# 返回：标准输出打印每行一个附件名；查询失败返回非 0。
releaseAssets() {
    local token="$1" tag="$2" json
    json="$(curl -sS -f --get "$API_BASE/repos/$OWNER/$REPO/releases/tags/$tag" \
        --data-urlencode "access_token=$token")" || return 1
    python3 -c '
import json
import sys

data = json.load(sys.stdin)
for asset in data.get("assets") or []:
    print(asset.get("name", ""))
' <<<"$json"
}

# 函数：assetName
# 功能：生成发行版附件名；两个 macOS 架构的 dmg 同名，按平台目录追加后缀区分。
# 参数：$1 本地文件路径
# 返回：标准输出打印附件名。
assetName() {
    local file="$1"
    local base dir
    base="$(basename "$file")"
    dir="$(basename "$(dirname "$file")")"
    case "$base" in
        *.dmg)
            case "$dir" in
                darwin-*)
                    printf "%s-%s.dmg" "${base%.dmg}" "$dir"
                    return 0
                    ;;
            esac
            ;;
    esac
    printf "%s" "$base"
}

# 函数：uploadAsset
# 功能：向 GitCode 申请上传地址并以 PUT 上传单个附件。
# 参数：$1 令牌；$2 tag；$3 本地文件路径；$4 附件名
# 返回：成功返回 0；获取上传地址或上传失败返回非 0。
uploadAsset() {
    local token="$1" tag="$2" file="$3" name="$4"
    local size info url
    local -a header_args=()

    size="$(wc -c < "$file" | tr -d ' ')"
    printf "上传 %s（%s 字节）...\n" "$name" "$size"

    info="$(curl -sS -f --get "$API_BASE/repos/$OWNER/$REPO/releases/$tag/upload_url" \
        --data-urlencode "access_token=$token" \
        --data-urlencode "file_name=$name")" || {
        printf "获取 %s 的上传地址失败\n" "$name" >&2
        return 1
    }
    url="$(python3 -c '
import json
import sys

print(json.load(sys.stdin).get("url", ""))
' <<<"$info")"
    if [ -z "$url" ]; then
        printf "上传地址为空：%s\n" "$info" >&2
        return 1
    fi

    while IFS=$'\t' read -r key value; do
        [ -n "$key" ] && header_args+=(-H "$key: $value")
    done < <(python3 -c '
import json
import sys

for key, value in (json.load(sys.stdin).get("headers") or {}).items():
    print(key + "\t" + str(value))
' <<<"$info")

    curl -sS -f -X PUT "${header_args[@]}" --data-binary @"$file" "$url" >/dev/null || {
        printf "上传 %s 失败\n" "$name" >&2
        return 1
    }
    printf "已上传 %s\n" "$name"
}

# 函数：printUsage
# 功能：打印脚本用法。
# 参数：无
# 返回：无。
printUsage() {
    printf "用法：%s [-o 产物目录] [-f 附加文件]...\n" "$0"
    printf "  默认上传各平台安装包（darwin dmg；windows exe/zip；linux deb/tar.gz 与一份 install.sh）。\n"
}

# 函数：parseArgs
# 功能：解析命令行参数。
# 参数：$@ 命令行参数
# 返回：成功返回 0；参数非法返回非 0。
parseArgs() {
    while [ $# -gt 0 ]; do
        case "$1" in
            -o)
                OUT_DIR="${2:-}"
                if [ -z "$OUT_DIR" ]; then
                    printf "-o 需要一个目录参数\n" >&2
                    return 1
                fi
                shift 2
                ;;
            -f)
                if [ -z "${2:-}" ]; then
                    printf "-f 需要一个文件参数\n" >&2
                    return 1
                fi
                EXTRA_FILES+=("$2")
                shift 2
                ;;
            -h | --help)
                printUsage
                exit 0
                ;;
            *)
                printf "未知参数：%s\n" "$1" >&2
                printUsage >&2
                return 1
                ;;
        esac
    done
}

# 函数：collectFiles
# 功能：按平台收集要上传到 GitCode 的安装包文件；兼容 bash 3.2。
# 参数：$1 产物目录
# 返回：通过全局数组 COLLECTED_FILES 返回文件列表；无匹配文件时为空数组。
collectFiles() {
    local dir="$1"
    COLLECTED_FILES=()

    # darwin-* 只收 dmg（更新归档 tar.gz 与 macOS install.sh 属于应用内更新链路）；
    # windows-* 收 exe 与 zip；linux-* 收 deb 与 tar.gz。
    local platform_dir base path
    for platform_dir in "$dir"/*/; do
        [ -d "$platform_dir" ] || continue
        base="$(basename "$platform_dir")"
        case "$base" in
            darwin-*)
                while IFS= read -r path; do
                    [ -n "$path" ] && COLLECTED_FILES+=("$path")
                done < <(find "$platform_dir" -maxdepth 1 -type f -name "*.dmg" | sort)
                ;;
            windows-*)
                while IFS= read -r path; do
                    [ -n "$path" ] && COLLECTED_FILES+=("$path")
                done < <(find "$platform_dir" -maxdepth 1 -type f \( -name "*.exe" -o -name "*.zip" \) | sort)
                ;;
            linux-*)
                while IFS= read -r path; do
                    [ -n "$path" ] && COLLECTED_FILES+=("$path")
                done < <(find "$platform_dir" -maxdepth 1 -type f \( -name "*.deb" -o -name "*.tar.gz" \) | sort)
                ;;
        esac
    done

    # install.sh 只收一份：优先 linux-amd64，缺失时取首个 linux-* 目录的同名脚本。
    local install_script=""
    if [ -f "$dir/linux-amd64/install.sh" ]; then
        install_script="$dir/linux-amd64/install.sh"
    else
        for platform_dir in "$dir"/linux-*/; do
            if [ -f "${platform_dir}install.sh" ]; then
                install_script="${platform_dir}install.sh"
                break
            fi
        done
    fi
    if [ -n "$install_script" ]; then
        COLLECTED_FILES+=("$install_script")
    fi
}

# 函数：main
# 功能：串联校验、创建发行版与上传附件。
# 参数：$@ 命令行参数
# 返回：成功返回 0；任一环节失败返回非 0。
main() {
    parseArgs "$@"

    local version tag token notes
    version="$(currentVersion)"
    tag="v$version"
    token="$(readToken)"
    notes="$(releaseNotes "$version")"

    if [ -z "$OUT_DIR" ]; then
        OUT_DIR="$ROOT_DIR/release/$version"
    fi
    if [ ! -d "$OUT_DIR" ]; then
        printf "产物目录不存在：%s（先执行 make package）\n" "$OUT_DIR" >&2
        return 1
    fi

    local -a files=()
    if [ ${#EXTRA_FILES[@]} -gt 0 ]; then
        files=("${EXTRA_FILES[@]}")
    else
        collectFiles "$OUT_DIR"
        if [ ${#COLLECTED_FILES[@]} -gt 0 ]; then
            files=("${COLLECTED_FILES[@]}")
        fi
    fi
    if [ ${#files[@]} -eq 0 ]; then
        printf "没有可上传的安装包，请先在 %s 下生成各平台产物。\n" "$OUT_DIR" >&2
        return 1
    fi

    ensureRelease "$token" "$tag" "$version" "$notes"

    local existing name
    existing="$(releaseAssets "$token" "$tag")"
    for file in "${files[@]}"; do
        name="$(assetName "$file")"
        if printf "%s\n" "$existing" | grep -qxF "$name"; then
            printf "附件 %s 已存在，跳过\n" "$name"
            continue
        fi
        uploadAsset "$token" "$tag" "$file" "$name"
        existing="${existing}"$'\n'"${name}"
    done

    printf "\n发布完成：https://gitcode.com/%s/%s/releases/tag/%s\n" "$OWNER" "$REPO" "$tag"
}

main "$@"
