package service

import (
	"github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
)

// MarkdownRenderer 定义 Markdown 转 HTML 的渲染接口。
//
// 抽象为接口便于测试时替换实现，PostService 依赖接口而非具体类型（依赖倒置）。
type MarkdownRenderer interface {
	Render(md string) string
}

type gomarkdownRenderer struct {
	extensions parser.Extensions
	renderer   *html.Renderer
}

// NewMarkdownRenderer 构造一个基于 gomarkdown 的 MarkdownRenderer 实现。
//
// 启用 GFM 常用扩展（parser.CommonExtensions）：Tables、Strikethrough、
// Autolink（裸 URL 自动链接化，对应 Linkify）、FencedCode 等。
//
// 代码块输出为 <pre><code> 包裹，不引入语法高亮库——博客场景下高亮可由
// 前端 CSS 框架处理，服务端预渲染只保证结构正确（KISS）。
//
// 注：gomarkdown 的 Parser 内部带状态、不可重用，每次 Render 都新建 parser；
// renderer 无状态可复用。
// gomarkdown 此版本无 TaskList 扩展常量，task list 语法不特殊处理。
func NewMarkdownRenderer() MarkdownRenderer {
	return &gomarkdownRenderer{
		extensions: parser.CommonExtensions,
		renderer: html.NewRenderer(html.RendererOptions{
			Flags: html.CommonFlags,
		}),
	}
}

func (r *gomarkdownRenderer) Render(md string) string {
	if md == "" {
		return ""
	}
	// Parser 不可重用，每次 Render 都新建
	p := parser.NewWithExtensions(r.extensions)
	return string(markdown.ToHTML([]byte(md), p, r.renderer))
}
