// 站点头部 — spec §3.1 全局 Header
// sticky 顶部 + 背景模糊 + 半透明 + 底部 1px border
// 内容：左侧 logo「lexisflow」/ 右侧导航 + 暗色切换按钮

import { memo } from 'react'
import { Link, NavLink } from 'react-router-dom'
import ThemeToggle from './ThemeToggle'
import styles from './SiteHeader.module.css'

const navItems = [
  { to: '/', label: 'Home', end: true },
  { to: '/archive', label: 'Archive', end: false },
  { to: '/tags', label: 'Tags', end: false },
  { to: '/about', label: 'About', end: false },
] as const

// React.memo：路由切换时 Outlet 重渲染，但 SiteHeader 无 props，memo 后不会重渲染。
// NavLink 的 active 态由 react-router 内部 context 驱动，不受影响。
function SiteHeaderImpl() {
  return (
    <header className={styles.header}>
      <div className={styles.inner}>
        <Link to="/" className={styles.logo} aria-label="lexisflow 首页">
          lexisflow
        </Link>
        <nav className={styles.nav} aria-label="主导航">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) =>
                isActive ? `${styles.navLink} ${styles.active}` : styles.navLink
              }
            >
              {item.label}
            </NavLink>
          ))}
        </nav>
        <ThemeToggle />
      </div>
    </header>
  )
}

const SiteHeader = memo(SiteHeaderImpl)
export default SiteHeader
