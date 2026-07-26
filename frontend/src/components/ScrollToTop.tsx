// 路由切换时滚到顶部
//
// 挂在 BrowserRouter 内部，监听 useLocation.pathname 变化。
// 简化策略：所有路由切换都滚到顶部（KISS）。
// 若后续要求保留浏览器 back/forward 的滚动位置，再在此处判断 navigationType === 'POP'。

import { useEffect } from 'react'
import { useLocation } from 'react-router-dom'

export default function ScrollToTop() {
  const { pathname } = useLocation()

  useEffect(() => {
    window.scrollTo(0, 0)
  }, [pathname])

  return null
}
