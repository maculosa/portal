#!/usr/bin/env bash
# 文件：render-prototype.sh
# 功能：用 Chrome headless 把单文件原型的指定屏幕渲染成 2x PNG 截图。
# 作者：Portal
# 日期：2026-11-18
#
# 参数：
#   $1 原型 HTML 路径（绝对或相对）
#   $2 屏幕 hash（不带 #），传 - 表示默认屏
#   $3 视口宽度（CSS px）
#   $4 视口高度（CSS px）
#   $5 输出 PNG 路径
# 返回：
#   0 渲染成功；1 输入文件缺失或渲染失败；2 参数不足；3 未找到 Chrome/Chromium。

set -euo pipefail

if [ "$#" -lt 5 ]; then
    echo "usage: $0 <html> <hash|-> <width> <height> <out.png>" >&2
    exit 2
fi

HTML_INPUT="$1"
HASH="$2"
WIDTH="$3"
HEIGHT="$4"
OUT_INPUT="$5"

if [ ! -f "$HTML_INPUT" ]; then
    echo "error: 原型文件不存在：$HTML_INPUT" >&2
    exit 1
fi

HTML="$(cd "$(dirname "$HTML_INPUT")" && pwd)/$(basename "$HTML_INPUT")"
OUTPUT_DIR="$(cd "$(dirname "$OUT_INPUT")" 2>/dev/null && pwd || true)"
if [ -z "$OUTPUT_DIR" ]; then
    mkdir -p "$(dirname "$OUT_INPUT")"
    OUTPUT_DIR="$(cd "$(dirname "$OUT_INPUT")" && pwd)"
fi
OUTPUT="$OUTPUT_DIR/$(basename "$OUT_INPUT")"

CHROME=""
for candidate in \
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    "/Applications/Chromium.app/Contents/MacOS/Chromium" \
    "$(command -v google-chrome || true)" \
    "$(command -v chromium || true)" \
    "$(command -v chromium-browser || true)"; do
    if [ -n "$candidate" ] && [ -x "$candidate" ]; then
        CHROME="$candidate"
        break
    fi
done

if [ -z "$CHROME" ]; then
    echo "error: 未找到 Chrome 或 Chromium，请先安装。" >&2
    exit 3
fi

URL="file://$HTML"
if [ -n "$HASH" ] && [ "$HASH" != "-" ]; then
    URL="$URL#$HASH"
fi

PROFILE="$(mktemp -d)"
cleanup() {
    rm -rf "$PROFILE"
}
trap cleanup EXIT

# virtual-time-budget 必须足够长（>=6000ms），否则会截到动画未完成的空白画面。
"$CHROME" \
    --headless=new \
    --disable-gpu \
    --hide-scrollbars \
    --no-first-run \
    --no-default-browser-check \
    --force-device-scale-factor=2 \
    --window-size="$WIDTH,$HEIGHT" \
    --virtual-time-budget=6000 \
    --user-data-dir="$PROFILE" \
    --screenshot="$OUTPUT" \
    "$URL" >/dev/null 2>&1

if [ ! -s "$OUTPUT" ]; then
    echo "error: 截图未生成或为空：$OUTPUT" >&2
    exit 1
fi

echo "rendered $OUTPUT"
