// 管理 API（需 JWT） — spec §API 契约总览 / 详细 API 定义 §13-§20

import client from './client'
import type {
  AdminMediaListParams,
  AdminPostDetail,
  AdminPostListItem,
  AdminPostListParams,
  MediaItem,
  PaginatedResponse,
  PostCreateBody,
  PostUpdateBody,
  StatsOverview,
  Tag,
} from '../types'

// GET /api/admin/stats/overview — 仪表盘统计
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function getAdminStatsOverview(): Promise<StatsOverview> {
  const res = await client.get<{ data: StatsOverview }>('/admin/stats/overview')
  return res.data.data
}

// GET /api/admin/posts — 文章列表（含草稿，支持 q/tag/status 筛选）
export async function getAdminPosts(
  params: AdminPostListParams = {},
): Promise<PaginatedResponse<AdminPostListItem>> {
  const res = await client.get<PaginatedResponse<AdminPostListItem>>('/admin/posts', {
    params,
  })
  return res.data
}

// GET /api/admin/posts/:id — 文章详情（含草稿，全字段，编辑器回填用）
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function getAdminPostByID(id: number): Promise<AdminPostDetail> {
  const res = await client.get<{ data: AdminPostDetail }>(`/admin/posts/${id}`)
  return res.data.data
}

// POST /api/admin/posts — 创建文章
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function createPost(body: PostCreateBody): Promise<AdminPostDetail> {
  const res = await client.post<{ data: AdminPostDetail }>('/admin/posts', body)
  return res.data.data
}

// PUT /api/admin/posts/:id — 更新文章
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function updatePost(
  id: number,
  body: PostUpdateBody,
): Promise<AdminPostDetail> {
  const res = await client.put<{ data: AdminPostDetail }>(`/admin/posts/${id}`, body)
  return res.data.data
}

// DELETE /api/admin/posts/:id — 删除文章
export async function deletePost(id: number): Promise<void> {
  await client.delete(`/admin/posts/${id}`)
}

// GET /api/admin/tags — 标签列表（编辑器自动补全用，无 count/size）
export async function getAdminTags(): Promise<{ data: Tag[] }> {
  const res = await client.get<{ data: Tag[] }>('/admin/tags')
  return res.data
}

// GET /api/admin/media — 媒体列表（分页/搜索/排序）
export async function getAdminMedia(
  params: AdminMediaListParams = {},
): Promise<PaginatedResponse<MediaItem>> {
  const res = await client.get<PaginatedResponse<MediaItem>>('/admin/media', { params })
  return res.data
}

// POST /api/admin/media — 上传媒体（multipart/form-data）
// 后端统一响应包装 {data: T}，需取 res.data.data
export async function uploadMedia(file: File): Promise<MediaItem> {
  const formData = new FormData()
  formData.append('file', file)
  const res = await client.post<{ data: MediaItem }>('/admin/media', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  return res.data.data
}

// DELETE /api/admin/media/:id — 删除媒体
export async function deleteMedia(id: number): Promise<void> {
  await client.delete(`/admin/media/${id}`)
}
