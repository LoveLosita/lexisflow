// 首页 — 路由 /，原型 home-with-sidebar.html
// Hero 区 + 文章列表 + 分页 + 侧边栏（热门搜索词 + 标签云）

import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import PostCard from '../components/PostCard'
import Pagination from '../components/Pagination'
import { getPosts, getPopularSearchTerms, getTagsCloud } from '../api/public'
import type { PostListItem, TagCloudItem } from '../types'
import styles from './Home.module.css'

const PAGE_SIZE = 10

export default function Home() {
  const [searchParams] = useSearchParams()
  const page = Math.max(1, Number(searchParams.get('page')) || 1)

  const [posts, setPosts] = useState<PostListItem[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [popularTerms, setPopularTerms] = useState<string[]>([])
  const [tags, setTags] = useState<TagCloudItem[]>([])

  // 文章列表随 page 变化
  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    getPosts({ page, page_size: PAGE_SIZE, sort: 'recent' })
      .then((res) => {
        if (cancelled) return
        setPosts(res.data)
        setTotal(res.pagination.total)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(err instanceof Error ? err.message : '加载文章失败')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [page])

  // 侧边栏数据只拉一次
  useEffect(() => {
    let cancelled = false
    Promise.all([getPopularSearchTerms(), getTagsCloud()])
      .then(([termsRes, tagsRes]) => {
        if (cancelled) return
        setPopularTerms(termsRes.data ?? [])
        setTags(tagsRes.data ?? [])
      })
      .catch(() => {
        // 侧边栏失败不阻塞主流程
      })
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <div className={styles.layout}>
      <div className={styles.main}>
        <section className={styles.hero}>
          <div className={styles.heroInner}>
            <h1 className={styles.heroTitle}>lexisflow</h1>
            <p className={styles.heroSubtitle}>where words flow.</p>
            <p className={styles.heroStats}>{total} posts · updated {new Date().toISOString().slice(0, 10)}</p>
          </div>
        </section>

        <section className={styles.postList}>
          <div className={styles.sectionDivider}>
            <h2 className={styles.sectionDividerTitle}>Latest</h2>
            <span className={styles.sectionDividerLine} aria-hidden="true" />
          </div>

          {loading ? (
            <p className={styles.state}>加载中…</p>
          ) : error ? (
            <p className={styles.stateError}>{error}</p>
          ) : posts.length === 0 ? (
            <p className={styles.state}>还没有文章发布。</p>
          ) : (
            <>
              {posts.map((post) => (
                <PostCard key={post.id} post={post} />
              ))}
              <Pagination page={page} page_size={PAGE_SIZE} total={total} />
            </>
          )}
        </section>
      </div>

      <aside className={styles.sidebar}>
        {popularTerms.length > 0 && (
          <section className={styles.sidebarCard}>
            <h3 className={styles.sidebarCardTitle}>热门搜索</h3>
            <ul className={styles.popularList}>
              {popularTerms.map((term) => (
                <li key={term} className={styles.popularItem}>
                  <Link to={`/search?q=${encodeURIComponent(term)}`} className={styles.popularLink}>
                    {term}
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        )}

        {tags.length > 0 && (
          <section className={styles.sidebarCard}>
            <h3 className={styles.sidebarCardTitle}>标签</h3>
            <div className={styles.tagCloud}>
              {tags.map((tag) => (
                <Link
                  key={tag.slug}
                  to={`/tags/${tag.slug}`}
                  className={styles.tagCloudLink}
                  style={{ fontSize: tagCloudFontSize(tag.size) }}
                >
                  {tag.name}
                </Link>
              ))}
            </div>
          </section>
        )}
      </aside>
    </div>
  )
}

// 标签云字号映射 — 对应原型 tag-cloud__link--xl/lg/md/sm/xs
function tagCloudFontSize(size: TagCloudItem['size']): string {
  switch (size) {
    case 'xl':
      return 'var(--text-3xl)'
    case 'lg':
      return 'var(--text-xl)'
    case 'md':
      return 'var(--text-lg)'
    case 'sm':
      return 'var(--text-base)'
    case 'xs':
    default:
      return 'var(--text-sm)'
  }
}
