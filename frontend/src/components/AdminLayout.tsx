// 后台共享布局 — 原型 admin-*.html 共有的侧边栏 + 顶部 bar
// 包含：品牌 logo / 导航 / 用户信息 + 登出 / 面包屑 / 暗色切换
// 通过 <Outlet /> 渲染具体页面，避免 4 个页面重复侧边栏代码（DRY）

import type { ReactNode } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { clearToken } from '../api/client'
import ThemeToggle from './ThemeToggle'
import styles from './AdminLayout.module.css'

interface NavItem {
  to: string
  label: string
  icon: ReactNode
  end: boolean
}

const navItems: NavItem[] = [
  {
    to: '/admin',
    label: '仪表盘',
    end: true,
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <rect x="3" y="3" width="7" height="9" />
        <rect x="14" y="3" width="7" height="5" />
        <rect x="14" y="12" width="7" height="9" />
        <rect x="3" y="16" width="7" height="5" />
      </svg>
    ),
  },
  {
    to: '/admin/posts',
    label: '文章管理',
    end: false,
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M4 4h16v16H4z" />
        <path d="M8 8h8" />
        <path d="M8 12h8" />
        <path d="M8 16h5" />
      </svg>
    ),
  },
  {
    to: '/admin/media',
    label: '媒体库',
    end: false,
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <rect x="3" y="3" width="18" height="18" rx="2" />
        <circle cx="9" cy="9" r="2" />
        <path d="m21 15-3.5-3.5L7 22" />
      </svg>
    ),
  },
]

interface Crumb {
  label: string
  to?: string
}

// 根据当前路径推导面包屑，避免每个页面单独传入
function useBreadcrumbs(): Crumb[] {
  const { pathname } = useLocation()
  const crumbs: Crumb[] = [{ label: '管理后台', to: '/admin' }]

  if (pathname === '/admin') {
    crumbs.push({ label: '仪表盘' })
    return crumbs
  }
  if (pathname === '/admin/posts') {
    crumbs.push({ label: '文章管理', to: '/admin/posts' })
    return crumbs
  }
  if (pathname === '/admin/posts/new') {
    crumbs.push({ label: '文章管理', to: '/admin/posts' })
    crumbs.push({ label: '新建' })
    return crumbs
  }
  const editMatch = /^\/admin\/posts\/(\d+)\/edit$/.exec(pathname)
  if (editMatch) {
    crumbs.push({ label: '文章管理', to: '/admin/posts' })
    crumbs.push({ label: '编辑' })
    return crumbs
  }
  if (pathname === '/admin/media') {
    crumbs.push({ label: '媒体库', to: '/admin/media' })
    return crumbs
  }
  return crumbs
}

export default function AdminLayout() {
  const navigate = useNavigate()
  const crumbs = useBreadcrumbs()

  const handleLogout = () => {
    clearToken()
    navigate('/login', { replace: true })
  }

  return (
    <div className={styles.shell}>
      <aside className={styles.sidebar} aria-label="管理后台导航">
        <div className={styles.brand}>
          <NavLink to="/admin" className={styles.logo}>
            lexisflow
          </NavLink>
          <span className={styles.brandSub}>管理后台</span>
        </div>

        <nav className={styles.nav} aria-label="主导航">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) =>
                isActive ? `${styles.navItem} ${styles.navItemActive}` : styles.navItem
              }
            >
              {item.icon}
              <span>{item.label}</span>
            </NavLink>
          ))}
        </nav>

        <div className={styles.footer}>
          <div className={styles.user}>
            <div className={styles.avatar} aria-hidden="true">
              L
            </div>
            <div className={styles.userMeta}>
              <span className={styles.userName}>losita</span>
              <button type="button" className={styles.logout} onClick={handleLogout}>
                退出登录
              </button>
            </div>
          </div>
        </div>
      </aside>

      <div className={styles.main}>
        <header className={styles.topbar}>
          <nav className={styles.breadcrumb} aria-label="面包屑">
            {crumbs.map((crumb, idx) => {
              const isLast = idx === crumbs.length - 1
              return (
                <span key={idx} className={styles.crumbGroup}>
                  {idx > 0 && (
                    <span className={styles.crumbSep} aria-hidden="true">
                      /
                    </span>
                  )}
                  {crumb.to && !isLast ? (
                    <NavLink to={crumb.to} className={styles.crumbLink}>
                      {crumb.label}
                    </NavLink>
                  ) : (
                    <span
                      className={
                        isLast ? `${styles.crumbItem} ${styles.crumbCurrent}` : styles.crumbItem
                      }
                    >
                      {crumb.label}
                    </span>
                  )}
                </span>
              )
            })}
          </nav>
          <div className={styles.topActions}>
            <ThemeToggle />
            <div className={styles.topAvatar} aria-hidden="true">
              L
            </div>
          </div>
        </header>

        <main id="main-content" className={styles.content}>
          <Outlet />
        </main>
      </div>
    </div>
  )
}
