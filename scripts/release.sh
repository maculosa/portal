#!/usr/bin/env bash
# 文件：scripts/release.sh
# 功能：从约定式提交生成 CHANGELOG 草稿，并执行版本号升级。
# 说明：版本号的唯一来源是 mygo.json，与打包器命名产物、更新窗口读取发布说明的行为
#       保持一致。默认只改版本文件与 CHANGELOG，不创建提交与 tag；需要由人确认后再
#       手动提交并打 tag，避免与正在进行的开发改动混在一起。
# 用法：./scripts/release.sh notes
#       ./scripts/release.sh bump patch|minor|major|x.y.z
# 环境变量：GIT_COMMIT=1 时额外创建 chore(release) 提交与 v<版本> tag（默认 0）。
# 返回：0 表示成功；非 0 表示前置校验失败或命令执行失败。

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
readonly ROOT_DIR
readonly CHANGELOG_FILE="$ROOT_DIR/CHANGELOG.md"
readonly VERSION_FILE="$ROOT_DIR/mygo.json"
# CHANGELOG 中「未发布」小节的标题文字。
readonly UNRELEASED_HEADING="未发布"
readonly TAG_PREFIX="v"
readonly GIT_COMMIT="${GIT_COMMIT:-0}"

# 函数：currentVersion
# 功能：读取 mygo.json 中的当前版本号。
# 参数：无
# 返回：标准输出打印版本号；解析失败时返回非 0。
currentVersion() {
    local version
    version="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([0-9][0-9.]*\)".*/\1/p' "$VERSION_FILE" | head -n 1)"
    if [ -z "$version" ]; then
        printf "无法从 %s 解析版本号\n" "$VERSION_FILE" >&2
        return 1
    fi
    printf "%s" "$version"
}

# 函数：lastTag
# 功能：获取最近一次版本 tag。
# 参数：无
# 返回：标准输出打印 tag；仓库尚无 tag 时打印空串。
lastTag() {
    git -C "$ROOT_DIR" describe --tags --abbrev=0 2>/dev/null || true
}

# 函数：collectNotes
# 功能：收集上次 tag 以来的提交，按约定式提交类型分组生成 Markdown 列表。
# 参数：无
# 返回：标准输出打印分组后的变更条目，无提交时为空。
collectNotes() {
    local range="HEAD"
    local tag
    tag="$(lastTag)"
    if [ -n "$tag" ]; then
        range="$tag..HEAD"
    fi

    git -C "$ROOT_DIR" log "$range" --pretty=format:%s | awk '
        BEGIN {
            order[1] = "新增"; order[2] = "修复"; order[3] = "性能"; order[4] = "重构"
            order[5] = "文档"; order[6] = "测试"; order[7] = "其他"
        }
        {
            line = $0
            category = "其他"
            body = line
            if (match(line, /^[a-z]+(\([^)]*\))?: /)) {
                head = substr(line, 1, RLENGTH)
                sub(/: .*/, "", head)
                sub(/\(.*/, "", head)
                body = substr(line, RLENGTH + 1)
                if (head == "feat") category = "新增"
                else if (head == "fix") category = "修复"
                else if (head == "perf") category = "性能"
                else if (head == "refactor") category = "重构"
                else if (head == "docs") category = "文档"
                else if (head == "test") category = "测试"
            }
            if (body != "") {
                items[category] = items[category] "- " body "\n"
            }
        }
        END {
            first = 0
            for (i = 1; i <= 7; i++) {
                category = order[i]
                if (items[category] == "") continue
                if (first) printf "\n"
                printf "### %s\n\n%s", category, items[category]
                first = 1
            }
        }
    '
}

# 函数：nextVersion
# 功能：根据升级级别或显式版本号计算目标版本。
# 参数：$1 当前版本号；$2 patch/minor/major 或形如 x.y.z 的版本号。
# 返回：标准输出打印目标版本号；参数非法时返回非 0。
nextVersion() {
    local current="$1"
    local mode="$2"
    local major minor patch

    if [[ "$mode" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        printf "%s" "$mode"
        return 0
    fi

    if ! [[ "$current" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        printf "当前版本号 %s 不符合 x.y.z 格式，无法自动递增，请显式传入版本号\n" "$current" >&2
        return 1
    fi

    IFS='.' read -r major minor patch <<< "$current"
    case "$mode" in
        patch)
            patch=$((patch + 1))
            ;;
        minor)
            minor=$((minor + 1))
            patch=0
            ;;
        major)
            major=$((major + 1))
            minor=0
            patch=0
            ;;
        *)
            printf "未知升级级别：%s（可用 patch/minor/major 或 x.y.z）\n" "$mode" >&2
            return 1
            ;;
    esac
    printf "%s.%s.%s" "$major" "$minor" "$patch"
}

