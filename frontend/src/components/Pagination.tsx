// 分页组件 — spec §4.5 单链接式（Newer ← / → Older），不用页码按钮组
// 字段：page, page_size, total
// 通过 useSearchParams 构建 ?page=N 链接，保持其他查询参数（如 ?q=...&tag=...）

import { Link, useSearchParams } from 'react-router-dom'
import styles from './Pagination.module.css'

interface PaginationProps {
  page: number
  page_size: number
  total: number
}

export default function Pagination({ page, page_size, total }: PaginationProps) {
  const [searchParams] = useSearchParams()
  const totalPages = Math.max(1, Math.ceil(total / page_size))
  const hasPrev = page > 1
  const hasNext = page < totalPages

  if (!hasPrev && !hasNext) return null

  const buildUrl = (targetPage: number): string => {
    const params = new URLSearchParams(searchParams)
    params.set('page', String(targetPage))
    return `?${params.toString()}`
  }

  return (
    <nav className={styles.nav} aria-label="分页导航">
      {hasPrev ? (
        <Link to={buildUrl(page - 1)} className={styles.link}>
          ← Newer posts
        </Link>
      ) : (
        <span className={styles.placeholder} aria-hidden="true" />
      )}
      {hasNext ? (
        <Link to={buildUrl(page + 1)} className={styles.link}>
          Older posts →
        </Link>
      ) : (
        <span className={styles.placeholder} aria-hidden="true" />
      )}
    </nav>
  )
}
