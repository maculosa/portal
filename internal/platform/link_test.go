// 文件：core/link_test.go
// 功能：SplitLinks 的单元测试：链接识别、末尾标点剥离、多链接切分与原文还原。
// 作者：Banmao Studio
// 日期：2026-11-08

package platform

import (
	"strings"
	"testing"
)

// TestSplitLinks 验证各类日志行的切分结果，并保证拼回去与原文完全一致。
func TestSplitLinks(t *testing.T) {
	cases := []struct {
		name string
		line string
		want []TextSegment
	}{
		{
			name: "没有链接",
			line: "ready in 3.6s",
			want: []TextSegment{{Text: "ready in 3.6s"}},
		},
		{
			name: "行尾链接",
			line: "- Local: http://localhost:3000",
			want: []TextSegment{
				{Text: "- Local: "},
				{Text: "http://localhost:3000", URL: "http://localhost:3000"},
			},
		},
		{
			name: "链接后跟英文句号",
			line: "see https://example.com/a?b=1.",
			want: []TextSegment{
				{Text: "see "},
				{Text: "https://example.com/a?b=1", URL: "https://example.com/a?b=1"},
				{Text: "."},
			},
		},
		{
			name: "括号包裹的链接",
			line: "(http://a.com/x)",
			want: []TextSegment{
				{Text: "("},
				{Text: "http://a.com/x", URL: "http://a.com/x"},
				{Text: ")"},
			},
		},
		{
			name: "一行两个链接",
			line: "http://a.com and https://b.com",
			want: []TextSegment{
				{Text: "http://a.com", URL: "http://a.com"},
				{Text: " and "},
				{Text: "https://b.com", URL: "https://b.com"},
			},
		},
		{
			name: "大写协议保留原文",
			line: "HTTPS://Example.com/Path",
			want: []TextSegment{
				{Text: "HTTPS://Example.com/Path", URL: "HTTPS://Example.com/Path"},
			},
		},
		{
			name: "只有协议不算链接",
			line: "http://",
			want: []TextSegment{{Text: "http://"}},
		},
		{
			name: "中文标点不计入链接",
			line: "访问 http://a.com，谢谢",
			want: []TextSegment{
				{Text: "访问 "},
				{Text: "http://a.com", URL: "http://a.com"},
				{Text: "，谢谢"},
			},
		},
		{
			name: "带端口与路径",
			line: "  - Network: http://127.0.0.1:8080/api/v1",
			want: []TextSegment{
				{Text: "  - Network: "},
				{Text: "http://127.0.0.1:8080/api/v1", URL: "http://127.0.0.1:8080/api/v1"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SplitLinks(tc.line)
			if len(got) != len(tc.want) {
				t.Fatalf("分段数量不符：got %#v / want %#v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("第 %d 段不符：got %#v / want %#v", i, got[i], tc.want[i])
				}
			}
			var joined strings.Builder
			for _, seg := range got {
				joined.WriteString(seg.Text)
			}
			if joined.String() != tc.line {
				t.Errorf("拼回原文不符：got %q / want %q", joined.String(), tc.line)
			}
		})
	}
}
