// 文章详情 — 路由 /posts/:slug，原型 post-detail-enhanced.html
// 标题/元信息 + 正文（dangerouslySetInnerHTML）+ TOC + 标签 + 作者卡 + 相关文章
// 代码块用 CodeBlock 组件渲染（扫描 <pre><code> 替换为 React 实例）

import { useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { createRoot } from 'react-dom/client'
import CodeBlock from '../components/CodeBlock'
import TagPill from '../components/TagPill'
import { getPostBySlug, getRelatedPosts } from '../api/public'
import type { PostDetail as PostDetailType, PostListItem } from '../types'
import styles from './PostDetail.module.css'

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

export default function PostDetail() {
  const { slug } = useParams<{ slug: string }>()
  const [post, setPost] = useState<PostDetailType | null>(null)
  const [related, setRelated] = useState<PostListItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const proseBodyRef = useRef<HTMLDivElement>(null)
  const progressBarRef = useRef<HTMLDivElement>(null)
  const backToTopRef = useRef<HTMLButtonElement>(null)

  // 拉取文章 + 相关文章
  useEffect(() => {
    if (!slug) return
    let cancelled = false
    setLoading(true)
    setError(null)
    setPost(null)
    setRelated([])
    Promise.all([getPostBySlug(slug), getRelatedPosts(slug, 5)])
      .then(([p, r]) => {
        if (cancelled) return
        setPost(p)
        setRelated((r.data ?? []).slice(0, 3))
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
  }, [slug])

  // 扫描 <pre><code> 替换为 CodeBlock 组件
  useEffect(() => {
    const root = proseBodyRef.current
    if (!root || !post) return
    const roots: Array<() => void> = []
    const pres = Array.from(root.querySelectorAll('pre'))
    pres.forEach((pre) => {
      const code = pre.querySelector('code')
      if (!code) return
      const text = code.textContent ?? ''
      const langClass = Array.from(code.classList).find((c) => c.startsWith('language-'))
      const language = langClass ? langClass.replace('language-', '') : 'plaintext'
      const wrapper = document.createElement('div')
      pre.replaceWith(wrapper)
      const r = createRoot(wrapper)
      r.render(<CodeBlock code={text} language={language} />)
      roots.push(() => r.unmount())
    })
    return () => {
      roots.forEach((unmount) => unmount())
    }
  }, [post])

  // 阅读进度条 + 回到顶部按钮
  useEffect(() => {
    const onScroll = () => {
      const sh = document.documentElement.scrollHeight - document.documentElement.clientHeight
      const ratio = sh > 0 ? document.documentElement.scrollTop / sh : 0
      if (progressBarRef.current) {
        progressBarRef.current.style.width = `${Math.min(1, Math.max(0, ratio)) * 100}%`
      }
      if (backToTopRef.current) {
        if (document.documentElement.scrollTop > 500) {
          backToTopRef.current.classList.add(styles.backToTopVisible)
        } else {
          backToTopRef.current.classList.remove(styles.backToTopVisible)
        }
      }
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    onScroll()
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  // TOC 高亮（IntersectionObserver）+ 点击平滑滚动
  useEffect(() => {
    if (!post || post.toc.length === 0) return
    const links = Array.from(document.querySelectorAll<HTMLAnchorElement>('[data-toc-link]'))
    if (links.length === 0) return
    const linkMap = new Map<string, HTMLAnchorElement>()
    links.forEach((l) => {
      const id = l.getAttribute('href')
      if (id && id.startsWith('#')) linkMap.set(id.slice(1), l)
    })
    const sections = post.toc
      .map((t) => document.getElementById(t.id))
      .filter((s): s is HTMLElement => Boolean(s))
    if (sections.length === 0 || !('IntersectionObserver' in window)) return

    let activeId: string | null = null
    const setActive = (id: string | null) => {
      if (activeId === id) return
      activeId = id
      links.forEach((l) => l.classList.remove(styles.tocLinkActive))
      if (id && linkMap.get(id)) linkMap.get(id)!.classList.add(styles.tocLinkActive)
    }
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
        if (visible.length) setActive(visible[0].target.id)
      },
      { rootMargin: '-80px 0px -70% 0px', threshold: [0, 1] },
    )
    sections.forEach((s) => observer.observe(s))
    if (sections[0]) setActive(sections[0].id)

    // 点击 TOC 链接：拦截默认跳转，改用平滑滚动
    // 偏移量 80px 用于避开固定 header（与 IntersectionObserver 的 rootMargin 一致）
    const onClick = (e: MouseEvent) => {
      const a = e.currentTarget as HTMLAnchorElement
      const href = a.getAttribute('href') || ''
      if (!href.startsWith('#')) return
      const target = document.getElementById(href.slice(1))
      if (!target) return
      e.preventDefault()
      const top = target.getBoundingClientRect().top + window.scrollY - 80
      window.scrollTo({ top, behavior: 'smooth' })
      // 同步 URL hash，便于分享和浏览器历史
      history.replaceState(null, '', href)
    }
    links.forEach((l) => l.addEventListener('click', onClick))

    return () => {
      observer.disconnect()
      links.forEach((l) => l.removeEventListener('click', onClick))
    }
  }, [post])

  if (loading) {
    return (
      <main className={styles.loading}>
        <p>加载中…</p>
      </main>
    )
  }

  if (error || !post) {
    return (
      <main className={styles.loading}>
        <p className={styles.errorText}>{error ?? '文章不存在'}</p>
        <Link to="/" className={styles.backLink}>
          ← 返回首页
        </Link>
      </main>
    )
  }

  const authorInitial = post.author.name.charAt(0).toUpperCase()

  return (
    <>
      <div className={styles.progress} aria-hidden="true">
        <div className={styles.progressBar} ref={progressBarRef} />
      </div>

      <article>
        <header className={styles.articleHeader}>
          <div className={styles.articleHeaderInner}>
            <Link to="/" className={styles.breadcrumb}>
              Blog
            </Link>
            <h1 className={styles.articleTitle}>{post.title}</h1>
            <div className={styles.articleMeta}>
              <span className={styles.avatar} aria-hidden="true">
                {authorInitial}
              </span>
              <span className={styles.metaAuthor}>{post.author.name}</span>
              <span className={styles.metaSep} aria-hidden="true">·</span>
              <time className={styles.metaDate}>{formatDate(post.published_at)}</time>
              <span className={styles.metaSep} aria-hidden="true">·</span>
              <span className={styles.metaRead}>{post.read_time} min read</span>
            </div>
          </div>
        </header>

        <div className={styles.proseWithToc}>
          <div className={styles.proseSpacer} aria-hidden="true" />
          <div className={styles.proseBody} ref={proseBodyRef} dangerouslySetInnerHTML={{ __html: post.content_html }} />
          {post.toc.length > 0 && (
            <aside className={styles.toc} aria-label="文章目录">
              <div className={styles.tocInner}>
                <p className={styles.tocTitle}>目录</p>
                <nav className={styles.tocNav}>
                  {post.toc.map((item) => (
                    <a
                      key={item.id}
                      href={`#${item.id}`}
                      data-toc-link
                      className={`${styles.tocLink} ${item.level === 3 ? styles.tocH3 : ''}`}
                    >
                      {item.text}
                    </a>
                  ))}
                </nav>
              </div>
            </aside>
          )}
        </div>

        <footer className={styles.articleFooter}>
          <div className={styles.articleFooterInner}>
            {post.tags.length > 0 && (
              <div className={styles.tagList}>
                {post.tags.map((tag) => (
                  <TagPill key={tag.slug} tag={tag} />
                ))}
              </div>
            )}
            <hr className={styles.divider} />

            <section className={styles.authorCard} aria-label="作者信息">
              <div className={styles.authorAvatar} aria-hidden="true">
                {authorInitial}
              </div>
              <div className={styles.authorInfo}>
                <div className={styles.authorNameRow}>
                  <span className={styles.authorName}>{post.author.name}</span>
                  {post.author.role && <span className={styles.authorRole}>{post.author.role}</span>}
                </div>
                {post.author.bio.length > 0 && (
                  <p className={styles.authorBio}>{post.author.bio.join(' ')}</p>
                )}
              </div>
            </section>

            {related.length > 0 && (
              <section className={styles.relatedPosts} aria-label="相关文章">
                <h2 className={styles.relatedTitle}>相关文章</h2>
                <div className={styles.relatedGrid}>
                  {related.map((r) => (
                    <Link key={r.id} to={`/posts/${r.slug}`} className={styles.relatedCard}>
                      <span className={styles.relatedCardTitle}>{r.title}</span>
                      <time className={styles.relatedCardDate}>{formatDate(r.published_at)}</time>
                    </Link>
                  ))}
                </div>
              </section>
            )}
          </div>
        </footer>
      </article>

      <button
        type="button"
        ref={backToTopRef}
        className={styles.backToTop}
        aria-label="回到顶部"
        onClick={() => window.scrollTo({ top: 0, behavior: 'smooth' })}
      >
        ↑
      </button>
    </>
  )
}
