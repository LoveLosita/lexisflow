package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// SearchService 定义搜索业务逻辑接口。
//
// 依赖 repository.PostRepository / repository.TagRepository、Cache、*cacheLoader 三个抽象，
// 具体实现由 fx 装配阶段注入。Search 不走缓存（高频变化、参数组合多），
// PopularTerms 走缓存（单 key，TTL 兜底）。
type SearchService interface {
	// Search 在已发布文章的 title + content_markdown 上做关键字搜索，
	// 返回带高亮（<em> 标签）的分页结果。q 为空时返回 ErrInvalidInput（让 controller 返回 400）。
	Search(ctx context.Context, q string, page, pageSize int) (*PaginatedResponse[SearchResultItem], error)
	// PopularTerms 返回热门搜索词（走缓存）。暂无搜索日志表，用最近文章的标签名近似
	// （取前 8 个标签的 Name，按 tag id 升序）。
	PopularTerms(ctx context.Context) ([]string, error)
}

type searchService struct {
	postRepo repository.PostRepository
	tagRepo  repository.TagRepository
	cache    Cache        // 写时失效（标签变更时 PopularTerms 缓存由 TagService 失效）
	loader   *cacheLoader // 读时 cache-aside + singleflight（仅 PopularTerms 使用）
}

// NewSearchService 构造一个 SearchService 实现。
//
// cache 用于 PopularTerms 的 cache-aside（实际失效由 TagService.invalidateTagCaches
// 触发，因为 PopularTerms 的数据来源是标签列表）。loader 复用 *cacheLoader 单例
// （singleflight 跨 service 合并）。
func NewSearchService(postRepo repository.PostRepository, tagRepo repository.TagRepository, cache Cache, loader *cacheLoader) SearchService {
	return &searchService{postRepo: postRepo, tagRepo: tagRepo, cache: cache, loader: loader}
}

