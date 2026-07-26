// 标签云 — 路由 /tags，原型 tags.html
// 标签云区域（按 size 分级字号）+ 热门标签卡（前 4 个标签各取 3 篇文章）

import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { getTagsCloud, getPostsByTag } from '../api/public'
import type { PostListItem, TagCloudItem, TagSize } from '../types'
import styles from './Tags.module.css'

// 热门标签卡数量
const HOT_TAG_COUNT = 4
const POSTS_PER_TAG = 3

interface TagBlock {
  tag: TagCloudItem
  posts: PostListItem[]
}

// 标签云字号映射 — 对应原型 tag-cloud__link--xl/lg/md/sm/xs
function tagCloudClass(size: TagSize): string {
  switch (size) {
    case 'xl':
      return styles.tagCloudLinkXl
    case 'lg':
      return styles.tagCloudLinkLg
    case 'md':
      return styles.tagCloudLinkMd
    case 'sm':
      return styles.tagCloudLinkSm
    case 'xs':
    default:
      return styles.tagCloudLinkXs
  }
}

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

export default function Tags() {
  const [tags, setTags] = useState<TagCloudItem[]>([])
  const [blocks, setBlocks] = useState<TagBlock[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  // 拉取标签云
  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    getTagsCloud()
      .then((res) => {
        if (cancelled) return
        const list = res.data ?? []
        setTags(list)
        // 选 count 最多的前 N 个标签，并行请求每个标签下文章
        const hot = [...list].sort((a, b) => b.count - a.count).slice(0, HOT_TAG_COUNT)
        return Promise.all(
          hot.map((tag) =>
            getPostsByTag(tag.slug, { page: 1, page_size: POSTS_PER_TAG })
              .then((r) => ({ tag, posts: r.data ?? [] }))
              .catch(() => ({ tag, posts: [] as PostListItem[] })),
          ),
        ).then((bs) => {
          if (cancelled) return
          setBlocks(bs)
        })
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
  }, [])

  if (loading) {
    return (
      <main>
        <p className={styles.state}>加载中…</p>
      </main>
    )
  }

  if (error) {
    return (
      <main>
        <p className={styles.stateError}>{error}</p>
      </main>
    )
  }

  return (
    <main>
      <section className={styles.pageHead}>
        <h1 className={styles.pageTitle}>标签</h1>
        <p className={styles.pageSubtitle}>按主题浏览文章</p>
      </section>

      {tags.length === 0 ? (
        <p className={styles.state}>还没有标签。</p>
      ) : (
        <>
          <section className={styles.tagCloud} aria-labelledby="tag-cloud-title">
            <div className={styles.tagCloudInner}>
              <h2 id="tag-cloud-title" className={styles.sectionTitle}>
                全部标签
              </h2>
              <p className={styles.sectionHint}>字号越大，文章越多。点击标签查看相关文章。</p>
              <ul className={styles.tagCloudList}>
                {tags.map((tag) => (
                  <li key={tag.slug}>
                    <Link
                      to={`/tags/${tag.slug}`}
                      className={`${styles.tagCloudLink} ${tagCloudClass(tag.size)}`}
                    >
                      <span className={styles.tagCloudName}>{tag.name}</span>
                      <span className={styles.tagCloudCount}>({tag.count})</span>
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          </section>

          {blocks.length > 0 && (
            <section className={styles.hotTags} aria-labelledby="hot-tags-title">
              <h2 id="hot-tags-title" className={styles.sectionTitle}>
                热门标签
              </h2>
              <p className={styles.sectionHint}>每个标签下最近的 {POSTS_PER_TAG} 篇文章。</p>
              <div className={styles.hotTagsGrid}>
                {blocks.map((block) => (
                  <article key={block.tag.slug} className={styles.tagBlock}>
                    <header className={styles.tagBlockHead}>
                      <h3 className={styles.tagBlockName}>
                        <Link to={`/tags/${block.tag.slug}`} className={styles.tagBlockNameLink}>
                          {block.tag.name}
                        </Link>
                      </h3>
                      <span className={styles.tagBlockCount}>{block.tag.count} 篇文章</span>
                    </header>
                    {block.posts.length === 0 ? (
                      <p className={styles.tagPostExcerpt}>暂无文章</p>
                    ) : (
                      <ul className={styles.tagBlockList}>
                        {block.posts.map((post) => (
                          <li key={post.id}>
                            <h4 className={styles.tagPostTitle}>
                              <Link to={`/posts/${post.slug}`} className={styles.tagPostTitleLink}>
                                {post.title}
                              </Link>
                            </h4>
                            <p className={styles.tagPostExcerpt}>{post.summary}</p>
                            <time className={styles.tagPostDate} dateTime={post.published_at ?? undefined}>
                              {formatDate(post.published_at)}
                            </time>
                          </li>
                        ))}
                      </ul>
                    )}
                  </article>
                ))}
              </div>
            </section>
          )}
        </>
      )}
    </main>
  )
}
