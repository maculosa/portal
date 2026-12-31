// 文件：internal/ui/shell/workbench_notes_md_test.go
// 功能：笔记预览与概览备注预览的回归测试：data: 内嵌图片解码、HTML 块安全渲染、
//       mailto: 链接打开与失败提示、页内 #标题 锚点滚动、按正文光标所在块定位、
//       切换按钮图标随态，以及概览备注卡片的「预览备注 / 编辑备注」与 ⌘E 分派。
// 作者：Portal
// 日期：2026-12-30

package shell

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// solidPNG 生成 w×h 的纯色 RGBA PNG 字节（每像素四字节），用于 data: 图片测试。
//
// 参数：
//   - w、h：图片宽高（像素）；
//   - rgba：每像素的四个通道值。
//
// 返回：完整 PNG 文件字节。
func solidPNG(w, h int, rgba [4]byte) []byte {
	raw := make([]byte, 0, w*h*4)
	for i := 0; i < w*h; i++ {
		raw = append(raw, rgba[:]...)
	}
	var buf bytes.Buffer
	// PNG 签名与 IHDR。
	buf.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	ihdr := make([]byte, 0, 13)
	ihdr = append(ihdr, byte(w>>24), byte(w>>16), byte(w>>8), byte(w))
	ihdr = append(ihdr, byte(h>>24), byte(h>>16), byte(h>>8), byte(h))
	ihdr = append(ihdr, 8, 6, 0, 0, 0) // 8 位 RGBA，非隔行
	pngChunk(&buf, "IHDR", ihdr)
	// 每行前面加过滤字节 0。
	scan := make([]byte, 0, h*(1+w*4))
	for y := 0; y < h; y++ {
		scan = append(scan, 0)
		scan = append(scan, raw[y*w*4:(y+1)*w*4]...)
	}
	pngChunk(&buf, "IDAT", zlibStore(scan))
	pngChunk(&buf, "IEND", nil)
	return buf.Bytes()
}

// zlibStore 把数据包成无压缩的 zlib 流（stored 块），避免依赖 compress/zlib 的压缩行为。
//
// 参数：
//   - data：待封装数据。
//
// 返回：zlib 流字节。
func zlibStore(data []byte) []byte {
	var out bytes.Buffer
	out.Write([]byte{0x78, 0x01}) // CMF/FLG（无压缩）
	n := len(data)
	out.WriteByte(1) // BFINAL=1，BTYPE=00
	out.WriteByte(byte(n & 0xff))
	out.WriteByte(byte(n >> 8))
	out.WriteByte(byte(^uint16(n) & 0xff))
	out.WriteByte(byte((^uint16(n) >> 8) & 0xff))
	out.Write(data)
	var a, b uint32 = 1, 0
	for _, c := range data {
		a = (a + uint32(c)) % 65521
		b = (b + a) % 65521
	}
	out.WriteByte(byte(b >> 8))
	out.WriteByte(byte(b & 0xff))
	out.WriteByte(byte(a >> 8))
	out.WriteByte(byte(a & 0xff))
	return out.Bytes()
}

// pngChunk 向 buf 追加一个 PNG 块（长度 + 类型 + 数据 + CRC32）。
//
// 参数：
//   - buf：输出缓冲区；
//   - kind：块类型（4 字节 ASCII）；
//   - data：块数据。
func pngChunk(buf *bytes.Buffer, kind string, data []byte) {
	buf.Write([]byte{byte(len(data) >> 24), byte(len(data) >> 16), byte(len(data) >> 8), byte(len(data))})
	buf.WriteString(kind)
	buf.Write(data)
	crc := pngCRC32(append([]byte(kind), data...))
	buf.Write([]byte{byte(crc >> 24), byte(crc >> 16), byte(crc >> 8), byte(crc)})
}

