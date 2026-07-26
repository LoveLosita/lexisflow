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
// 额外启用 AutoHeadingIDs：让 gomarkdown 自动给 <h1>-<h6> 生成 id 属性，
// id 算法与 generateToc 用的 tocID 完全一致（tocID 复制了 gomarkdown 内部
// 的 sanitizeHeadingID 算法），确保前端 TOC 锚点 #id 能命中正文标题。
//
// 代码块输出为 <pre><code> 包裹，不引入语法高亮库——博客场景下高亮可由
// 前端 CSS 框架处理，服务端预渲染只保证结构正确（KISS）。
//
// 注：gomarkdown 的 Parser 内部带状态、不可重用，每次 Render 都新建 parser；
// renderer 无状态可复用。
// gomarkdown 此版本无 TaskList 扩展常量，task list 语法不特殊处理。
func NewMarkdownRenderer() MarkdownRenderer {
	return &gomarkdownRenderer{
		extensions: parser.CommonExtensions | parser.AutoHeadingIDs,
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
