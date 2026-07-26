// 站点底部 — spec §3.2 全局 Footer
// 顶部 1px border / 左侧版权 / 右侧社交链接 / 字号 text-sm / 颜色 text-muted

import { memo } from 'react'
import styles from './SiteFooter.module.css'

// React.memo：路由切换时 Outlet 重渲染，但 SiteFooter 无 props，memo 后不会重渲染。
function SiteFooterImpl() {
  const year = new Date().getFullYear()

  return (
    <footer className={styles.footer}>
      <div className={styles.inner}>
        <p className={styles.copyright}>© {year} losita.</p>
        <nav className={styles.social} aria-label="社交链接">
          <a
            href="https://github.com/losita"
            target="_blank"
            rel="noopener noreferrer"
            className={styles.link}
          >
            GitHub
          </a>
          <a
            href="https://twitter.com/losita"
            target="_blank"
            rel="noopener noreferrer"
            className={styles.link}
          >
            Twitter
          </a>
          <a href="mailto:hi@lexisflow.dev" className={styles.link}>
            Email
          </a>
        </nav>
      </div>
    </footer>
  )
}

const SiteFooter = memo(SiteFooterImpl)
export default SiteFooter
