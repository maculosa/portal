---
name: portal-prototypes
description: Create and update Portal single-file HTML prototypes and render 2x screenshots. Use when adding or changing docs/prototypes screens, hash routes, or PNG renders, including 原型图 requests. Do not use for production Go UI code.
---

# Portal Prototypes

Portal 的界面原型是**单文件 HTML**：内联 CSS 变量、内联 SVG symbol、原生 JS 切屏，
不依赖任何外部资源。截图用 Chrome headless 渲染为 2x PNG，供设计规范引用。

## 文件与屏幕

| 文件 | 窗口 | 屏幕（hash） |
| --- | --- | --- |
| `docs/prototypes/portal-main-graphite.html` | 1440×900 | `overview` `tasks` `git` `docs` `servers` `accounts` `serverlib` `accountlib` `help` `palette` |
| `docs/prototypes/portal-settings-graphite.html` | 920×780（实际 780×600 起） | `prefs` `appearance` `keys` `owners` `vault` `backup` `about` `unlock` |
| `docs/prototypes/portal-onboard-graphite.html` | 860×600 | `welcome` `projects` `servers` `accounts` `finish` |

新增屏幕时，先确认它属于哪个窗口，再决定用「项目页」「全局模块」「设置分类」还是「引导步骤」。

## 主窗口切屏机制

- 屏幕：`section.screen[data-screen]`，激活加 `.active`
- 页头：`.page-head.head-view[data-head]`，项目页统一用 `project`
- 侧栏：`.sidebar.module-sidebar[data-sidebar]`，项目页用 `project`
- 页头动作：`.actions.screen-actions[data-actions]`，与屏幕名一致
- 图标栏：`.rail-btn[data-screen]`；命令面板按钮用 `data-palette`
- 页签：项目页显示，全局模块隐藏（`tabsBar.classList.toggle('is-hidden', !isProject)`）

`setScreen(name)` 同时切换以上元素。新增屏幕必须同时更新：

1. `projectScreens` 或 `globalScreens` 数组
2. 对应 `section.screen`、页头、动作区
3. 图标栏或页签入口
4. 初始 hash 校验（数组已包含即生效）

设置窗口用 `setSection(name)` 切 `.sec[data-sec]`；引导窗口用步骤数组切 `.step-c` 与插图。

## 交互约定

- 不执行真实操作：按钮用 `data-toast="文案"` 给出反馈
- 跨原型跳转：`data-href="portal-settings-graphite.html"`，由统一监听器处理
- 列表选中：点击行切换兄弟节点的 `.active`，仅做视觉状态
- 键盘：`⌘K` 命令面板、`⌘1`–`⌘6` 项目页签、`Esc` 关闭浮层；引导用 ← / →
- 状态栏与 Toast 不得遮挡页头、页签和主按钮

## 渲染截图

使用脚本，不要手写 Chrome 参数：

```bash
.trae/skills/portal-prototypes/scripts/render-prototype.sh \
  docs/prototypes/portal-main-graphite.html overview 1500 1060 \
  docs/prototypes/portal-main-graphite.png
```

视口尺寸按窗口外框留白选取：主窗口 `1500×1060`、设置窗口 `1000×980`、引导窗口 `980×780`。
脚本固定 `--force-device-scale-factor=2` 与 `--virtual-time-budget=6000`。

**必须用 6000ms**：入场与柱状动画未完成时会截到空白或半透明画面；
2600ms 曾导致整页空白。

## 新增或修改屏幕的清单

1. 复用现有设计令牌与组件，不引入新的颜色或字号
2. 屏幕内容控制在窗口高度内，超出用 `.scroll` 滚动，不裁切行文字
3. 页头动作按页面配置（每页最多 1 主 + 2 次 + 1 溢出）
4. 更新初始 hash 与键盘映射
5. 渲染该屏幕截图，检查无溢出、无重叠、无半截文字
6. 同步 `docs/ui-design-system.md` 第 10 节的页面清单、动作区、截图链接
7. 改了共享 CSS 时，重新渲染受影响的全部截图

## 常见问题

- 截图空白或半透明：动画未结束，确认 6000ms 预算并重新渲染
- 页头或侧栏不显示：检查 `head-view` / `module-sidebar` 是否被 `display:none` 覆盖
- 页签在全局页仍显示：`tabsBar` 的 `is-hidden` 未切换
- 新增 hash 无效：名称未加入 `projectScreens` / `globalScreens`
- 文字被裁切：卡片高度不足，减少行数或改为滚动区
- 截图与文档不一致：共享样式改动后没有重跑全部相关截图

## 禁止

- 引用外部图片、字体、CDN 或网络请求
- 用真实截图代替矢量插图作演示图
- 在原型里硬编码另一套颜色变量
- 只改 HTML 不更新文档清单与截图
