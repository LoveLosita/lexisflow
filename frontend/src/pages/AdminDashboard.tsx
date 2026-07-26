// 后台仪表盘 — 路由 /admin，原型 admin-dashboard.html
// 统计卡片（4 个，含趋势）+ 最近文章表 + 快捷操作

import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { getAdminPosts, getAdminStatsOverview } from '../api/admin'
import type {
  AdminPostListItem,
  StatsOverview,
  Trend,
  TrendDirection,
} from '../types'
import styles from './AdminDashboard.module.css'

interface StatCardConfig {
  key: 'total' | 'published' | 'draft' | 'this_month'
  label: string
  icon: 'file' | 'check' | 'pencil' | 'calendar'
}

const statCards: StatCardConfig[] = [
  { key: 'total', label: '文章总数', icon: 'file' },
  { key: 'published', label: '已发布', icon: 'check' },
  { key: 'draft', label: '草稿', icon: 'pencil' },
  { key: 'this_month', label: '本月新增', icon: 'calendar' },
]

function StatIcon({ name }: { name: StatCardConfig['icon'] }) {
  const common = {
    width: 18,
    height: 18,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.6,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true,
  }
  switch (name) {
    case 'file':
      return (
        <svg {...common}>
          <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
          <polyline points="14 2 14 8 20 8" />
        </svg>
      )
    case 'check':
      return (
        <svg {...common}>
          <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14" />
          <polyline points="22 4 12 14.01 9 11.01" />
        </svg>
      )
    case 'pencil':
      return (
        <svg {...common}>
          <path d="M12 20h9" />
          <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4Z" />
        </svg>
      )
    case 'calendar':
      return (
        <svg {...common}>
          <rect x="3" y="4" width="18" height="18" rx="2" />
          <line x1="16" y1="2" x2="16" y2="6" />
          <line x1="8" y1="2" x2="8" y2="6" />
          <line x1="3" y1="10" x2="21" y2="10" />
        </svg>
      )
  }
}

function TrendView({ trend }: { trend: Trend }) {
  const dir: TrendDirection = trend.direction
  if (dir === 'flat') {
    return (
      <div className={`${styles.trend} ${styles.trendFlat}`}>
        <span>—</span>
        <span className={styles.trendNote}>持平</span>
      </div>
    )
  }
  const isUp = dir === 'up'
  const arrow = isUp ? '↑' : '↓'
  return (
    <div className={`${styles.trend} ${isUp ? styles.trendUp : styles.trendDown}`}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        {isUp ? (
          <polyline points="23 6 13.5 15.5 8.5 10.5 1 18" />
        ) : (
          <polyline points="23 18 13.5 8.5 8.5 13.5 1 6" />
        )}
        {isUp ? <polyline points="17 6 23 6 23 12" /> : <polyline points="17 18 23 18 23 12" />}
      </svg>
      <span>
        {arrow}
        {trend.percent}%
      </span>
      <span className={styles.trendNote}>较上月</span>
    </div>
  )
}

function formatDate(iso: string): string {
  // 只取 YYYY-MM-DD 部分，避免不同时区解析歧义
  return iso.slice(0, 10)
}

function greeting(): string {
  const h = new Date().getHours()
  if (h < 12) return '早上好'
  if (h < 18) return '下午好'
  return '晚上好'
}