# 函数：insertChangelog
# 功能：在 CHANGELOG 的「未发布」小节后插入新版本条目。
# 参数：$1 新版本号；$2 变更条目文本（可为空）。
# 返回：成功返回 0；缺少未发布小节时返回非 0。
insertChangelog() {
    local version="$1"
    local notes="$2"
    local block_file tmp
    local heading_re="^## \\[${UNRELEASED_HEADING}\\]"
    # 供 awk 做字面前缀匹配：不用正则是因为 macOS awk 的 -v 会吃掉 `\[` 的反斜杠，
    # 使 `^## \[未发布\]` 退化成字符类，插入会静默失效。
    local heading_text="## [${UNRELEASED_HEADING}]"

    if ! grep -q "$heading_re" "$CHANGELOG_FILE"; then
        printf "%s 缺少 ## [%s] 小节\n" "$CHANGELOG_FILE" "$UNRELEASED_HEADING" >&2
        return 1
    fi

    block_file="$(mktemp)"
    {
        printf "## [%s] - %s\n" "$version" "$(date +%F)"
        if [ -n "$notes" ]; then
            printf "\n%s\n" "$notes"
        fi
    } > "$block_file"

    tmp="$(mktemp)"
    awk -v blockFile="$block_file" -v headingText="$heading_text" '
        BEGIN {
            while ((getline line < blockFile) > 0) {
                block = block line "\n"
            }
        }
        { print }
        index($0, headingText) == 1 && !done {
            print ""
            printf "%s", block
            done = 1
        }
    ' "$CHANGELOG_FILE" > "$tmp"
    mv "$tmp" "$CHANGELOG_FILE"
    rm -f "$block_file"
}

# 函数：updateVersionFile
# 功能：把目标版本号写入 mygo.json，并校验写入结果。
# 参数：$1 新版本号
# 返回：成功返回 0；写入后校验失败返回非 0。
updateVersionFile() {
    local version="$1"
    sed -i '' -E "s/(\"version\"[[:space:]]*:[[:space:]]*\")[0-9][0-9.]*(\")/\1${version}\2/" "$VERSION_FILE"

    if ! grep -q "\"version\": \"${version}\"" "$VERSION_FILE"; then
        printf "写入版本号后校验失败，请检查 %s\n" "$VERSION_FILE" >&2
        return 1
    fi
}

# 函数：bumpVersion
# 功能：校验工作区、生成变更条目、升级版本号，并按 GIT_COMMIT 决定是否提交与打 tag。
# 参数：$1 patch/minor/major 或显式版本号
# 返回：成功返回 0；前置校验失败返回非 0。
bumpVersion() {
    local mode="$1"
    local current next notes changelog_backup version_backup

    if [ -n "$(git -C "$ROOT_DIR" status --porcelain)" ]; then
        printf "工作区存在未提交改动，请先提交或暂存后再执行 bump\n" >&2
        return 1
    fi

    current="$(currentVersion)"
    next="$(nextVersion "$current" "$mode")"

    if git -C "$ROOT_DIR" rev-parse -q --verify "refs/tags/${TAG_PREFIX}${next}" >/dev/null; then
        printf "tag %s%s 已存在\n" "$TAG_PREFIX" "$next" >&2
        return 1
    fi
    if [ "$next" = "$current" ]; then
        printf "目标版本 %s 与当前版本相同，未做任何改动\n" "$next" >&2
        return 1
    fi

    notes="$(collectNotes)"
    changelog_backup="$(mktemp)"
    version_backup="$(mktemp)"
    cp "$CHANGELOG_FILE" "$changelog_backup"
    cp "$VERSION_FILE" "$version_backup"

    if ! insertChangelog "$next" "$notes"; then
        cp "$changelog_backup" "$CHANGELOG_FILE"
        rm -f "$changelog_backup" "$version_backup"
        return 1
    fi
    if ! updateVersionFile "$next"; then
        cp "$changelog_backup" "$CHANGELOG_FILE"
        cp "$version_backup" "$VERSION_FILE"
        rm -f "$changelog_backup" "$version_backup"
        return 1
    fi
    rm -f "$changelog_backup" "$version_backup"

    if [ "$GIT_COMMIT" = "1" ]; then
        git -C "$ROOT_DIR" add "$VERSION_FILE" "$CHANGELOG_FILE"
        git -C "$ROOT_DIR" commit -m "chore(release): ${TAG_PREFIX}${next}"
        git -C "$ROOT_DIR" tag -a "${TAG_PREFIX}${next}" -m "Portal ${TAG_PREFIX}${next}"
        printf "\n版本已升级：%s -> %s\n" "$current" "$next"
        printf "后续步骤：\n"
        printf "  1. 推送提交与 tag：git push origin HEAD --tags\n"
        printf "  2. 打包发布物：make release\n"
        return
    fi

    printf "\n版本文件与 CHANGELOG 已更新：%s -> %s（未提交）\n" "$current" "$next"
    printf "后续步骤：\n"
    printf "  1. 检查 CHANGELOG 后提交，并打 tag：git tag -a %s%s -m \"Portal %s%s\"\n" \
        "$TAG_PREFIX" "$next" "$TAG_PREFIX" "$next"
    printf "  2. 打包发布物：make release\n"
}

# 函数：printUsage
# 功能：打印脚本用法。
# 参数：无
# 返回：无
printUsage() {
    printf "用法：\n"
    printf "  %s notes                 输出上次 tag 以来的变更草稿\n" "$0"
    printf "  %s bump patch|minor|major|x.y.z   升级版本号并更新 CHANGELOG\n" "$0"
    printf "环境变量：GIT_COMMIT=1 额外创建提交与 tag（默认 0，只改文件）\n"
}

# 函数：main
# 功能：解析子命令并分发执行。
# 参数：$@ 子命令与参数
# 返回：子命令的退出码；参数错误返回 1。
main() {
    case "${1:-}" in
        notes)
            collectNotes
            printf "\n"
            ;;
        bump)
            if [ -z "${2:-}" ]; then
                printUsage >&2
                return 1
            fi
            bumpVersion "$2"
            ;;
        *)
            printUsage >&2
            return 1
            ;;
    esac
}

main "$@"
