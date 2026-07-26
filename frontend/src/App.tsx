// 路由配置 — spec §页面路由总览
// 公开页（PublicLayout：SiteHeader + Outlet + SiteFooter）
// 登录页（独立，无 header/footer）
// 后台页（AdminGuard：无 token 跳 /login）
// 404 兜底

import { Navigate, Outlet, Route, Routes } from 'react-router-dom'
import SiteHeader from './components/SiteHeader'
import SiteFooter from './components/SiteFooter'
import RouteProgress from './components/RouteProgress'
import ScrollToTop from './components/ScrollToTop'
import AdminLayout from './components/AdminLayout'
import { getToken } from './api/client'
import Home from './pages/Home'
import PostDetail from './pages/PostDetail'
import Archive from './pages/Archive'
import Tags from './pages/Tags'
import TagDetail from './pages/TagDetail'
import Search from './pages/Search'
import About from './pages/About'
import NotFound from './pages/NotFound'
import Login from './pages/Login'
import AdminDashboard from './pages/AdminDashboard'
import AdminPosts from './pages/AdminPosts'
import AdminEditor from './pages/AdminEditor'
import AdminMedia from './pages/AdminMedia'

// 公开页布局：sticky header + 主内容 + footer，含 skip link（spec §9）
// main 设 min-height 确保内容少时 footer 仍贴底，避免路由切换时 footer 跳动
function PublicLayout() {
  return (
    <>
      <a href="#main-content" className="skip-link">
        跳到主内容
      </a>
      <SiteHeader />
      <main
        id="main-content"
        style={{
          flex: 1,
          minHeight: 'calc(100vh - var(--header-height, 64px))',
        }}
      >
        <Outlet />
      </main>
      <SiteFooter />
    </>
  )
}

// admin 路由守卫：未登录跳 /login
function AdminGuard() {
  const token = getToken()
  if (!token) {
    return <Navigate to="/login" replace />
  }
  return <Outlet />
}

export default function App() {
  return (
    <>
      {/* 路由切换进度条 + 滚动到顶部 */}
      <RouteProgress />
      <ScrollToTop />
      <Routes>
        {/* 公开页（带 header/footer） */}
        <Route element={<PublicLayout />}>
          <Route path="/" element={<Home />} />
          <Route path="/posts/:slug" element={<PostDetail />} />
          <Route path="/archive" element={<Archive />} />
          <Route path="/tags" element={<Tags />} />
          <Route path="/tags/:slug" element={<TagDetail />} />
          <Route path="/search" element={<Search />} />
          <Route path="/about" element={<About />} />
          {/* 404 兜底（也在公开布局下，保持 header/footer） */}
          <Route path="*" element={<NotFound />} />
        </Route>

        {/* 登录页（独立，无 header/footer） */}
        <Route path="/login" element={<Login />} />

        {/* 后台（JWT 鉴权） */}
        <Route path="/admin" element={<AdminGuard />}>
          <Route element={<AdminLayout />}>
            <Route index element={<AdminDashboard />} />
            <Route path="posts" element={<AdminPosts />} />
            <Route path="posts/new" element={<AdminEditor />} />
            <Route path="posts/:id/edit" element={<AdminEditor />} />
            <Route path="media" element={<AdminMedia />} />
          </Route>
        </Route>
      </Routes>
    </>
  )
}
