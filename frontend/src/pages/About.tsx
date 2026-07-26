// 关于 — 路由 /about，原型 about.html
// 头部 + 作者卡（name/role/social）+ 段落正文（来自 site_info）
// 调用 getSiteAbout() — 返回 AboutPage

import { useEffect, useState } from 'react'
import { getSiteAbout } from '../api/public'
import type { AboutPage } from '../types'
import styles from './About.module.css'

export default function About() {
  const [data, setData] = useState<AboutPage | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    getSiteAbout()
      .then((res) => {
        if (cancelled) return
        setData(res)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(err instanceof Error ? err.message : '加载关于页失败')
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

  if (error || !data) {
    return (
      <main>
        <p className={styles.stateError}>{error ?? '关于页内容不可用'}</p>
      </main>
    )
  }

  const { author } = data
  // 取 name 首字母作为头像占位
  const initial = author.name.charAt(0).toUpperCase()

  // 组装社交链接
  const socialItems: { label: string; href: string }[] = []
  if (author.social.github) {
    socialItems.push({ label: 'GitHub', href: `https://github.com/${author.social.github}` })
  }
  if (author.social.twitter) {
    socialItems.push({ label: 'Twitter', href: `https://twitter.com/${author.social.twitter}` })
  }
  if (author.social.email) {
    socialItems.push({ label: 'Email', href: `mailto:${author.social.email}` })
  }

  return (
    <main>
      <div className={styles.shell}>
        <header className={styles.header}>
          <h1 className={styles.headerTitle}>关于</h1>
          <p className={styles.headerSubtitle}>博主介绍、博客说明与联系方式。</p>
        </header>

        <section className={styles.authorCard} aria-label="博主信息">
          <div className={styles.avatar} aria-hidden="true">
            {initial}
          </div>
          <div className={styles.authorBody}>
            <h2 className={styles.authorName}>{author.name}</h2>
            {author.role && <p className={styles.authorRole}>{author.role}</p>}
            {socialItems.length > 0 && (
              <nav className={styles.authorSocial} aria-label="社交链接">
                {socialItems.map((item, idx) => (
                  <span key={item.label} style={{ display: 'inline-flex', gap: 'var(--space-2)' }}>
                    {idx > 0 && (
                      <span className={styles.authorSocialSep} aria-hidden="true">
                        ·
                      </span>
                    )}
                    <a
                      href={item.href}
                      className={styles.authorSocialLink}
                      rel="noopener noreferrer"
                      target="_blank"
                    >
                      {item.label}
                    </a>
                  </span>
                ))}
              </nav>
            )}
          </div>
        </section>

        <article>
          {data.sections.map((section, idx) => (
            <section key={idx} className={styles.proseSection}>
              <h2 className={styles.proseHeading}>{section.title}</h2>
              <p className={styles.proseText}>{section.text}</p>
            </section>
          ))}
        </article>
      </div>
    </main>
  )
}