export default function AdminDashboard() {
  const [stats, setStats] = useState<StatsOverview | null>(null)
  const [recent, setRecent] = useState<AdminPostListItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    async function run() {
      setLoading(true)
      setError(null)
      try {
        const [s, p] = await Promise.all([
          getAdminStatsOverview(),
          getAdminPosts({ page: 1, page_size: 5 }),
        ])
        if (cancelled) return
        setStats(s)
        setRecent(p.data)
      } catch (err) {
        if (cancelled) return
        const msg = err instanceof Error ? err.message : '加载失败'
        setError(msg)
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    run()
    return () => {
      cancelled = true
    }
  }, [])

  if (loading) {
    return (
      <div className={styles.state}>
        <p className={styles.stateText}>加载中…</p>
      </div>
    )
  }

  if (error) {
    return (
      <div className={styles.state}>
        <p className={styles.stateError}>{error}</p>
        <button type="button" className={styles.retryBtn} onClick={() => window.location.reload()}>
          重试
        </button>
      </div>
    )
  }

  return (
    <>
      <div className={styles.pageHead}>
        <h1 className={styles.title}>仪表盘</h1>
        <p className={styles.subtitle}>{greeting()}，losita</p>
      </div>

      {stats && (
        <section className={styles.statGrid} aria-label="数据概览">
          {statCards.map((card) => {
            const value =
              card.key === 'total'
                ? stats.total_posts
                : card.key === 'published'
                  ? stats.published_posts
                  : card.key === 'draft'
                    ? stats.draft_posts
                    : stats.this_month_new
            const trend = stats.trends[card.key]
            return (
              <article key={card.key} className={styles.statCard}>
                <div className={styles.statHead}>
                  <span className={styles.statLabel}>{card.label}</span>
                  <span className={styles.statIcon}>
                    <StatIcon name={card.icon} />
                  </span>
                </div>
                <div className={styles.statValue}>{value}</div>
                {trend && <TrendView trend={trend} />}
              </article>
            )
          })}
        </section>
      )}

      <section className={styles.bodyGrid}>
        <div className={styles.panel}>
          <div className={styles.panelHead}>
            <h2 className={styles.panelTitle}>最近文章</h2>
            <Link to="/admin/posts" className={styles.panelLink}>
              查看全部
            </Link>
          </div>
          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th scope="col">标题</th>
                  <th scope="col">状态</th>
                  <th scope="col">发布时间</th>
                  <th scope="col" className={styles.colActions}>
                    操作
                  </th>
                </tr>
              </thead>
              <tbody>
                {recent.length === 0 && (
                  <tr>
                    <td colSpan={4} className={styles.emptyCell}>
                      暂无文章
                    </td>
                  </tr>
                )}
                {recent.map((post) => (
                  <tr key={post.id}>
                    <td>
                      <Link to={`/admin/posts/${post.id}/edit`} className={styles.titleLink}>
                        {post.title}
                      </Link>
                    </td>
                    <td>
                      <span
                        className={`${styles.pill} ${
                          post.status === 'published' ? styles.pillPublished : styles.pillDraft
                        }`}
                      >
                        {post.status === 'published' ? '已发布' : '草稿'}
                      </span>
                    </td>
                    <td>
                      <time dateTime={post.published_at ?? post.updated_at}>
                        {post.published_at ? formatDate(post.published_at) : formatDate(post.updated_at)}
                      </time>
                    </td>
                    <td className={styles.colActions}>
                      <Link
                        to={`/admin/posts/${post.id}/edit`}
                        className={styles.iconBtn}
                        aria-label="编辑"
                      >
                        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                          <path d="M12 20h9" />
                          <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4Z" />
                        </svg>
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        <aside className={`${styles.panel} ${styles.panelActions}`} aria-label="快捷操作">
          <div className={styles.panelHead}>
            <h2 className={styles.panelTitle}>快捷操作</h2>
          </div>
          <div className={styles.quickActions}>
            <Link to="/admin/posts/new" className={`${styles.btn} ${styles.btnPrimary}`}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M12 20h9" />
                <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4Z" />
              </svg>
              <span>写新文章</span>
            </Link>
            <Link to="/admin/media" className={`${styles.btn} ${styles.btnSecondary}`}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <rect x="3" y="3" width="18" height="18" rx="2" />
                <circle cx="9" cy="9" r="2" />
                <path d="m21 15-3.5-3.5L7 22" />
              </svg>
              <span>管理媒体</span>
            </Link>
          </div>
        </aside>
      </section>
    </>
  )
}
