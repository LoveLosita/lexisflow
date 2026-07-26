// 前后端对接类型定义 — source of truth: 前后端对接契约 spec.md
// 严格按 spec 字段定义，不使用 any。

// ============ 通用 ============

export interface Pagination {
  page: number
  page_size: number
  total: number
}

export interface PaginatedResponse<T> {
  data: T[]
  pagination: Pagination
}

// ============ 标签 ============

export interface Tag {
  name: string
  slug: string
}

export type TagSize = 'xs' | 'sm' | 'md' | 'lg' | 'xl'

export interface TagCloudItem extends Tag {
  count: number
  size: TagSize
}

export interface TagDetail extends TagCloudItem {
  description?: string
}

// ============ 文章 ============

export type PostStatus = 'published' | 'draft'

export type PostSort = 'recent' | 'popular'

export interface TocItem {
  id: string
  text: string
  level: number
}

export interface PostListItem {
  id: number
  title: string
  slug: string
  summary: string
  status: PostStatus
  published_at: string | null
  read_time: number
  tags: Tag[]
}

export interface PostDetail extends PostListItem {
  content_html: string
  content_markdown: string
  updated_at: string
  toc: TocItem[]
  author: Author
}

// 管理列表项：spec §14，比公开列表多 updated_at 字段
export interface AdminPostListItem extends PostListItem {
  updated_at: string
}

// 管理详情：spec §15，保留全字段（编辑器回填需要 content_markdown）
export interface AdminPostDetail extends PostListItem {
  content_html: string
  content_markdown: string
  created_at: string
  updated_at: string
  toc: TocItem[]
}

// 搜索结果项：与 PostListItem 结构一致，title/summary 可能含 <em> 高亮片段
export type SearchResultItem = PostListItem

export interface PostCreateBody {
  title: string
  slug?: string
  content_markdown: string
  summary?: string
  status: PostStatus
  tags?: string[]
}

export type PostUpdateBody = PostCreateBody

// ============ 归档 ============

export interface ArchiveYear {
  year: number
  post_count: number
  posts: PostListItem[]
}

// ============ 站点（作者 / 关于 / 友链） ============

export interface AuthorSocial {
  github?: string
  twitter?: string
  email?: string
}

export interface Author {
  name: string
  role?: string
  avatar?: string
  bio: string[]
  social: AuthorSocial
}

export interface AboutSection {
  title: string
  text: string
}

export interface AboutPage {
  author: Author
  sections: AboutSection[]
}

export interface Link {
  name: string
  url: string
  description?: string
}

// ============ 媒体 ============

export interface MediaItem {
  id: number
  filename: string
  original_name: string
  url: string
  mime_type: string
  size: number
  width?: number
  height?: number
  uploaded_at: string
}

export type MediaListType = 'all' | 'image'

export type MediaListSort = 'latest' | 'name' | 'size'

// ============ 仪表盘统计 ============

export type TrendDirection = 'up' | 'down' | 'flat'

export interface Trend {
  direction: TrendDirection
  percent: number
}

export interface StatsOverview {
  total_posts: number
  published_posts: number
  draft_posts: number
  this_month_new: number
  trends: {
    total: Trend
    published: Trend
    draft: Trend
    this_month: Trend
  }
}

// ============ 认证 ============

export interface LoginRequest {
  username: string
  password: string
}

export interface LoginResponse {
  token: string
  expires_at: string
}

// ============ 查询参数 ============

export interface PostListParams {
  page?: number
  page_size?: number
  sort?: PostSort
  tag?: string
}

export interface SearchParams {
  q: string
  page?: number
  page_size?: number
}

export interface TagPostListParams {
  page?: number
  page_size?: number
}

export interface AdminPostListParams {
  page?: number
  page_size?: number
  status?: 'all' | PostStatus
  q?: string
  tag?: string
}

export interface AdminMediaListParams {
  page?: number
  page_size?: number
  q?: string
  type?: MediaListType
  sort?: MediaListSort
}
