// 后台文章管理 — 路由 /admin/posts，原型 admin-posts.html
// 筛选（status / q / tag）+ 表格 + 分页 + 删除（window.confirm）

import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { deletePost, getAdminPosts, getAdminTags } from '../api/admin'
import type {
  AdminPostListItem,
  AdminPostListParams,
  PostStatus,
  Tag,
} from '../types'
import styles from './AdminPosts.module.css'

type StatusFilter = 'all' | PostStatus

const PAGE_SIZE = 10

function formatDate(iso: string): string {
  return iso.slice(0, 10)
}

// 构建保留其他参数的 URL，用于分页 / 筛选切换
function buildUrl(base: URLSearchParams, updates: Record<string, string | null>): string {
  const params = new URLSearchParams(base)
  for (const [key, value] of Object.entries(updates)) {
    if (value === null || value === '') {
      params.delete(key)
    } else {
      params.set(key, value)
    }
  }
  const qs = params.toString()
  return qs ? `?${qs}` : ''
}

export default function AdminPosts() {
  const [searchParams] = useSearchParams()
  const page = Math.max(1, Number(searchParams.get('page') ?? '1') || 1)
  const status = (searchParams.get('status') ?? 'all') as StatusFilter
  const tag = searchParams.get('tag') ?? ''
  const qFromUrl = searchParams.get('q') ?? ''

  // 搜索框本地状态：仅在提交时同步到 URL，避免每次按键打 API
  const [qInput, setQInput] = useState(qFromUrl)

  // 列表数据
  const [list, setList] = useState<AdminPostListItem[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  // 标签列表（筛选下拉用）
  const [tags, setTags] = useState<Tag[]>([])

  // 同步 URL q 到本地输入框（用户点筛选/分页后回填）
  useEffect(() => {
    setQInput(qFromUrl)
  }, [qFromUrl])

  // 拉取标签列表（仅一次）
  useEffect(() => {
    let cancelled = false
    async function loadTags() {
      try {
        const res = await getAdminTags()
        if (!cancelled) setTags(res.data ?? [])
      } catch {
        // 标签加载失败不阻断主流程
      }
    }
    loadTags()
    return () => {
      cancelled = true
    }
  }, [])

  // 拉取文章列表（依赖 page / status / tag / qFromUrl）
  useEffect(() => {
    let cancelled = false
    const params: AdminPostListParams = {
      page,
      page_size: PAGE_SIZE,
    }
    if (status !== 'all') params.status = status
    if (tag) params.tag = tag
    if (qFromUrl) params.q = qFromUrl

    async function run() {
      setLoading(true)
      setError(null)
      try {
        const res = await getAdminPosts(params)
        if (cancelled) return
        setList(res.data)
        setTotal(res.pagination.total)
      } catch (err) {
        if (cancelled) return
        setError(err instanceof Error ? err.message : '加载失败')
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    run()
    return () => {
      cancelled = true
    }
  }, [page, status, tag, qFromUrl])

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const handleDelete = async (id: number, title: string) => {
    if (!window.confirm(`确认删除文章「${title}」？此操作不可撤销。`)) return
    try {
      await deletePost(id)
      // 删除后重新拉取当前页（依赖变化触发）
      // 通过修改 searchParams 触发 effect 不方便，这里手动刷新
      window.location.reload()
    } catch (err) {
      const msg = err instanceof Error ? err.message : '删除失败'
      window.alert(msg)
    }
  }

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    const target = window.location.pathname
    const url = buildUrl(searchParams, {
      page: null,
      q: qInput.trim() || null,
    })
    window.history.pushState(null, '', `${target}${url}`)
    // pushState 不会触发 React Router 重新渲染，需要主动 dispatch
    window.dispatchEvent(new PopStateEvent('popstate'))
  }

  // 分页页码按钮（最多展示 5 个，当前页居中）
  const pageItems = useMemo(() => {
    const items: number[] = []
    const start = Math.max(1, Math.min(page - 2, totalPages - 4))
    const end = Math.min(totalPages, start + 4)
    for (let i = start; i <= end; i++) items.push(i)
    return items
  }, [page, totalPages])

  return (
    <section className={styles.section}>
      <div className={styles.head}>
        <h1 className={styles.title}>文章管理</h1>
        <Link to="/admin/posts/new" className={`${styles.btn} ${styles.btnPrimary}`}>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <line x1="12" y1="5" x2="12" y2="19" />
            <line x1="5" y1="12" x2="19" y2="12" />
          </svg>
          <span>写新文章</span>
        </Link>
      </div>

      <div className={styles.filterbar}>
        <form className={styles.search} onSubmit={handleSearchSubmit}>
          <svg className={styles.searchIcon} width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" />
          </svg>
          <input
            type="search"
            className={styles.searchInput}
            placeholder="搜索文章标题或摘要…"
            aria-label="搜索文章"
            value={qInput}
            onChange={(e) => setQInput(e.target.value)}
          />
        </form>
        <div className={styles.selects}>
          <label className={styles.select}>
            <span className={styles.selectLabel}>状态</span>
            <Link
              to={buildUrl(searchParams, {
                page: null,
                status: status === 'all' ? null : status,
              })}
              className={`${styles.selectChip} ${status === 'all' ? styles.selectChipActive : ''}`}
              aria-pressed={status === 'all'}
            >
              全部
            </Link>
            <Link
              to={buildUrl(searchParams, { page: null, status: 'published' })}
              className={`${styles.selectChip} ${status === 'published' ? styles.selectChipActive : ''}`}
              aria-pressed={status === 'published'}
            >
              已发布
            </Link>
            <Link
              to={buildUrl(searchParams, { page: null, status: 'draft' })}
              className={`${styles.selectChip} ${status === 'draft' ? styles.selectChipActive : ''}`}
              aria-pressed={status === 'draft'}
            >
              草稿
            </Link>
          </label>
          <label className={styles.tagSelect}>
            <span className={styles.selectLabel}>标签</span>
            <Link
              to={buildUrl(searchParams, { page: null, tag: null })}
              className={`${styles.selectChip} ${tag === '' ? styles.selectChipActive : ''}`}
            >
              全部标签
            </Link>
            {tags.map((t) => (
              <Link
                key={t.slug}
                to={buildUrl(searchParams, { page: null, tag: t.slug })}
                className={`${styles.selectChip} ${tag === t.slug ? styles.selectChipActive : ''}`}
              >
                {t.name}
              </Link>
            ))}
          </label>
        </div>
      </div>

      <div className={styles.tableWrap}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th scope="col" className={styles.colTitle}>
                标题
              </th>
              <th scope="col" className={styles.colStatus}>
                状态
              </th>
              <th scope="col" className={styles.colTags}>
                标签
              </th>
              <th scope="col" className={styles.colDate}>
                更新时间
              </th>
              <th scope="col" className={styles.colActions}>
                <span className="sr-only">操作</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {loading && (
              <tr>
                <td colSpan={5} className={styles.stateCell}>
                  加载中…
                </td>
              </tr>
            )}
            {!loading && error && (
              <tr>
                <td colSpan={5} className={`${styles.stateCell} ${styles.stateError}`}>
                  {error}
                </td>
              </tr>
            )}
            {!loading && !error && list.length === 0 && (
              <tr>
                <td colSpan={5} className={styles.stateCell}>
                  暂无文章
                </td>
              </tr>
            )}
            {!loading &&
              !error &&
              list.map((post) => (
                <tr key={post.id}>
                  <td className={styles.colTitle}>
                    <Link to={`/admin/posts/${post.id}/edit`} className={styles.titleLink}>
                      {post.title}
                    </Link>
                  </td>
                  <td className={styles.colStatus}>
                    <span
                      className={`${styles.pill} ${
                        post.status === 'published' ? styles.pillPublished : styles.pillDraft
                      }`}
                    >
                      {post.status === 'published' ? '已发布' : '草稿'}
                    </span>
                  </td>
                  <td className={styles.colTags}>
                    {post.tags.length === 0 && <span className={styles.noTags}>—</span>}
                    {post.tags.map((t) => (
                      <span key={t.slug} className={styles.tagChip}>
                        {t.name}
                      </span>
                    ))}
                  </td>
                  <td className={styles.colDate}>
                    <time dateTime={post.updated_at}>{formatDate(post.updated_at)}</time>
                  </td>
                  <td className={styles.colActions}>
                    <Link
                      to={`/admin/posts/${post.id}/edit`}
                      className={styles.iconBtn}
                      aria-label="编辑文章"
                    >
                      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        <path d="M12 20h9" />
                        <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4Z" />
                      </svg>
                    </Link>
                    <button
                      type="button"
                      className={`${styles.iconBtn} ${styles.iconBtnDanger}`}
                      aria-label="删除文章"
                      onClick={() => handleDelete(post.id, post.title)}
                    >
                      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        <polyline points="3 6 5 6 21 6" />
                        <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                      </svg>
                    </button>
                  </td>
                </tr>
              ))}
          </tbody>
        </table>
      </div>

      {totalPages > 1 && (
        <nav className={styles.pagination} aria-label="分页">
          <Link
            to={buildUrl(searchParams, { page: page > 1 ? String(page - 1) : null })}
            className={`${styles.pageBtn} ${page <= 1 ? styles.pageBtnDisabled : ''}`}
            aria-disabled={page <= 1}
          >
            上一页
          </Link>
          <ol className={styles.pages}>
            {pageItems.map((p) => (
              <li key={p}>
                <Link
                  to={buildUrl(searchParams, { page: p === 1 ? null : String(p) })}
                  className={`${styles.page} ${p === page ? styles.pageActive : ''}`}
                  aria-current={p === page ? 'page' : undefined}
                >
                  {p}
                </Link>
              </li>
            ))}
          </ol>
          <Link
            to={buildUrl(searchParams, { page: page < totalPages ? String(page + 1) : null })}
            className={`${styles.pageBtn} ${page >= totalPages ? styles.pageBtnDisabled : ''}`}
            aria-disabled={page >= totalPages}
          >
            下一页
          </Link>
        </nav>
      )}
    </section>
  )
}