// Search 搜索已发布文章（不走缓存）。
//
// 流程：
//  1. q 为空返回 ErrInvalidInput（controller 映射为 400 + INVALID_REQUEST）
//  2. 规范化 page/pageSize，计算 offset
//  3. postRepo.SearchPublished 取分页结果 + 总数
//  4. 逐篇构造 SearchResultItem：高亮 title + 截取 summary（含高亮）+ 加载 tags（N+1）
//
// 不走缓存：spec 缓存策略章节明确将 GET /api/search 列入"不缓存"清单
// （高频变化、参数组合多、命中率低）。
func (s *searchService) Search(ctx context.Context, q string, page, pageSize int) (*PaginatedResponse[SearchResultItem], error) {
	if q == "" {
		return nil, fmt.Errorf("%w: q is required", ErrInvalidInput)
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	posts, total, err := s.postRepo.SearchPublished(ctx, q, offset, pageSize)
	if err != nil {
		return nil, err
	}

	items := make([]SearchResultItem, len(posts))
	for i := range posts {
		p := posts[i]
		title, summary := buildHighlight(p, q)
		items[i] = SearchResultItem{
			ID:          p.ID,
			Title:       title,
			Slug:        p.Slug,
			Summary:     summary,
			PublishedAt: p.PublishedAt,
			ReadTime:    p.ReadTime,
			Tags:        s.listTagsByPostID(ctx, p.ID),
		}
	}

	return &PaginatedResponse[SearchResultItem]{
		Data:       items,
		Pagination: Pagination{Page: page, PageSize: pageSize, Total: total},
	}, nil
}

// PopularTerms 返回热门搜索词（走缓存）。
//
// 缓存 key 为 searchPopularKey()（单 key）。load 闭包调 tagRepo.ListAll 取所有标签，
// 取前 8 个的 Name（按 tag id 升序，ListAll 已按 id ASC 排序）序列化为 JSON。
//
// 暂无搜索日志表，用标签名近似热门搜索词（spec GET /api/search/popular 说明）。
// 未来加搜索日志后切换 load 闭包实现即可，缓存 key 与失效策略不变。
func (s *searchService) PopularTerms(ctx context.Context) ([]string, error) {
	raw, err := s.loader.GetOrLoad(ctx, searchPopularKey(), 0, func(ctx context.Context) (string, error) {
		tags, err := s.tagRepo.ListAll(ctx)
		if err != nil {
			return "", err
		}
		n := len(tags)
		if n > 8 {
			n = 8
		}
		terms := make([]string, 0, n)
		for i := 0; i < n; i++ {
			terms = append(terms, tags[i].Name)
		}
		data, mErr := json.Marshal(terms)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}
	var result []string
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	return result, nil
}

// =============================================================================
// 辅助：高亮与摘要截取
// =============================================================================

// buildHighlight 构造搜索结果项的高亮 title 与 summary。
//
// title：始终用 highlightAll 高亮（在 title 中找 q 的所有出现，用 <em> 包裹）。
// summary：
//   - 若 content_markdown 匹配 q（大小写不敏感）：从 content_markdown 截取匹配位置
//     前后文约 120 字的片段，片段内所有 q 出现用 <em> 包裹，截断处补 "..."。
//   - 若只有 title 匹配（content_markdown 不匹配）：用 post.Summary，并高亮其中的 q。
//
// content_markdown 与 title 均不匹配的情况理论上不会进入搜索结果（SQL 已过滤），
// 但防御性处理：返回未高亮的 title 与原始 summary。
func buildHighlight(post model.Post, q string) (string, string) {
	title := highlightAll(post.Title, q)

	qLower := strings.ToLower(q)
	if idx := strings.Index(strings.ToLower(post.ContentMarkdown), qLower); idx >= 0 {
		return title, extractSnippet(post.ContentMarkdown, idx, q, 120)
	}
	return title, highlightAll(post.Summary, q)
}

// highlightAll 在 s 中查找 q 的所有出现（大小写不敏感），用 <em> 标签包裹匹配片段
// （保留 s 中的原始大小写）。q 为空或 s 为空时原样返回 s。
//
// 实现说明：strings.ToLower(s) 不会改变 s 的字节长度（仅某些字节的大小写位翻转），
// 故 sLower 中的字节位置可直接映射回 s 的同位置字节切片，切片边界安全。
func highlightAll(s, q string) string {
	if s == "" || q == "" {
		return s
	}
	sLower := strings.ToLower(s)
	qLower := strings.ToLower(q)
	var b strings.Builder
	start := 0
	for {
		idx := strings.Index(sLower[start:], qLower)
		if idx < 0 {
			b.WriteString(s[start:])
			break
		}
		idx += start
		b.WriteString(s[start:idx])
		b.WriteString("<em>")
		b.WriteString(s[idx : idx+len(q)])
		b.WriteString("</em>")
		start = idx + len(q)
	}
	return b.String()
}

// extractSnippet 从 content 中截取匹配位置前后文约 totalChars 字符的片段，
// 片段内所有 q 出现用 <em> 包裹，截断处补 "..."。
//
// matchByteIdx 为 q 在 content 中的字节位置（大小写不敏感匹配得到）。
// totalChars 为片段总长度上限（约值，按 rune 计，实际可能因边界调整略有出入）。
// 中文按 rune 计算避免截断半个字符。
func extractSnippet(content string, matchByteIdx int, q string, totalChars int) string {
	runes := []rune(content)
	matchRuneIdx := utf8.RuneCountInString(content[:matchByteIdx])
	qRunes := []rune(q)

	half := totalChars / 2
	startRune := matchRuneIdx - half
	prefix := ""
	if startRune < 0 {
		startRune = 0
	} else if startRune > 0 {
		prefix = "..."
	}
	endRune := matchRuneIdx + len(qRunes) + half
	suffix := ""
	if endRune > len(runes) {
		endRune = len(runes)
	} else if endRune < len(runes) {
		suffix = "..."
	}

	snippet := prefix + string(runes[startRune:endRune]) + suffix
	return highlightAll(snippet, q)
}

// =============================================================================
// 辅助：tags 装配
// =============================================================================

// listTagsByPostID 取文章的 tags 并转为 []PostTagItem。
// tagRepo 为 nil 时返回空切片（兼容无 tag 依赖的测试场景）。
// 与 postService.listTagsByPostID 行为一致，本服务独立持有 tagRepo 故单独实现。
func (s *searchService) listTagsByPostID(ctx context.Context, postID uint64) []PostTagItem {
	if s.tagRepo == nil {
		return []PostTagItem{}
	}
	tags, err := s.tagRepo.ListByPostID(ctx, postID)
	if err != nil {
		return []PostTagItem{}
	}
	return toPostTagItems(tags)
}
