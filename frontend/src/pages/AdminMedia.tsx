// 后台媒体库 — 路由 /admin/media，原型 admin-media.html
// 媒体网格 + 上传 + 搜索 + 类型筛选 + 排序 + 复制 URL + 删除 + 分页

import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { deleteMedia, getAdminMedia, uploadMedia } from '../api/admin'
import type {
  AdminMediaListParams,
  MediaItem,
  MediaListSort,
  MediaListType,
} from '../types'
import styles from './AdminMedia.module.css'

const PAGE_SIZE = 24

function formatDate(iso: string): string {
  return iso.slice(0, 10)
}

// 字节大小友好显示
function formatSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '—'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

// 判断是否图片类型（用于决定缩略图渲染方式）
function isImage(item: MediaItem): boolean {
  return item.mime_type.startsWith('image/') || /\.(png|jpe?g|gif|webp|svg|bmp|avif)$/i.test(item.filename)
}

// 构建保留其他参数的 URL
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

export default function AdminMedia() {
  const [searchParams] = useSearchParams()
  const page = Math.max(1, Number(searchParams.get('page') ?? '1') || 1)
  const type = (searchParams.get('type') ?? 'all') as MediaListType
  const sort = (searchParams.get('sort') ?? 'latest') as MediaListSort
  const qFromUrl = searchParams.get('q') ?? ''

  // 搜索框本地状态
  const [qInput, setQInput] = useState(qFromUrl)

  // 列表数据
  const [list, setList] = useState<MediaItem[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  // 上传 / 删除 / 复制状态
  const [uploading, setUploading] = useState(false)
  const [uploadMsg, setUploadMsg] = useState<string | null>(null)
  const [copiedId, setCopiedId] = useState<number | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)

  // 同步 URL q 到本地输入框
  useEffect(() => {
    setQInput(qFromUrl)
  }, [qFromUrl])

  // 拉取媒体列表
  useEffect(() => {
    let cancelled = false
    const params: AdminMediaListParams = {
      page,
      page_size: PAGE_SIZE,
      sort,
    }
    if (type !== 'all') params.type = type
    if (qFromUrl) params.q = qFromUrl

    async function run() {
      setLoading(true)
      setError(null)
      try {
        const res = await getAdminMedia(params)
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
  }, [page, type, sort, qFromUrl])

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  // 分页页码
  const pageItems = useMemo(() => {
    const items: number[] = []
    const start = Math.max(1, Math.min(page - 2, totalPages - 4))
    const end = Math.min(totalPages, start + 4)
    for (let i = start; i <= end; i++) items.push(i)
    return items
  }, [page, totalPages])

  // 上传文件
  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    setUploading(true)
    setUploadMsg(null)
    setError(null)
    try {
      await uploadMedia(file)
      setUploadMsg(`已上传：${file.name}`)
      // 上传成功后跳回第一页刷新（避免上传后还在最后一页看不到新文件）
      if (page !== 1) {
        const url = buildUrl(searchParams, { page: null })
        window.history.pushState(null, '', `${window.location.pathname}${url}`)
        window.dispatchEvent(new PopStateEvent('popstate'))
      } else {
        // 已经在第一页，手动触发刷新
        window.location.reload()
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : '上传失败'
      setError(msg)
    } finally {
      setUploading(false)
      // 清空 input，便于再次选择同一文件
      if (fileInputRef.current) fileInputRef.current.value = ''
    }
  }

  // 复制 URL 到剪贴板
  const handleCopyUrl = async (item: MediaItem) => {
    try {
      await navigator.clipboard.writeText(item.url)
      setCopiedId(item.id)
      setTimeout(() => setCopiedId(null), 1500)
    } catch {
      // 剪贴板 API 不可用时回退到 execCommand
      const ta = document.createElement('textarea')
      ta.value = item.url
      document.body.appendChild(ta)
      ta.select()
      try {
        document.execCommand('copy')
        setCopiedId(item.id)
        setTimeout(() => setCopiedId(null), 1500)
      } catch {
        setError('复制失败，请手动复制')
      }
      document.body.removeChild(ta)
    }
  }

  // 删除媒体
  const handleDelete = async (item: MediaItem) => {
    if (!window.confirm(`确认删除文件「${item.filename}」？此操作不可撤销。`)) return
    try {
      await deleteMedia(item.id)
      // 删除后重新拉取当前页
      window.location.reload()
    } catch (err) {
      const msg = err instanceof Error ? err.message : '删除失败'
      window.alert(msg)
    }
  }

  // 搜索提交
  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    const url = buildUrl(searchParams, {
      page: null,
      q: qInput.trim() || null,
    })
    window.history.pushState(null, '', `${window.location.pathname}${url}`)
    window.dispatchEvent(new PopStateEvent('popstate'))
  }

  return (
    <section className={styles.section}>
      {/* 页面标题 + 上传按钮 */}
      <div className={styles.pageHead}>
        <div className={styles.pageHeadText}>
          <h1 className={styles.title}>媒体库</h1>
          <p className={styles.subtitle}>管理文章配图与附件</p>
        </div>
        <input
          ref={fileInputRef}
          type="file"
          className={styles.fileInput}
          onChange={handleUpload}
          disabled={uploading}
          aria-label="上传文件"
        />
        <button
          type="button"
          className={`${styles.btn} ${styles.btnPrimary}`}
          onClick={() => fileInputRef.current?.click()}
          disabled={uploading}
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <polyline points="17 8 12 3 7 8" />
            <line x1="12" y1="3" x2="12" y2="15" />
          </svg>
          <span>{uploading ? '上传中…' : '上传文件'}</span>
        </button>
      </div>

      {uploadMsg && <p className={styles.uploadMsg}>{uploadMsg}</p>}

      {/* 媒体筛选条 */}
      <div className={styles.toolbar}>
        <form className={styles.search} onSubmit={handleSearchSubmit}>
          <svg className={styles.searchIcon} width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" />
          </svg>
          <input
            type="search"
            className={styles.searchInput}
            placeholder="搜索文件名…"
            aria-label="搜索媒体文件"
            value={qInput}
            onChange={(e) => setQInput(e.target.value)}
          />
        </form>
        <div className={styles.filters}>
          <div className={styles.typeGroup} role="group" aria-label="类型筛选">
            <Link
              to={buildUrl(searchParams, { page: null, type: null })}
              className={`${styles.typeBtn} ${type === 'all' ? styles.typeBtnActive : ''}`}
              aria-pressed={type === 'all'}
            >
              全部
            </Link>
            <Link
              to={buildUrl(searchParams, { page: null, type: 'image' })}
              className={`${styles.typeBtn} ${type === 'image' ? styles.typeBtnActive : ''}`}
              aria-pressed={type === 'image'}
            >
              图片
            </Link>
          </div>
          <label className={styles.sortLabel}>
            <span className={styles.sortLabelText}>排序</span>
            <Link
              to={buildUrl(searchParams, { page: null, sort: null })}
              className={`${styles.sortChip} ${sort === 'latest' ? styles.sortChipActive : ''}`}
            >
              最新上传
            </Link>
            <Link
              to={buildUrl(searchParams, { page: null, sort: 'name' })}
              className={`${styles.sortChip} ${sort === 'name' ? styles.sortChipActive : ''}`}
            >
              文件名
            </Link>
            <Link
              to={buildUrl(searchParams, { page: null, sort: 'size' })}
              className={`${styles.sortChip} ${sort === 'size' ? styles.sortChipActive : ''}`}
            >
              文件大小
            </Link>
          </label>
        </div>
      </div>

      {/* 错误提示 */}
      {error && <p className={styles.error}>{error}</p>}

      {/* 媒体网格 */}
      {loading ? (
        <div className={styles.state}>
          <p className={styles.stateText}>加载中…</p>
        </div>
      ) : list.length === 0 && !error ? (
        <div className={styles.state}>
          <p className={styles.stateText}>暂无媒体文件</p>
        </div>
      ) : (
        <section className={styles.grid} aria-label="媒体资源列表">
          {list.map((item) => {
            const image = isImage(item)
            const copied = copiedId === item.id
            return (
              <article key={item.id} className={styles.card}>
                <div className={styles.thumb}>
                  {image ? (
                    <img src={item.url} alt={item.original_name} loading="lazy" />
                  ) : (
                    <div className={styles.thumbPlaceholder}>
                      <svg width="36" height="36" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
                        <polyline points="14 2 14 8 20 8" />
                      </svg>
                    </div>
                  )}
                  <div className={styles.actions}>
                    <button
                      type="button"
                      className={styles.iconBtn}
                      aria-label={copied ? '已复制' : '复制链接'}
                      title={copied ? '已复制' : '复制链接'}
                      onClick={() => handleCopyUrl(item)}
                    >
                      {copied ? (
                        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                          <polyline points="20 6 9 17 4 12" />
                        </svg>
                      ) : (
                        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                          <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
                          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                        </svg>
                      )}
                    </button>
                    <Link
                      to="/admin/posts/new"
                      className={styles.iconBtn}
                      aria-label="插入到编辑器"
                      title="插入到编辑器"
                    >
                      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
                        <polyline points="14 2 14 8 20 8" />
                        <line x1="12" y1="18" x2="12" y2="12" />
                        <line x1="9" y1="15" x2="15" y2="15" />
                      </svg>
                    </Link>
                    <button
                      type="button"
                      className={`${styles.iconBtn} ${styles.iconBtnDanger}`}
                      aria-label="删除"
                      title="删除"
                      onClick={() => handleDelete(item)}
                    >
                      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        <polyline points="3 6 5 6 21 6" />
                        <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                      </svg>
                    </button>
                  </div>
                </div>
                <div className={styles.body}>
                  <span className={styles.name} title={item.filename}>
                    {item.filename}
                  </span>
                  <div className={styles.meta}>
                    <span>{formatSize(item.size)}</span>
                    <span className={styles.metaSep} aria-hidden="true">·</span>
                    <time dateTime={item.uploaded_at}>{formatDate(item.uploaded_at)}</time>
                  </div>
                </div>
              </article>
            )
          })}
        </section>
      )}

      {/* 分页 */}
      {totalPages > 1 && (
        <nav className={styles.pagination} aria-label="媒体分页">
          <Link
            to={buildUrl(searchParams, { page: page > 1 ? String(page - 1) : null })}
            className={`${styles.pageBtn} ${page <= 1 ? styles.pageBtnDisabled : ''}`}
            aria-disabled={page <= 1}
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <polyline points="15 18 9 12 15 6" />
            </svg>
            <span>上一页</span>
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
            <span>下一页</span>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <polyline points="9 18 15 12 9 6" />
            </svg>
          </Link>
        </nav>
      )}
    </section>
  )
}
