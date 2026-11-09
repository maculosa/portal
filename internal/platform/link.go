// 文件：core/link.go
// 功能：从命令行输出的一行文本里识别 http/https 链接，供界面把链接单独渲染成
//       可双击打开的片段。识别只做展示用途，不做网络请求。
// 作者：Banmao Studio
// 日期：2026-11-08

package platform

import (
	"net/url"
	"strings"
)

const (
	// linkSchemeHTTP 与 linkSchemeHTTPS 是识别链接时使用的小写协议前缀。
	linkSchemeHTTP  = "http://"
	linkSchemeHTTPS = "https://"

	// linkStops 是链接的终止字符：ASCII 空白、引号、尖括号，以及中文标点。
	// 中文标点不会出现在正常 URL 里，作为终止符可以避免把「链接，正文」黏成一段。
	linkStops = " \t\r\n\"'<>，。；：！？、）】》」”’"

	// linkTrimTail 是链接末尾需要剥离的 ASCII 标点：日志常把链接写在句子里，
	// 如「access http://a.com/x.」或「(http://a.com)」。
	linkTrimTail = ".,;:!?)]}'"
)

// TextSegment 是日志行里的一段文本：普通文本或可在浏览器打开的链接。
type TextSegment struct {
	Text string // 原样展示的文本
	URL  string // 非空表示这段是 http/https 链接，可直接交给系统浏览器
}

// SplitLinks 把一行日志按 http/https 链接切成若干段，顺序与原行一致；
// 链接末尾紧跟的标点不计入链接，仍作为普通文本返回。
//
// 参数：
//   - line：一行日志文本，可以包含任意非链接内容。
//
// 返回：
//   - 按出现顺序排列的文本段；没有链接时返回一段普通文本。
func SplitLinks(line string) []TextSegment {
	var segs []TextSegment
	rest := line
	for len(rest) > 0 {
		start, scheme := findLinkStart(rest)
		if start < 0 {
			segs = appendPlain(segs, rest)
			break
		}
		if start > 0 {
			segs = appendPlain(segs, rest[:start])
		}

		end := linkEnd(rest[start:])
		raw := rest[start : start+end]
		link := strings.TrimRight(raw, linkTrimTail)
		if validLink(link) {
			segs = append(segs, TextSegment{Text: link, URL: link})
			if tail := raw[len(link):]; tail != "" {
				segs = appendPlain(segs, tail)
			}
			rest = rest[start+end:]
			continue
		}

		// 形如只有「http://」的片段不是可用链接：按普通文本处理，继续往后找。
		segs = appendPlain(segs, rest[:start+len(scheme)])
		rest = rest[start+len(scheme):]
	}
	return segs
}

// appendPlain 追加一段普通文本；与上一段同为普通文本时合并，减少无意义的碎片。
func appendPlain(segs []TextSegment, text string) []TextSegment {
	if text == "" {
		return segs
	}
	if n := len(segs); n > 0 && segs[n-1].URL == "" {
		segs[n-1].Text += text
		return segs
	}
	return append(segs, TextSegment{Text: text})
}

// findLinkStart 返回 s 中最早的 http:// 或 https:// 的字节下标与协议原文；
// 没有时返回 -1 与空串。比较不区分大小写，但返回的协议保持原文大小写。
func findLinkStart(s string) (int, string) {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != 'h' && c != 'H' {
			continue
		}
		if hasPrefixFold(s[i:], linkSchemeHTTPS) {
			return i, s[i : i+len(linkSchemeHTTPS)]
		}
		if hasPrefixFold(s[i:], linkSchemeHTTP) {
			return i, s[i : i+len(linkSchemeHTTP)]
		}
	}
	return -1, ""
}

// hasPrefixFold 报告 s 是否以 ASCII 小写前缀 prefix 开头（忽略大小写）。
func hasPrefixFold(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != prefix[i] {
			return false
		}
	}
	return true
}

// linkEnd 返回从协议开始到第一个终止字符之前的字节长度，至少包含协议本身。
func linkEnd(s string) int {
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(linkStops, s[i]) >= 0 {
			return i
		}
	}
	return len(s)
}

// validLink 报告候选文本是否是可交给浏览器的 http/https 链接。
// 只有协议没有主机（如「http://」）视为无效。
func validLink(candidate string) bool {
	u, err := url.Parse(candidate)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
}
