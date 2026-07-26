// 404 — 路由 *（兜底），原型 404.html
// 居中大号 404 + 副文 + CTA（返回首页 / 搜索文章）+ 热门文章推荐（来自 getPosts popular）

import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { getPosts } from '../api/public'
import type { PostListItem } from '../types'
import styles from './NotFound.module.css'

const POPULAR_COUNT = 3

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

export default function NotFound() {
  const [popular, setPopular] = useState<PostListItem[]>([])

  // 拉取热门文章（失败静默 — 不影响 404 主体展示）
  useEffect(() => {
    let cancelled = false
    getPosts({ page: 1, page_size: POPULAR_COUNT, sort: 'popular' })
      .then((res) => {
        if (cancelled) return
        setPopular(res.data)
      })
      .catch(() => {
        // 静默失败
      })
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <main className={styles.main}>
      <div className={styles.inner}>
        <p className={styles.code} aria-hidden="true">
          404
        </p>
        <h1 className={styles.title}>页面未找到</h1>
        <p className={styles.desc}>你访问的页面不存在或已被移动</p>

        <div className={styles.actions}>
          <Link to="/" className={`${styles.btn} ${styles.btnPrimary}`}>
            返回首页
          </Link>
          <Link to="/search" className={`${styles.btn} ${styles.btnSecondary}`}>
            搜索文章
          </Link>
        </div>

        {popular.length > 0 && (
          <section className={styles.popular} aria-label="热门文章">
            <h2 className={styles.popularHeading}>热门文章</h2>
            <ul className={styles.popularList}>
              {popular.map((post) => (
                <li key={post.id} className={styles.popularItem}>
                  <Link to={`/posts/${post.slug}`} className={styles.popularLink}>
                    <span className={styles.popularTitle}>{post.title}</span>
                    <span className={styles.popularMeta}>
                      {formatDate(post.published_at)}
                      {post.tags.length > 0 && (
                        <>
                          <span className={styles.popularMetaSep} aria-hidden="true">
                            ·
                          </span>
                          {post.tags.map((t) => t.name).join(' · ')}
                        </>
                      )}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        )}
      </div>
    </main>
  )
}