// pngCRC32 计算 PNG 块 CRC32（IEEE 多项式 0xEDB88320）。
//
// 参数：
//   - data：块类型与数据拼接后的字节。
//
// 返回：CRC32 值。
func pngCRC32(data []byte) uint32 {
	var c uint32 = 0xffffffff
	for _, b := range data {
		c ^= uint32(b)
		for i := 0; i < 8; i++ {
			if c&1 != 0 {
				c = (c >> 1) ^ 0xedb88320
			} else {
				c >>= 1
			}
		}
	}
	return ^c
}

// pngDataURI 生成 w×h 纯色 PNG 的 data: URI。
//
// 参数：
//   - w、h：宽高（像素）；
//   - rgba：每像素通道值。
//
// 返回：data:image/png;base64,... 地址。
func pngDataURI(w, h int, rgba [4]byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(solidPNG(w, h, rgba))
}

// notesMDAppWithBody 构造已完成引导的应用，预置一条给定正文的笔记并打开笔记页。
//
// 参数：
//   - t：测试上下文；
//   - body：笔记正文（Markdown 原文）。
//
// 返回应用、存储与测试器。
func notesMDAppWithBody(t *testing.T, body string) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	return notesMDAppWithBodyCfg(t, body, config{})
}

// notesMDAppWithBodyCfg 与 notesMDAppWithBody 相同，但允许传入应用配置（如假打开器）。
//
// 参数：
//   - t：测试上下文；
//   - body：笔记正文（Markdown 原文）；
//   - cfg：应用配置（缺省依赖会被 testAppDir 补齐）。
//
// 返回应用、存储与测试器。
func notesMDAppWithBodyCfg(t *testing.T, body string, cfg config) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, cfg)
	s.SetOnboarded()
	app.router.Replace(startPath(s))
	app.store.AddNote(domain.Note{
		ID:        "n-case",
		Title:     "用例笔记",
		Body:      body,
		UpdatedAt: time.Now(),
	})
	app.openWorkbench(pathNotes)
	tt := ui.NewTester(app.View, 1100, 720)
	return app, s, tt
}

