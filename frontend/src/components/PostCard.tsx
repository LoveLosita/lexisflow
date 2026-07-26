// 文章卡片 — spec §4.3 PostCard
// 无背景无 border 纯文字布局 / 标题 h2 text-2xl / 摘要 text-sm 2 行截断 / 元信息 text-xs
// 字段：title, slug, summary, published_at, read_time, tags

import { Link } from 'react-router-dom'
import type { PostListItem } from '../types'
import TagPill from './TagPill'
import styles from './PostCard.module.css'

interface PostCardProps {
  post: PostListItem
}

function formatDate(iso: string | null): string {
  if (!iso) return '未发布'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  })
}

export default function PostCard({ post }: PostCardProps) {
  return (
    <article className={styles.card}>
      <h2 className={styles.title}>
        <Link to={`/posts/${post.slug}`} className={styles.titleLink}>
          {post.title}
        </Link>
      </h2>
      <p className={styles.summary}>{post.summary}</p>
      <div className={styles.meta}>
        <time>{formatDate(post.published_at)}</time>
        <span className={styles.dot}>·</span>
        <span>{post.read_time} min read</span>
        {post.tags.length > 0 && (
          <>
            <span className={styles.dot}>·</span>
            <span className={styles.tags}>
              {post.tags.map((tag) => (
                <TagPill key={tag.slug} tag={tag} />
              ))}
            </span>
          </>
        )}
      </div>
    </article>
  )
}
