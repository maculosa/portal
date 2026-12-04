#!/usr/bin/env python3
"""遍历全部界面并截图：项目页签、全局模块、命令面板、设置各分类、引导各步骤。

用法：
    python3 cmd/uishot/shots.py <socket路径> [输出目录] [--prefix cur] [--main]

--main 只截主窗口各屏（默认全部）。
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
        self.sock.settimeout(120)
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

    def tree(self, window):
        return self.call("tree", {"window": window})

    def idle(self, window, timeout_ms=8000):
        try:
            self.call("idle", {"window": window, "timeout": timeout_ms})
        except RuntimeError as e:
            print(f"warn: idle {window}: {e}", file=sys.stderr)

    def press(self, window, node_id):
        self.call("act", {"window": window, "id": str(node_id), "action": "press"})

    def key(self, window, combo):
        self.call("input", {"window": window, "events": [{"type": "key", "key": combo}]})

    def capture(self, window, out_path):
        r = self.call("capture", {"window": window})
        png = base64.b64decode(r["png"])
        with open(out_path, "wb") as f:
            f.write(png)
        print(f"saved {out_path} ({r.get('width')}x{r.get('height')}, {len(png)} bytes)")


def by_label(nodes, label, role=None):
    for n in nodes:
        if n.get("label") == label and (role is None or n.get("role") == role):
            return n
    return None


def shot(c, win, out_dir, name):
    c.idle(win)
    time.sleep(0.35)
    c.idle(win)
    c.capture(win, os.path.join(out_dir, f"{name}.png"))


def main():
    if len(sys.argv) < 2:
        print(__doc__)
        sys.exit(1)
    sock = sys.argv[1]
    out = sys.argv[2] if len(sys.argv) > 2 else ".mygo"
    prefix = "cur"
    if "--prefix" in sys.argv:
        prefix = sys.argv[sys.argv.index("--prefix") + 1]
    only_main = "--main" in sys.argv
    os.makedirs(out, exist_ok=True)
    c = Client(sock)

    def main_win():
        ws = [w for w in c.windows() if w["visible"] and w["kind"] == "content"]
        return max(ws, key=lambda w: w["bounds"]["width"] * w["bounds"]["height"])["id"]

    win = main_win()

    for i, name in enumerate(["overview", "tasks", "git", "docs", "servers", "accounts"]):
        c.key(win, f"Cmd+{i + 1}")
        shot(c, win, out, f"{prefix}-{name}")

    t = c.tree(win)["nodes"]
    for label, name in [("切换到服务器", "serverlib"), ("切换到账号", "accountlib"), ("使用帮助", "help")]:
        n = by_label(t, label)
        if not n:
            print(f"missing rail button {label}")
            continue
        c.press(win, n["id"])
        shot(c, win, out, f"{prefix}-{name}")
        t = c.tree(win)["nodes"]

    n = by_label(c.tree(win)["nodes"], "切换到项目")
    if n:
        c.press(win, n["id"])
        c.key(win, "Cmd+1")
        shot(c, win, out, f"{prefix}-overview")

    c.key(win, "Cmd+K")
    shot(c, win, out, f"{prefix}-palette")
    c.key(win, "Escape")

    if only_main:
        return

    if os.environ.get("UISHOT_ONBOARD") == "1":
        ow = None
        for _ in range(50):
            ow = next((w for w in c.windows() if w["id"] != win and w["visible"]), None)
            if ow:
                break
            time.sleep(0.2)
        if ow:
            for i, name in enumerate(["welcome", "projects", "servers", "accounts", "finish"]):
                shot(c, ow["id"], out, f"{prefix}-onboard-{name}")
                nodes = c.tree(ow["id"])["nodes"]
                nxt = next((nd for nd in nodes
                            if nd.get("label") in ("下一步", "开始使用") and nd.get("role") == "button"), None)
                if nxt:
                    c.press(ow["id"], nxt["id"])
        return

    # 设置窗口
    c.key(win, "Cmd+,")
    sw = None
    for _ in range(50):
        sw = next((w for w in c.windows() if w["id"] != win and w["visible"]), None)
        if sw:
            break
        time.sleep(0.2)
    if not sw:
        print("settings window not found")
        return
    sid = sw["id"]
    shot(c, sid, out, f"{prefix}-settings-prefs")
    for i, name in enumerate(["appearance", "keys", "owners", "vault", "backup", "about"]):
        t = c.tree(sid)["nodes"]
        # 左侧分类按钮的可访问名即分类标题
        labels = {"appearance": "外观", "keys": "快捷键", "owners": "资产归属",
                  "vault": "密码库", "backup": "备份与导出", "about": "关于 Portal"}
        n = by_label(t, labels[name])
        if not n:
            print(f"missing settings nav {name}")
            continue
        c.press(sid, n["id"])
        shot(c, sid, out, f"{prefix}-settings-{name}")


if __name__ == "__main__":
    main()
