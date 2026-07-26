// 归档 — 路由 /archive，原型 archive.html
// 时间线：按年份分组（年份倒序，组内文章 published_at 倒序）
// 调用 getArchive() — 返回 { data: ArchiveYear[] }

import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import TagPill from '../components/TagPill'
import { getArchive } from '../api/public'
import type { ArchiveYear } from '../types'
import styles from './Archive.module.css'

// 月份日期格式化 — 仅展示 MM-DD
function formatMonthDay(iso: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${m}-${day}`
}

export default function Archive() {
  const [years, setYears] = useState<ArchiveYear[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    getArchive()
      .then((res) => {
        if (cancelled) return
        // API 返回应已按年份倒序、组内文章按 published_at 倒序；
        // 这里做防御性排序，保证 UI 一致
        const sorted = [...(res.data ?? [])].sort((a, b) => b.year - a.year)
        sorted.forEach((y) => {
          y.posts.sort((a, b) => {
            const ta = a.published_at ? new Date(a.published_at).getTime() : 0
            const tb = b.published_at ? new Date(b.published_at).getTime() : 0
            return tb - ta
          })
        })
        setYears(sorted)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(err instanceof Error ? err.message : '加载归档失败')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [])

  const total = years.reduce((sum, y) => sum + y.post_count, 0)

  if (loading) {
    return (
      <main className={styles.timeline}>
        <p className={styles.state}>加载中…</p>
      </main>
    )
  }

  if (error) {
    return (
      <main className={styles.timeline}>
        <p className={styles.stateError}>{error}</p>
      </main>
    )
  }

  return (
    <main>
      <section className={styles.header}>
        <h1 className={styles.headerTitle}>归档</h1>
        <p className={styles.headerSubtitle}>
          共 <span className={styles.headerCount}>{total}</span> 篇文章，按时间倒序排列
        </p>
      </section>

      <section className={styles.timeline} aria-label="文章时间线">
        {years.length === 0 ? (
          <p className={styles.state}>还没有文章发布。</p>
        ) : (
          years.map((year) => (
            <div key={year.year} className={styles.year} id={`year-${year.year}`}>
              <div className={styles.yearHead}>
                <h2 className={styles.yearHeading}>{year.year}</h2>
                <span className={styles.yearCount}>{year.post_count} 篇</span>
              </div>
              <ol className={styles.list}>
                {year.posts.map((post) => (
                  <li key={post.id} className={styles.item}>
                    <time className={styles.date} dateTime={post.published_at ?? undefined}>
                      {formatMonthDay(post.published_at)}
                    </time>
                    <div className={styles.content}>
                      <h3 className={styles.title}>
                        <Link to={`/posts/${post.slug}`} className={styles.titleLink}>
                          {post.title}
                        </Link>
                      </h3>
                      {post.tags.length > 0 && (
                        <div className={styles.tags}>
                          {post.tags.map((tag) => (
                            <TagPill key={tag.slug} tag={tag} />
                          ))}
                        </div>
                      )}
                      <p className={styles.excerpt}>{post.summary}</p>
                    </div>
                  </li>
                ))}
              </ol>
            </div>
          ))
        )}
      </section>
    </main>
  )
}
