// 标签详情 — 路由 /tags/:slug，原型 tag-detail.html
// 返回链接 + 标签头部 + 描述 + 文章列表 + 分页

import { useEffect, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import TagPill from '../components/TagPill'
import Pagination from '../components/Pagination'
import { getTagBySlug, getPostsByTag } from '../api/public'
import type { PostListItem, TagDetail as TagDetailType } from '../types'
import styles from './TagDetail.module.css'

const PAGE_SIZE = 10

function formatDate(iso: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  })
}

export default function TagDetail() {
  const { slug } = useParams<{ slug: string }>()
  const [searchParams] = useSearchParams()
  const page = Math.max(1, Number(searchParams.get('page')) || 1)

  const [tag, setTag] = useState<TagDetailType | null>(null)
  const [posts, setPosts] = useState<PostListItem[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!slug) return
    let cancelled = false
    setLoading(true)
    setError(null)
    setTag(null)
    setPosts([])
    setTotal(0)
    Promise.all([getTagBySlug(slug), getPostsByTag(slug, { page, page_size: PAGE_SIZE })])
      .then(([t, list]) => {
        if (cancelled) return
        setTag(t)
        setPosts(list.data ?? [])
        setTotal(list.pagination.total)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(err instanceof Error ? err.message : '加载标签失败')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [slug, page])

  if (loading) {
    return (
      <main>
        <p className={styles.state}>加载中…</p>
      </main>
    )
  }

  if (error || !tag) {
    return (
      <main>
        <p className={styles.stateError}>{error ?? '标签不存在'}</p>
        <p className={styles.state}>
          <Link to="/tags" className={styles.backLink}>
            ← 返回全部标签
          </Link>
        </p>
      </main>
    )
  }

  return (
    <main>
      <section className={styles.pageHead}>
        <Link to="/tags" className={styles.backLink}>
          ← 返回全部标签
        </Link>
        <h1 className={styles.pageTitle}>{tag.name}</h1>
        <p className={styles.pageSubtitle}>{tag.count} 篇文章 · 按时间倒序</p>
        {tag.description && <p className={styles.desc}>{tag.description}</p>}
      </section>

      <section className={styles.postListSection} aria-label="文章列表">
        {posts.length === 0 ? (
          <p className={styles.state}>该标签下还没有文章。</p>
        ) : (
          <>
            <ol className={styles.postList}>
              {posts.map((post) => (
                <li key={post.id}>
                  <article className={styles.postItem}>
                    <div className={styles.postItemMeta}>
                      <time className={styles.postItemMetaTime} dateTime={post.published_at ?? undefined}>
                        {formatDate(post.published_at)}
                      </time>
                      <span className={styles.postItemSep} aria-hidden="true">
                        ·
                      </span>
                      <span>{post.read_time} min read</span>
                    </div>
                    <h2 className={styles.postItemTitle}>
                      <Link to={`/posts/${post.slug}`} className={styles.postItemTitleLink}>
                        {post.title}
                      </Link>
                    </h2>
                    <p className={styles.postItemExcerpt}>{post.summary}</p>
                    {post.tags.length > 0 && (
                      <div className={styles.postItemTags}>
                        {post.tags.map((t) => (
                          <TagPill key={t.slug} tag={t} />
                        ))}
                      </div>
                    )}
                  </article>
                </li>
              ))}
            </ol>
            <Pagination page={page} page_size={PAGE_SIZE} total={total} />
          </>
        )}
      </section>
    </main>
  )
}
