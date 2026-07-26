// 路由切换进度条 — 顶部 2px 进度条，模拟 PJAX 体验
//
// 原理：监听 useLocation.pathname 变化，每次变化时 mount 一个带 CSS animation 的 bar。
// 用 key={pathname} 强制 remount 触发 animation 重新播放。
// 400ms 内完成 0% → 80% → 100% → 淡出，视觉上像"页面正在加载"。
//
// 不引入 nprogress（KISS）：路由切换是同步的，进度条纯视觉反馈，CSS animation 足够。

import { useEffect, useState } from 'react'
import { useLocation } from 'react-router-dom'
import styles from './RouteProgress.module.css'

export default function RouteProgress() {
  const location = useLocation()
  const [active, setActive] = useState(false)

  useEffect(() => {
    setActive(true)
    // animation 400ms，留 100ms 缓冲后卸载
    const timer = setTimeout(() => setActive(false), 500)
    return () => clearTimeout(timer)
  }, [location.pathname])

  if (!active) return null

  return (
    <div className={styles.container} aria-hidden="true">
      {/* key=pathname 强制 remount，触发 CSS animation 重新播放 */}
      <div className={styles.bar} key={location.pathname} />
    </div>
  )
}
