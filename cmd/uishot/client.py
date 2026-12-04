#!/usr/bin/env python3
"""uishot 客户端：连接 mygo automation socket，截主窗口与设置窗口。

用法：
    python3 cmd/uishot/client.py <socket路径> [输出目录] [--prefix graphite-phase0]

流程：windows 列出窗口 -> idle 等界面稳定 -> capture 主窗口存
<prefix>-main.png；向主窗口发送 Cmd+, 打开设置 -> idle -> capture 设置窗口存
<prefix>-settings.png。协议见 mygo/plugins/automation/protocol.go。
"""

import base64
import json
import os
import socket
import sys
import time


class Client:
    def __init__(self, path):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(60)
        self.sock.connect(path)
        self.buf = b""
        self.next_id = 0

    def call(self, method, params=None):
        self.next_id += 1
        req = {"id": self.next_id, "method": method}
        if params is not None:
            req["params"] = params
        self.sock.sendall(json.dumps(req).encode() + b"\n")
        while b"\n" not in self.buf:
            chunk = self.sock.recv(1 << 20)
            if not chunk:
                raise RuntimeError("connection closed")
            self.buf += chunk
        line, self.buf = self.buf.split(b"\n", 1)
        resp = json.loads(line)
        if resp.get("error"):
            raise RuntimeError(f"{method}: {resp['error']}")
        return resp.get("result") or {}

    def windows(self):
        return self.call("windows")["windows"]

    def idle(self, window, timeout_ms=10000):
        try:
            self.call("idle", {"window": window, "timeout": timeout_ms})
        except RuntimeError as e:
            # 界面持续动画时 idle 可能超时，截图仍可进行。
            print(f"warn: idle window {window}: {e}", file=sys.stderr)

    def capture(self, window, out_path):
        r = self.call("capture", {"window": window})
        png = base64.b64decode(r["png"])
        with open(out_path, "wb") as f:
            f.write(png)
        print(f"saved {out_path} ({r.get('width')}x{r.get('height')}, {len(png)} bytes)")


def wait_socket(path, seconds=30):
    deadline = time.time() + seconds
    while time.time() < deadline:
        if os.path.exists(path):
            return
        time.sleep(0.2)
    raise RuntimeError(f"socket not found: {path}")


def main():
    if len(sys.argv) < 2:
        print(__doc__)
        sys.exit(1)
    sock_path = sys.argv[1]
    out_dir = sys.argv[2] if len(sys.argv) > 2 else ".mygo"
    prefix = "graphite-phase0"
    if "--prefix" in sys.argv:
        prefix = sys.argv[sys.argv.index("--prefix") + 1]
    os.makedirs(out_dir, exist_ok=True)

    wait_socket(sock_path)
    c = Client(sock_path)

    # 等主窗口出现（启动早期 windows 可能为空）。主窗口标题会随项目动态变化
    # （如「my-app · 概览」），启动时唯一的可见内容窗口即主窗口。
    main_win = None
    for _ in range(50):
        ws = c.windows()
        visible = [w for w in ws if w["visible"] and w["kind"] == "content"]
        if visible:
            main_win = max(visible, key=lambda w: w["bounds"]["width"] * w["bounds"]["height"])
            break
        time.sleep(0.2)
    if not main_win:
        raise RuntimeError(f"main window not found, windows={c.windows()}")
    mid = main_win["id"]
    print(f"main window id={mid} bounds={main_win['bounds']}")

    c.idle(mid)
    time.sleep(0.5)  # 让后台探测 / 首帧异步刷新落定
    c.idle(mid)
    c.capture(mid, os.path.join(out_dir, f"{prefix}-main.png"))

    # Cmd+, 打开设置窗口（keymap.go 的 actAppSettings 默认键位）。
    c.call("input", {"window": mid, "events": [{"type": "key", "key": "Cmd+,"}]})
    settings_win = None
    for _ in range(50):
        ws = c.windows()
        settings_win = next((w for w in ws if w["id"] != mid and w["visible"]), None)
        if settings_win:
            break
        time.sleep(0.2)
    if not settings_win:
        raise RuntimeError(f"settings window not found, windows={c.windows()}")
    sid = settings_win["id"]
    print(f"settings window id={sid} bounds={settings_win['bounds']}")

    c.idle(sid)
    time.sleep(0.3)
    c.idle(sid)
    c.capture(sid, os.path.join(out_dir, f"{prefix}-settings.png"))


if __name__ == "__main__":
    main()