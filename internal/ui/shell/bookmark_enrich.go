// 文件：internal/ui/shell/bookmark_enrich.go
// 功能：书签新建 / 编辑弹层的网址自动识别：停止输入后防抖触发（也可点「重新识别」手动重试），
//       后台抓取网页标题与摘要并调用大模型生成分类建议，回到主线程后按「只填空字段」回填，
//       同时给出识别结果 / 降级提示。抓取与模型调用都在后台协程，界面只读写快照与序号。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/webmeta"
	"cc.banmao.portal/portal/internal/service/bookmark"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
)

// bookmarkEnrichDebounce 是网址输入停止后自动识别的等待时长：避免每敲一个字就抓一次网页。
const bookmarkEnrichDebounce = 800 * time.Millisecond

// bookmarkEnrichTimeout 是单次网页抓取的超时：识别不让弹层等太久。
const bookmarkEnrichTimeout = 8 * time.Second

// newBookmarkEnricher 按当前依赖构造书签信息识别器：网页抓取使用可注入的 HTTP 客户端
// （测试注入本地服务），大模型客户端与每日推荐共用同一配置门槛（未配置 / 无 Key / 锁库时为 nil，
// 分类自动降级为本地规则）。
func (a *App) newBookmarkEnricher() *bookmark.Enricher {
	fetcher := &webmeta.Fetcher{Client: a.metaHTTP, Timeout: bookmarkEnrichTimeout}
	return bookmark.NewEnricher(fetcher, a.newLLMClient())
}

// trackBookmarkEnrich 在弹层每帧检查网址自动识别是否到点：到点则启动一次识别，
// 未到点则预约到剩余时间后重绘一帧（等待期间继续输入会重置防抖起点）。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) trackBookmarkEnrich(c *ui.Context) {
	ed := &a.bookmarkCtl.Editor
	if !ed.Open || !ed.EnrichAuto {
		return
	}
	now := c.Now()
	if ed.EnrichDue(now, bookmarkEnrichDebounce) {
		a.startBookmarkEnrich(false)
		return
	}
	remaining := bookmarkEnrichDebounce - now.Sub(ed.EnrichEdit)
	if remaining <= 0 {
		remaining = time.Millisecond
	}
	c.After(remaining) // 到点后再要一帧，触发上面的识别
}

// startBookmarkEnrich 在后台启动一次书签信息识别：抓取网页标题 / 摘要并生成分类建议，
// 结果回到主线程后仅当弹层仍打开且序号未过期时按「只填空字段」回填。
//
// 参数：
//   - manual：是否为手动点「重新识别」触发：手动时即使上次识别仍在进行也重新发起
//     （旧请求由序号丢弃），且地址无效时给出原因。
func (a *App) startBookmarkEnrich(manual bool) {
	ed := &a.bookmarkCtl.Editor
	if !ed.Open {
		return
	}
	if ed.Enriching && !manual {
		return
	}
	normURL, err := domain.NormalizeBookmarkURL(ed.URL)
	if err != nil {
		ed.CancelEnrich()
		ed.EnrichNote = ""
		ed.EnrichWarn = false
		if manual {
			ed.EnrichNote = "请先填写合法地址（http 或 https）"
			ed.EnrichWarn = true
		}
		a.invalidate()
		return
	}
	a.enrichSeq++
	seq := a.enrichSeq
	ed.BeginEnrich(seq)
	in := bookmark.EnrichInput{
		URL:        normURL,
		Title:      strings.TrimSpace(ed.Title),
		Summary:    strings.TrimSpace(ed.Summary),
		Categories: append([]string(nil), a.store.BookmarkCategories()...),
	}
	enricher := a.newBookmarkEnricher()
	a.invalidate()
	var result bookmark.EnrichResult
	a.asyncRun(func() error {
		result = enricher.Enrich(context.Background(), in)
		return nil
	}, func(error) {
		after := &a.bookmarkCtl.Editor
		if !after.ActiveEnrich(seq) {
			return // 弹层已关闭、地址已改或已有更新的识别请求
		}
		applyBookmarkEnrich(a.store.BookmarkCategories(), after, result)
		a.invalidate()
	})
}

// applyBookmarkEnrich 把识别结果应用到编辑草稿：标题与摘要仅在为空时填入，
// 分类仅在用户未选现有分类也未填新分类时填入（命中的现有分类写回下拉，否则写进「新分类名」）；
// 同时生成本次识别的状态提示与是否警示的标记。
//
// 参数：
//   - categories：当前存储里的现有分类清单（主线程读取）；
//   - ed：正在编辑的草稿（就地修改）；
//   - res：后台识别结果。
func applyBookmarkEnrich(categories []string, ed *bookmarkstate.EditorState, res bookmark.EnrichResult) {
	ed.Enriching = false
	if res.FetchOK {
		if strings.TrimSpace(ed.Title) == "" && res.Title != "" {
			ed.Title = res.Title
		}
		if strings.TrimSpace(ed.Summary) == "" && res.Summary != "" {
			ed.Summary = res.Summary
		}
	}
	note, warn := bookmarkEnrichNotes(categories, ed, res)
	ed.EnrichNote = note
	ed.EnrichWarn = warn
}

// bookmarkEnrichNotes 生成识别后的提示文案与是否警示：抓取失败与未生成 AI 分类用警示色，
// 其余（已填入 / 保留已填分类）用次要色。必要时就地回填分类草稿。
//
// 参数：
//   - categories：现有分类清单；
//   - ed：编辑草稿（分类需要回填时就地修改）；
//   - res：识别结果。
//
// 返回：提示文案（可能为空）与是否警示。
func bookmarkEnrichNotes(categories []string, ed *bookmarkstate.EditorState, res bookmark.EnrichResult) (string, bool) {
	var parts []string
	warn := false
	if !res.FetchOK && res.FetchNote != "" {
		parts = append(parts, "未能识别网页信息："+res.FetchNote)
		warn = true
	}
	if res.Category == "" {
		if res.LLMNote != "" {
			parts = append(parts, "未生成 AI 分类："+res.LLMNote)
			warn = true
		} else if len(parts) == 0 {
			parts = append(parts, "未生成分类建议")
		}
		return strings.Join(parts, "；"), warn
	}
	source := "AI 分类建议：" + res.Category
	if res.CategorySource == bookmark.CategorySourceRule {
		source = "本地规则建议分类：" + res.Category
		if res.LLMNote != "" {
			parts = append(parts, "未生成 AI 分类："+res.LLMNote)
			warn = true
		}
	}
	if strings.TrimSpace(ed.Category) != "" || strings.TrimSpace(ed.NewCategory) != "" {
		parts = append(parts, source+"（已保留你填写的分类）")
		return strings.Join(parts, "；"), warn
	}
	if existing, ok := matchBookmarkCategory(categories, res.Category); ok {
		ed.Category = existing
	} else {
		ed.NewCategory = res.Category
	}
	parts = append(parts, source)
	return strings.Join(parts, "；"), warn
}

// matchBookmarkCategory 在现有分类清单里查找与建议忽略大小写相同的分类，返回其原始写法。
//
// 参数：
//   - categories：现有分类清单；
//   - name：建议分类名。
//
// 返回：命中的现有分类名与是否命中。
func matchBookmarkCategory(categories []string, name string) (string, bool) {
	want := strings.TrimSpace(name)
	if want == "" {
		return "", false
	}
	for _, c := range categories {
		if strings.EqualFold(strings.TrimSpace(c), want) {
			return c, true
		}
	}
	return "", false
}
