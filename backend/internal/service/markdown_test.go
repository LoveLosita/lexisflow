package service

import (
	"strings"
	"testing"
)

func TestMarkdownRenderer_Heading(t *testing.T) {
	r := NewMarkdownRenderer()
	got := r.Render("## Title")
	// 启用 AutoHeadingIDs 后，heading 会带 id 属性（id 由文本 slugify 而来）
	if !strings.Contains(got, `<h2 id="title">`) || !strings.Contains(got, "Title</h2>") {
		t.Errorf("heading not rendered correctly: %s", got)
	}
}

func TestMarkdownRenderer_CodeBlock(t *testing.T) {
	r := NewMarkdownRenderer()
	got := r.Render("```go\nfmt.Println(\"hi\")\n```")
	// gomarkdown 会输出 <code class="language-go">，故只匹配 <code 前缀
	if !strings.Contains(got, "<pre>") || !strings.Contains(got, "<code") {
		t.Errorf("code block not rendered correctly: %s", got)
	}
	if !strings.Contains(got, "fmt.Println") {
		t.Errorf("code content lost: %s", got)
	}
}

func TestMarkdownRenderer_Link(t *testing.T) {
	r := NewMarkdownRenderer()
	got := r.Render("[example](https://example.com)")
	if !strings.Contains(got, `<a href="https://example.com"`) || !strings.Contains(got, "example</a>") {
		t.Errorf("link not rendered correctly: %s", got)
	}
}

func TestMarkdownRenderer_Image(t *testing.T) {
	r := NewMarkdownRenderer()
	got := r.Render("![alt](https://example.com/img.png)")
	if !strings.Contains(got, "<img") || !strings.Contains(got, `src="https://example.com/img.png"`) || !strings.Contains(got, `alt="alt"`) {
		t.Errorf("image not rendered correctly: %s", got)
	}
}

func TestMarkdownRenderer_List(t *testing.T) {
	r := NewMarkdownRenderer()
	got := r.Render("- item1\n- item2")
	if !strings.Contains(got, "<ul>") || !strings.Contains(got, "<li>item1</li>") || !strings.Contains(got, "<li>item2</li>") {
		t.Errorf("list not rendered correctly: %s", got)
	}
}

func TestMarkdownRenderer_Empty(t *testing.T) {
	r := NewMarkdownRenderer()
	if got := r.Render(""); got != "" {
		t.Errorf("empty input should return empty string, got: %s", got)
	}
}
