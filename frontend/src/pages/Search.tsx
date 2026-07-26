// 搜索 — 路由 /search，原型 search.html
// 搜索表单（提交时更新 URL ?q=...&page=1）+ 结果列表（title/summary 含 <em> 高亮）+ 热门搜索侧边栏 + 空状态

import { useEffect, useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import TagPill from '../components/TagPill'
import { searchPosts, getPopularSearchTerms } from '../api/public'
import type { SearchResultItem } from '../types'
import styles from './Search.module.css'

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

export default function Search() {
  const [searchParams, setSearchParams] = useSearchParams()
  const q = searchParams.get('q') ?? ''
  const page = Math.max(1, Number(searchParams.get('page')) || 1)

  // 表单输入框本地状态 — 仅控制输入，提交时才写入 URL
  const [input, setInput] = useState(q)

  const [results, setResults] = useState<SearchResultItem[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [popularTerms, setPopularTerms] = useState<string[]>([])

  // 输入框与 URL q 同步（如直接点热门词跳转）
  useEffect(() => {
    setInput(q)
  }, [q])

  // 搜索结果随 q / page 变化
  useEffect(() => {
    if (!q) {
      setResults([])
      setTotal(0)
      return
    }
    let cancelled = false
    setLoading(true)
    setError(null)
    searchPosts({ q, page, page_size: PAGE_SIZE })
      .then((res) => {
        if (cancelled) return
        setResults(res.data)
        setTotal(res.pagination.total)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(err instanceof Error ? err.message : '搜索失败')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [q, page])

  // 热门搜索词只拉一次
  useEffect(() => {
    let cancelled = false
    getPopularSearchTerms()
      .then((res) => {
        if (cancelled) return
        setPopularTerms(res.data ?? [])
      })
      .catch(() => {
        // 静默失败
      })
    return () => {
      cancelled = true
    }
  }, [])

  const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const trimmed = input.trim()
    const params = new URLSearchParams(searchParams)
    if (trimmed) {
      params.set('q', trimmed)
      params.set('page', '1')
    } else {
      params.delete('q')
      params.delete('page')
    }
    setSearchParams(params)
  }

  const hasQuery = q.length > 0

  return (
    <main>
      <section className={styles.hero} aria-label="搜索">
        <div className={styles.heroInner}>
          <form className={styles.form} role="search" onSubmit={handleSubmit}>
            <div className={styles.formField}>
              <span className={styles.formIcon} aria-hidden="true">
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <circle cx="11" cy="11" r="8" />
                  <path d="m21 21-4.3-4.3" />
                </svg>
              </span>
              <input
                type="search"
                className={styles.input}
                placeholder="搜索文章..."
                value={input}
                onChange={(e) => setInput(e.target.value)}
                aria-label="搜索文章"
                autoComplete="off"
              />
            </div>
            <button type="submit" className={styles.submit}>
              搜索
            </button>
          </form>
          {hasQuery && (
            <p className={styles.summary}>
              搜索结果：找到 <span className={styles.summaryCount}>{total}</span> 篇关于「
              <span className={styles.mark}>{q}</span>」的文章
            </p>
          )}
        </div>
      </section>

      <section className={styles.body} aria-label="搜索结果">
        <div className={styles.bodyInner}>
          <div className={styles.results}>
            {loading ? (
              <p className={styles.state}>搜索中…</p>
            ) : error ? (
              <p className={styles.stateError}>{error}</p>
            ) : !hasQuery ? (
              <p className={styles.state}>输入关键字开始搜索。</p>
            ) : results.length === 0 ? (
              <div className={styles.empty}>
                <div className={styles.emptyIcon} aria-hidden="true">
                  <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
                    <circle cx="11" cy="11" r="8" />
                    <path d="m21 21-4.3-4.3" />
                    <path d="M8 11h6" />
                  </svg>
                </div>
                <h3 className={styles.emptyTitle}>未找到相关文章</h3>
                <p className={styles.emptyDesc}>
                  没有匹配「<span className={styles.emptyTerm}>{q}</span>」的文章。试试其他关键词，或看看右侧的热门搜索。
                </p>
                {popularTerms.length > 0 && (
                  <div className={styles.emptySuggestions}>
                    {popularTerms.slice(0, 5).map((term) => (
                      <Link
                        key={term}
                        to={`/search?q=${encodeURIComponent(term)}`}
                        className={styles.asideCardLink}
                        style={{
                          display: 'inline-flex',
                          padding: '2px var(--space-2)',
                          background: 'var(--color-bg-muted)',
                          color: 'var(--color-text-secondary)',
                          fontSize: 'var(--text-xs)',
                          borderRadius: 'var(--radius-full)',
                        }}
                      >
                        {term}
                      </Link>
                    ))}
                  </div>
                )}
              </div>
            ) : (
              <>
                {results.map((post) => (
                  <article key={post.id} className={styles.result}>
                    <h3 className={styles.resultTitle}>
                      <Link
                        to={`/posts/${post.slug}`}
                        className={styles.resultTitleLink}
                        dangerouslySetInnerHTML={{ __html: post.title }}
                      />
                    </h3>
                    <p
                      className={styles.resultExcerpt}
                      dangerouslySetInnerHTML={{ __html: post.summary }}
                    />
                    <div className={styles.resultMeta}>
                      <time dateTime={post.published_at ?? undefined}>
                        {formatDate(post.published_at)}
                      </time>
                      <span className={styles.resultMetaSep} aria-hidden="true">
                        ·
                      </span>
                      <span className={styles.resultTags}>
                        {post.tags.map((tag) => (
                          <TagPill key={tag.slug} tag={tag} />
                        ))}
                      </span>
                      <span className={styles.resultMetaSep} aria-hidden="true">
                        ·
                      </span>
                      <span className={styles.resultSlug}>/posts/{post.slug}</span>
                    </div>
                  </article>
                ))}
                <p className={styles.summary} style={{ textAlign: 'center' }}>
                  第 {page} 页 / 共 {Math.max(1, Math.ceil(total / PAGE_SIZE))} 页
                </p>
              </>
            )}
          </div>

          <aside className={styles.aside} aria-label="热门搜索">
            {popularTerms.length > 0 && (
              <section className={styles.asideCard}>
                <h2 className={styles.asideCardTitle}>热门搜索</h2>
                <ul className={styles.asideCardList}>
                  {popularTerms.map((term) => (
                    <li key={term} className={styles.asideCardItem}>
                      <Link
                        to={`/search?q=${encodeURIComponent(term)}`}
                        className={styles.asideCardLink}
                      >
                        {term}
                      </Link>
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </aside>
        </div>
      </section>
    </main>
  )
}