// waitForFind 反复渲染帧并等待带文本 s 的元素出现可见尺寸，超时则失败。
//
// 参数：
//   - t：测试上下文；
//   - tt：测试器；
//   - s：等待的文本；
//   - ok：可选判定（对 Find 到的矩形返回是否满足）。
//
// 返回找到的矩形。
func waitForFind(t *testing.T, tt *ui.Tester, s string, ok func(r ui.Rect) bool) ui.Rect {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var last ui.Rect
	for {
		tt.Frame()
		r, found := tt.Find(s)
		last = r
		if found && r.W > 0 && r.H > 0 && (ok == nil || ok(r)) {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待元素 %q 可见超时，最后的矩形为 %+v（found=%v）", s, last, found)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// noteButtonAccess 在无障碍树里查找名为 name 的按钮。
//
// 参数：
//   - tt：测试器；
//   - name：按钮的无障碍名。
//
// 返回按钮的无障碍信息与是否存在。
func noteButtonAccess(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == name {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// TestWorkbenchNotePreviewDataImage 验证预览能解码 data: 内嵌 PNG 图片并按其真实尺寸
// 渲染（不是 alt 文本占位），损坏的 data URI 不崩溃且保留 alt 占位文本。
func TestWorkbenchNotePreviewDataImage(t *testing.T) {
	body := "前文段落\n\n![示意图](" + pngDataURI(6, 4, [4]byte{255, 0, 0, 255}) + ")\n\n后文段落"
	app, _, tt := notesMDAppWithBody(t, body)
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if app.workCtl.Notes.Mode != workstate.NoteModePreview {
		t.Fatalf("⌘E 应进入预览态：%d", app.workCtl.Notes.Mode)
	}
	if !tt.HasText("前文段落") || !tt.HasText("后文段落") {
		t.Fatalf("预览应渲染图片前后的段落：%q", tt.Texts())
	}
	// 图片异步解码，加载完成后占位换成真实位图，尺寸为 6×4。
	r := waitForFind(t, tt, "示意图", func(r ui.Rect) bool {
		return r.W > 0 && r.W <= 8 && r.H > 0 && r.H <= 6
	})
	if r.W < 5 || r.H < 3 {
		t.Errorf("data 图片应按真实尺寸 6×4 渲染，得到 %+v", r)
	}

	// 损坏的 data URI：不崩溃，保留 alt 占位文本，段落仍渲染。
	_, _, tt2 := notesMDAppWithBody(t, "坏图\n\n![坏图](data:image/png;base64,AAAA)\n\n尾段")
	tt2.Key(ui.Cmd, ui.KeyE)
	tt2.Frame()
	if !tt2.HasText("坏图") || !tt2.HasText("尾段") {
		t.Errorf("损坏的 data 图片应保留 alt 占位并渲染其余内容：%q", tt2.Texts())
	}
	if r, found := tt2.Find("坏图"); !found || r.W <= 0 || r.H <= 0 {
		t.Errorf("损坏的 data 图片应保留 alt 文本占位：found=%v rect=%+v", found, r)
	}
}

// TestWorkbenchNotePreviewHTMLBlocks 验证原始 HTML 块按安全子集渲染：标签不按原文出现、
// 样式属性被丢弃、危险链接不可点；只含脚本的块回退为等宽原文且不执行；水平线渲染为分隔线。
func TestWorkbenchNotePreviewHTMLBlocks(t *testing.T) {
	opener := &fakeOpener{}
	body := strings.Join([]string{
		"<p>你好 <b>世界</b></p>",
		"<div style=\"color:red\">样式文本</div>",
		"<p><a href=\"https://go.dev\">好链接</a> <a href=\"javascript:alert(1)\">坏链接</a></p>",
		"<script>alert(1)</script>",
		"<hr>",
		"尾段",
	}, "\n\n")
	_, _, tt := notesMDAppWithBodyCfg(t, body, config{opener: opener})
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	for _, want := range []string{"你好", "世界", "样式文本", "好链接", "坏链接", "尾段"} {
		if !tt.HasText(want) {
			t.Errorf("HTML 块应渲染出文本 %q：%q", want, tt.Texts())
		}
	}
	for _, raw := range []string{"<b>", "<div", "style=", "<a href", "<hr"} {
		if tt.HasText(raw) {
			t.Errorf("HTML 块不应按原文出现 %q：%q", raw, tt.Texts())
		}
	}
	// 纯脚本块解析不出内容时回退为原文（等宽灰字），不执行、不导致崩溃。
	if !tt.HasText("<script>alert(1)</script>") {
		t.Errorf("只含脚本的 HTML 块应回退显示原文：%q", tt.Texts())
	}
	// 好链接走系统浏览器，坏链接不打开任何东西。
	if err := tt.Click("好链接"); err != nil {
		t.Fatalf("点 HTML 里的好链接：%v", err)
	}
	if len(opener.calls) != 1 || opener.calls[0] != "url:https://go.dev" {
		t.Fatalf("HTML 里的 https 链接应交给系统打开：%v", opener.calls)
	}
	// 危险链接被清洗成纯文字（不产生链接角色），不打开任何东西。
	if !tt.HasText("坏链接") {
		t.Errorf("危险链接应保留文字：%q", tt.Texts())
	}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleLink && a.Name == "坏链接" {
			t.Error("javascript: 链接不应保留链接角色")
		}
	}
	if _, found := tt.AccessByRole(ui.RoleLink, "好链接"); !found {
		t.Error("https 链接应保留链接角色")
	}
	if len(opener.calls) != 1 {
		t.Errorf("javascript: 链接不应被打开：%v", opener.calls)
	}
}

// TestWorkbenchNotePreviewMailto 验证 mailto: 链接交给系统邮件客户端（含大小写形式），
// 失败时给出 toast 错误文案；其它协议仍被忽略。
func TestWorkbenchNotePreviewMailto(t *testing.T) {
	opener := &fakeOpener{}
	body := "写信给 [开发](mailto:dev@example.com) 或 [大写](MAILTO:ops@example.com)\n\n" +
		"[本地](file:///tmp/x) 和 [坏](javascript:alert(1))"
	_, _, tt := notesMDAppWithBodyCfg(t, body, config{opener: opener})
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if err := tt.Click("开发"); err != nil {
		t.Fatalf("点 mailto 链接：%v", err)
	}
	if len(opener.calls) != 1 || opener.calls[0] != "url:mailto:dev@example.com" {
		t.Fatalf("mailto 应经系统打开器：%v", opener.calls)
	}
	if err := tt.Click("大写"); err != nil {
		t.Fatalf("点大写 mailto 链接：%v", err)
	}
	if len(opener.calls) != 2 || opener.calls[1] != "url:MAILTO:ops@example.com" {
		t.Fatalf("大写 MAILTO 也应被打开：%v", opener.calls)
	}
	for _, name := range []string{"本地", "坏"} {
		if err := tt.Click(name); err != nil {
			t.Fatalf("点链接 %q：%v", name, err)
		}
	}
	if len(opener.calls) != 2 {
		t.Errorf("非安全协议不应被打开：%v", opener.calls)
	}

	// 打开失败：toast 错误文案（链接旁带上下文文字，避免纯链接段落点中段落文本）。
	failing := &fakeOpener{err: errors.New("boom")}
	app2, _, tt2 := notesMDAppWithBodyCfg(t, "写信给 [写信](mailto:dev@example.com) 吧", config{opener: failing})
	tt2.Key(ui.Cmd, ui.KeyE)
	tt2.Frame()
	if err := tt2.Click("写信"); err != nil {
		t.Fatalf("点 mailto 链接（失败场景）：%v", err)
	}
	if app2.pending != "" || !tt2.HasText("打开失败：boom") {
		t.Errorf("mailto 打开失败应显示错误提示：pending=%q texts=%q", app2.pending, tt2.Texts())
	}
	if len(failing.calls) != 1 {
		t.Errorf("失败场景也应尝试调用打开器：%v", failing.calls)
	}
}

// TestWorkbenchNotePreviewAnchorScroll 验证预览里点击 #标题 锚点链接会滚动到对应标题。
func TestWorkbenchNotePreviewAnchorScroll(t *testing.T) {
	var b strings.Builder
	b.WriteString("看 [跳到目标](#后文目标) 这里\n\n")
	for i := 0; i < 80; i++ {
		b.WriteString("填充段落。\n\n")
	}
	b.WriteString("# 后文目标\n\n结尾。")
	_, _, tt := notesMDAppWithBody(t, b.String())
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	// 目标标题在长文档底部，初始不可见。
	if r, found := tt.Find("后文目标"); found && r.W > 0 && r.Y < 720 {
		t.Fatalf("初始帧目标标题不应已在视口内：%+v", r)
	}
	if err := tt.Click("跳到目标"); err != nil {
		t.Fatalf("点页内锚点链接：%v", err)
	}
	tt.Frame()
	r := waitForFind(t, tt, "后文目标", func(r ui.Rect) bool { return r.Y > 0 && r.Y < 720 })
	if r.Y <= 0 || r.Y >= 720 {
		t.Errorf("点锚点后目标标题应滚入视口：%+v", r)
	}
}

// TestWorkbenchNotePreviewCaretScroll 验证从编辑态切到预览时按正文光标所在块定位，
// 且没聚焦过正文时从顶部看起。
func TestWorkbenchNotePreviewCaretScroll(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 80; i++ {
		b.WriteString("填充段落。\n\n")
	}
	b.WriteString("# 后文目标\n\n结尾。")
	app, _, tt := notesMDAppWithBody(t, b.String())
	st := &app.workCtl.Notes

	// 没聚焦正文直接 ⌘E：不按末尾光标定位，从顶部显示。
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if st.Mode != workstate.NoteModePreview {
		t.Fatalf("⌘E 应进入预览态：%d", st.Mode)
	}
	if st.PreviewAnchor != 0 {
		t.Errorf("没聚焦正文时不应有预览定位：%d", st.PreviewAnchor)
	}
	if r, found := tt.Find("后文目标"); found && r.W > 0 && r.Y < 720 {
		t.Errorf("从顶部预览时末尾标题不应在视口内：%+v", r)
	}
	// 切回编辑，聚焦正文后把光标移到末尾，再 ⌘E：预览滚到末尾标题。
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if err := tt.Click("笔记正文"); err != nil {
		t.Fatalf("聚焦正文：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyDown)
	tt.Frame()
	if st.Caret <= 0 {
		t.Fatalf("聚焦正文后应记下光标位置：%d", st.Caret)
	}
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	r := waitForFind(t, tt, "后文目标", func(r ui.Rect) bool { return r.Y > 0 && r.Y < 720 })
	if r.Y <= 0 || r.Y >= 720 {
		t.Errorf("按光标位置预览时末尾标题应滚入视口：%+v", r)
	}
	if st.PreviewAnchor != 0 {
		t.Errorf("滚动目标只应消费一次：%d", st.PreviewAnchor)
	}
}

// TestWorkbenchNoteModeIconsAndLabels 验证 ⌘E 动作在图标注/图标表里是 eye，切换按钮的
// 无障碍名与气泡文案随编辑 / 预览态切换。
func TestWorkbenchNoteModeIconsAndLabels(t *testing.T) {
	if actionIcons[actWbNoteToggle] != eyeIcon {
		t.Error("⌘E 动作的图标应为 eye（空闲态是编辑态，动作是去看预览）")
	}
	_, _, tt := notesMDApp(t)
	if got, ok := noteButtonAccess(tt, "预览"); !ok {
		t.Fatalf("编辑态应有「预览」按钮：%v", tt.AccessAll())
	} else if !strings.Contains(got.Description, "预览 Markdown") || !strings.Contains(got.Description, "⌘E") {
		t.Errorf("「预览」按钮气泡应含含义与 ⌘E：%q", got.Description)
	}
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if got, ok := noteButtonAccess(tt, "编辑"); !ok {
		t.Fatalf("预览态应有「编辑」按钮：%v", tt.AccessAll())
	} else if !strings.Contains(got.Description, "返回编辑") || !strings.Contains(got.Description, "⌘E") {
		t.Errorf("「编辑」按钮气泡应含含义与 ⌘E：%q", got.Description)
	}
}

// overviewNotesApp 构造打开概览页的项目应用（900×640，对应现有备注测试的窗口尺寸）。
//
// 参数：
//   - t：测试上下文；
//   - name：项目目录名。
//
// 返回应用、存储、项目与测试器。
func overviewNotesApp(t *testing.T, name string) (*App, *storage.Store, *domain.Project, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, name))
	p, _ := s.ByID(s.Projects()[0].ID)
	tt := ui.NewTester(app.View, 900, 640)
	return app, s, p, tt
}

// TestOverviewNotesPreviewToggle 验证概览备注卡片可在编辑 / 预览间切换：按钮无障碍名
// 「预览备注」「编辑备注」、⌘E 分派同一动作、切进预览前先落盘、预览渲染 Markdown、
// 编辑区在预览态消失。
func TestOverviewNotesPreviewToggle(t *testing.T) {
	app, s, _, tt := overviewNotesApp(t, "notes-preview")
	if _, ok := noteButtonAccess(tt, "预览备注"); !ok {
		t.Fatalf("编辑态应有「预览备注」按钮：%v", tt.AccessAll())
	}
	if _, ok := noteButtonAccess(tt, "编辑备注"); ok {
		t.Fatal("编辑态不应出现「编辑备注」按钮")
	}
	if err := tt.Click("备注编辑区"); err != nil {
		t.Fatalf("聚焦备注区：%v", err)
	}
	tt.Type("# 标题\n\n- 列表项")
	tt.Frame()

	// ⌘E 切进预览：先落盘，再渲染。
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if !app.notesCtl.Preview() {
		t.Fatal("⌘E 应进入备注预览态")
	}
	if got := s.Projects()[0].Notes; got != "# 标题\n\n- 列表项" {
		t.Errorf("进入备注预览前应落盘草稿：%q", got)
	}
	if !tt.HasText("标题") || !tt.HasText("列表项") {
		t.Errorf("备注预览应渲染 Markdown：%q", tt.Texts())
	}
	if tt.HasText("# 标题") || tt.HasText("- 列表项") {
		t.Errorf("备注预览不应出现 Markdown 原文记号：%q", tt.Texts())
	}
	if _, ok := tt.Find("备注预览"); !ok {
		t.Error("预览态应有「备注预览」滚动区")
	}
	if _, ok := noteButtonAccess(tt, "编辑备注"); !ok {
		t.Error("预览态应有「编辑备注」按钮")
	}
	if err := tt.Click("备注编辑区"); err == nil {
		t.Error("预览态不应有「备注编辑区」输入框")
	}

	// 再按 ⌘E 回到编辑：不重新落盘。
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if app.notesCtl.Preview() {
		t.Error("再次 ⌘E 应回到编辑态")
	}
	if _, ok := tt.Find("备注编辑区"); !ok {
		t.Error("编辑态应恢复「备注编辑区」")
	}
}

// TestOverviewNotesPreviewEmpty 验证空备注预览显示概览专用占位，且不产生脏数据；
// 切页签或切项目后回到编辑态。
func TestOverviewNotesPreviewEmpty(t *testing.T) {
	app, s, p, tt := overviewNotesApp(t, "notes-empty")
	// 点按钮进入预览。
	if err := tt.Click("预览备注"); err != nil {
		t.Fatalf("点预览备注：%v", err)
	}
	tt.Frame()
	if !app.notesCtl.Preview() {
		t.Fatal("点「预览备注」应进入预览态")
	}
	if !tt.HasText("还没有备注，切回编辑写点什么") {
		t.Errorf("空备注预览应显示占位：%q", tt.Texts())
	}
	if s.Projects()[0].Notes != "" {
		t.Errorf("空备注预览不应写数据：%q", s.Projects()[0].Notes)
	}
	// 切到任务页签：备注区隐藏，回到编辑态。
	if err := tt.Click("任务"); err != nil {
		t.Fatalf("切到任务页签：%v", err)
	}
	if app.notesCtl.Preview() {
		t.Error("离开概览页签后备注应回到编辑态")
	}
	// 回到概览再进预览后切项目：回到编辑态。
	app.openProject(p.ID)
	tt.Frame()
	if err := tt.Click("预览备注"); err != nil {
		t.Fatalf("再次点预览备注：%v", err)
	}
	tt.Frame()
	if !app.notesCtl.Preview() {
		t.Fatal("应再次进入预览态")
	}
	app.AddProject(mkProject(t, "other-project"))
	tt.Frame()
	if app.notesCtl.Preview() {
		t.Error("切换项目后备注应回到编辑态")
	}
}

// TestOverviewNotesPreviewFromButton 验证点「编辑备注」回到编辑态，且信息卡的「编辑」
// 按钮与备注切换按钮互不干扰。
func TestOverviewNotesPreviewFromButton(t *testing.T) {
	app, _, _, tt := overviewNotesApp(t, "notes-editbtn")
	if err := tt.Click("预览备注"); err != nil {
		t.Fatalf("点预览备注：%v", err)
	}
	tt.Frame()
	if err := tt.Click("编辑备注"); err != nil {
		t.Fatalf("点编辑备注：%v", err)
	}
	tt.Frame()
	if app.notesCtl.Preview() {
		t.Error("点「编辑备注」应回到编辑态")
	}
	if _, ok := tt.Find("备注编辑区"); !ok {
		t.Error("回到编辑态后应恢复「备注编辑区」")
	}
	// 点「编辑备注」只切备注卡片，不应把项目信息卡带进编辑态（编辑态才有「完成」按钮）。
	if _, ok := noteButtonAccess(tt, "完成"); ok {
		t.Error("点「编辑备注」不应进入项目信息编辑态")
	}
}
