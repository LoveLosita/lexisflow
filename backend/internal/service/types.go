package service

import "time"

// PostTagItem 是文章列表中每篇文章所附标签的精简 DTO。
//
// 对应 spec 中 Tag = {name: string, slug: string}，用于文章列表项的 tags 字段。
// 与 TagCloudItem / TagDetail 不同：不含 count / size / description。
type PostTagItem struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// PostListItem 是公开文章列表的轻量 DTO。
//
// 对应 spec GET /api/posts 与 GET /api/tags/:slug/posts 的响应项：
// 不含 content_markdown / content_html（列表卡片不需要正文）。
// Tags 由 service 层联表填充。
type PostListItem struct {
	ID          uint64        `json:"id"`
	Title       string        `json:"title"`
	Slug        string        `json:"slug"`
	Summary     string        `json:"summary"`
	Status      string        `json:"status"`
	PublishedAt *time.Time    `json:"published_at"`
	UpdatedAt   *time.Time    `json:"updated_at,omitempty"`
	ReadTime    int           `json:"read_time"`
	Tags        []PostTagItem `json:"tags"`
}

// PostDetail 是文章详情的完整 DTO。
//
// 对应 spec GET /api/posts/:slug 响应：含 content_html / content_markdown / toc /
// read_time / author / tags。缓存层缓存本 DTO 的 JSON 序列化（spec 缓存策略章节
// 明确要求缓存完整响应 DTO，避免丢失 author/tags 字段）。
//
// CreatedAt 用于管理端详情接口（spec 第 15 接口要求 created_at 字段）；
// 公开详情接口（spec 第 2 接口）未要求 created_at，但多返回该字段对前端无害。
type PostDetail struct {
	ID              uint64        `json:"id"`
	Title           string        `json:"title"`
	Slug            string        `json:"slug"`
	Summary         string        `json:"summary"`
	ContentHTML     string        `json:"content_html"`
	ContentMarkdown string        `json:"content_markdown"`
	Status          string        `json:"status"`
	PublishedAt     *time.Time    `json:"published_at"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
	ReadTime        int           `json:"read_time"`
	Toc             []TocItem     `json:"toc"`
	Author          *Author       `json:"author"`
	Tags            []PostTagItem `json:"tags"`
}

// TocItem 是文章目录的单个条目。
//
// 对应 spec TocItem = {id: string, text: string, level: number}，
// level 取值 1-3（H1-H3），id 用于前端锚点跳转。
type TocItem struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Level int    `json:"level"`
}

// Author 是文章详情中作者信息的 DTO。
//
// 字段来自 site_info 表的 author_* 与 social_* 列。
// Bio 是作者简介段落数组（site_info.author_bio 存 JSON 字符串数组）。
// 所有字段在 site_info 未配置时可为零值/nil，前端需容错处理。
type Author struct {
	Name   string       `json:"name"`
	Role   string       `json:"role"`
	Avatar string       `json:"avatar"`
	Bio    []string     `json:"bio"`
	Social AuthorSocial `json:"social"`
}

// AuthorSocial 是 Author 的社交链接子结构。
type AuthorSocial struct {
	Github  string `json:"github"`
	Twitter string `json:"twitter"`
	Email   string `json:"email"`
}

// ArchiveYear 是归档接口（GET /api/posts/archive）的单个年份分组。
//
// 对应 spec ArchiveYear = {year: number, post_count: number, posts: PostListItem[]}，
// 组内文章按 published_at 倒序，年份按倒序排列。
type ArchiveYear struct {
	Year      int            `json:"year"`
	PostCount int            `json:"post_count"`
	Posts     []PostListItem `json:"posts"`
}

// Pagination 是分页响应的元数据。
type Pagination struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

// PaginatedResponse 是带分页的列表响应通用容器。
//
// 泛型参数 T 为列表项类型（如 PostListItem）。
// 对应 spec 中 {data: [...], pagination: {page, page_size, total}} 结构。
type PaginatedResponse[T any] struct {
	Data       []T        `json:"data"`
	Pagination Pagination `json:"pagination"`
}

// MediaItem 是媒体库列表/上传响应的单个条目 DTO。
//
// 对应 spec GET /api/admin/media 响应项与 POST /api/admin/media 响应。
// URL 字段由 service 层用 `/api/media/{id}` 拼接（DB 的 media.url 列存空占位，
// 读时拼 URL，避免 Create 后还需 Update 二次写库）。
// Width / Height 仅图片类型填充，svg / webp / 非图片为 nil。
type MediaItem struct {
	ID           uint64    `json:"id"`
	Filename     string    `json:"filename"`
	OriginalName string    `json:"original_name"`
	URL          string    `json:"url"`
	MimeType     string    `json:"mime_type"`
	Size         int64     `json:"size"`
	Width        *int      `json:"width"`
	Height       *int      `json:"height"`
	UploadedAt   time.Time `json:"uploaded_at"`
}

// MediaListParams 是媒体列表查询参数（对应 GET /api/admin/media 的查询参数）。
//
// service 层接收 page/page_size（对齐 spec），内部转为 repository.MediaListParams
// 的 offset/limit。Type 为 all / image，image 时按 mime_type 前缀 "image/" 筛选。
type MediaListParams struct {
	Q        string // 搜索 original_name，空则不过滤
	Type     string // all / image，按 mime_type 前缀筛选
	Sort     string // latest / name / size，空按 latest
	Page     int
	PageSize int
}

// AboutSection 是关于页内容段落的 DTO。
//
// 对应 spec GET /api/site/about 响应中 sections 数组项：{title, text}。
// site_info.about_sections 列存 JSON 数组字符串，由 service 层反序列化。
type AboutSection struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// AboutPage 是关于页响应的完整 DTO。
//
// 对应 spec GET /api/site/about 响应：{author, sections}。
// Author 字段类型复用 PostDetail.Author（spec 跨页面公共组件 AuthorCard 要求字段一致）。
type AboutPage struct {
	Author   Author         `json:"author"`
	Sections []AboutSection `json:"sections"`
}

// LinkItem 是友链列表的单个条目 DTO。
//
// 对应 spec GET /api/links 响应项：{name, url, description}。
// Description 为 *string，未设置时 JSON 序列化为 null（与 model.Link.Description 一致）。
type LinkItem struct {
	Name        string  `json:"name"`
	URL         string  `json:"url"`
	Description *string `json:"description"`
}

// SearchResultItem 是搜索结果项，对应 spec GET /api/search 响应项。
//
// 与 PostListItem 结构相近，但 title 与 summary 中的匹配关键字已用 <em> 标签包裹
// （前端用 CSS 控制 <em> 样式实现高亮）。不含 status / updated_at 字段
// （搜索场景仅展示已发布文章的卡片信息）。
type SearchResultItem struct {
	ID          uint64        `json:"id"`
	Title       string        `json:"title"`
	Slug        string        `json:"slug"`
	Summary     string        `json:"summary"`
	PublishedAt *time.Time    `json:"published_at"`
	ReadTime    int           `json:"read_time"`
	Tags        []PostTagItem `json:"tags"`
}

// StatsTrend 是仪表盘统计的趋势项，对比本月与上月的同口径数据。
//
// Direction 取值 up / down / flat：本月 > 上月 = up，< = down，== = flat。
// Percent 为整数百分比（保留正负号），flat 时为 0；上月为 0 时 direction=up 且 percent=100（避免除零）。
type StatsTrend struct {
	Direction string `json:"direction"`
	Percent   int    `json:"percent"`
}

// StatsOverviewTrends 是仪表盘统计的四个趋势项集合。
type StatsOverviewTrends struct {
	Total     StatsTrend `json:"total"`
	Published StatsTrend `json:"published"`
	Draft     StatsTrend `json:"draft"`
	ThisMonth StatsTrend `json:"this_month"`
}

// StatsOverview 是仪表盘统计概览，对应 spec GET /api/admin/stats/overview 响应。
//
// 四个绝对值字段（TotalPosts/PublishedPosts/DraftPosts/ThisMonthNew）为当前时点的存量/增量统计；
// Trends 对比本月与上月同口径数据，direction 与 percent 规则见 StatsTrend。
type StatsOverview struct {
	TotalPosts     uint64              `json:"total_posts"`
	PublishedPosts uint64              `json:"published_posts"`
	DraftPosts     uint64              `json:"draft_posts"`
	ThisMonthNew   uint64              `json:"this_month_new"`
	Trends         StatsOverviewTrends `json:"trends"`
}
