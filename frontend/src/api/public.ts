// 公开 API（无需鉴权） — spec §API 契约总览 / 详细 API 定义 §1-§12

import client, { setToken } from './client'
import type {
  AboutPage,
  ArchiveYear,
  Link,
  LoginRequest,
  LoginResponse,
  PaginatedResponse,
  PostDetail,
  PostListItem,
  PostListParams,
  SearchParams,
  SearchResultItem,
  TagCloudItem,
  TagDetail,
  TagPostListParams,
} from '../types'

// GET /api/posts — 已发布文章列表（分页，支持 sort/tag 筛选）
export async function getPosts(
  params: PostListParams = {},
): Promise<PaginatedResponse<PostListItem>> {
  const res = await client.get<PaginatedResponse<PostListItem>>('/posts', { params })
  return res.data
}

// GET /api/posts/:slug — 文章详情（含 toc/read_time/author/tags）
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function getPostBySlug(slug: string): Promise<PostDetail> {
  const res = await client.get<{ data: PostDetail }>(`/posts/${slug}`)
  return res.data.data
}

// GET /api/posts/:slug/related — 相关文章
export async function getRelatedPosts(
  slug: string,
  limit?: number,
): Promise<{ data: PostListItem[] }> {
  const res = await client.get<{ data: PostListItem[] }>(`/posts/${slug}/related`, {
    params: limit !== undefined ? { limit } : undefined,
  })
  return res.data
}

// GET /api/archive — 按年份归档
export async function getArchive(): Promise<{ data: ArchiveYear[] }> {
  const res = await client.get<{ data: ArchiveYear[] }>('/archive')
  return res.data
}

// GET /api/search — 搜索文章（summary 含 <em> 高亮）
export async function searchPosts(
  params: SearchParams,
): Promise<PaginatedResponse<SearchResultItem>> {
  const res = await client.get<PaginatedResponse<SearchResultItem>>('/search', { params })
  return res.data
}

// GET /api/search/popular — 热门搜索词
export async function getPopularSearchTerms(): Promise<{ data: string[] }> {
  const res = await client.get<{ data: string[] }>('/search/popular')
  return res.data
}

// GET /api/tags — 标签云
export async function getTagsCloud(): Promise<{ data: TagCloudItem[] }> {
  const res = await client.get<{ data: TagCloudItem[] }>('/tags')
  return res.data
}

// GET /api/tags/:slug — 标签详情
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function getTagBySlug(slug: string): Promise<TagDetail> {
  const res = await client.get<{ data: TagDetail }>(`/tags/${slug}`)
  return res.data.data
}

// GET /api/tags/:slug/posts — 标签下文章（分页）
export async function getPostsByTag(
  slug: string,
  params: TagPostListParams = {},
): Promise<PaginatedResponse<PostListItem>> {
  const res = await client.get<PaginatedResponse<PostListItem>>(`/tags/${slug}/posts`, {
    params,
  })
  return res.data
}

// GET /api/links — 友链列表
export async function getLinks(): Promise<{ data: Link[] }> {
  const res = await client.get<{ data: Link[] }>('/links')
  return res.data
}

// GET /api/site/about — 关于页内容
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function getSiteAbout(): Promise<AboutPage> {
  const res = await client.get<{ data: AboutPage }>('/site/about')
  return res.data.data
}

// GET /api/media/:id — 媒体文件公开访问 URL（不直接请求，返回 URL 字符串）
export function getMediaByID(id: number): string {
  return `/api/media/${id}`
}

// POST /api/auth/login — 登录，成功后持久化 token
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function login(params: LoginRequest): Promise<LoginResponse> {
  const res = await client.post<{ data: LoginResponse }>('/auth/login', params)
  setToken(res.data.data.token)
  return res.data.data
}
