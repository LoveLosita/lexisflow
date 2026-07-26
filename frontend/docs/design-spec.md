# lexisflow 前端设计 Spec v1

> 本文件是前端主基调设计规范，作为 design skill 的 brief 输入。所有数值与 token 均为硬约束，不得在原型中自行偏离。

---

## 0. 项目背景（给 design skill 的上下文）

- **产品**：lexisflow，一个用 Go + React 写的现代博客引擎
- **作者**：losita（个人技术博客）
- **域名**：blog.losita.cn
- **定位**：技术博客 + AI 能力植入试验田
- **受众**：中文开发者，对工程审美有要求
- **参考方向**：Vercel Blog（<https://vercel.com/blog>）的设计语言——工程感极简、纯灰阶、单栏长文
- **技术栈**：Vite + React 19 + TypeScript（不切栈）
- **部署**：香港服务器（动态 API + index.html） + 国内 CDN（JS/CSS/图片等静态资源）
- **主基调**：工程感极简

---

## 1. 设计原则（8 条硬约束）

1. **纯灰阶配色为主**，必要时引入极少量色相（如链接 active 态、错误态）做强调。禁止使用饱和度高的品牌色大面积铺底
2. **单一无衬线字体族**：Geist Sans（正文+标题）+ Geist Mono（代码），不混搭 serif/sans
3. **8px 节奏栅格**：所有间距、字号、尺寸必须是 4 或 8 的倍数（4/8/12/16/24/32/48/64/96）
4. **内容容器最大宽度 720px**（文章页）/ 1080px（列表页），单栏长文，不加侧边栏
5. **代码块**：浅灰背景 `#FAFAFA` + 1px 边框 `#EBEBEB` + 6px 圆角 + **隐藏行号** + Prism 语法高亮
6. **链接默认无下划线**，hover 显示下划线，focus 蓝色描边
7. **暗色模式作为一等公民**，CSS 变量层就预留（不靠 media query 切整套）
8. **过渡时长统一 150ms**，ease 函数统一 `cubic-bezier(0.4, 0, 0.2, 1)`

---

## 2. Design Tokens

### 2.1 颜色 — Light Mode

| Token | 值 | 用途 |
|------|----|------|
| `--color-bg` | `#FFFFFF` | 页面背景 |
| `--color-bg-subtle` | `#FAFAFA` | 代码块背景、卡片背景 |
| `--color-bg-muted` | `#F5F5F5` | hover 态、选中态背景 |
| `--color-border` | `#EBEBEB` | 主边框色 |
| `--color-border-strong` | `#D4D4D4` | 强调边框（如 focus 描边外层） |
| `--color-text` | `#0D0D0D` | 主文字色 |
| `--color-text-secondary` | `#3C3C43` | 次要文字（作者、日期、摘要） |
| `--color-text-muted` | `#737373` | 辅助文字（标签、面包屑） |
| `--color-link` | `#171717` | 链接默认色（与主文字同） |
| `--color-link-hover` | `#000000` | 链接 hover（纯黑加粗） |
| `--color-accent` | `#2563EB` | 强调色（focus 描边、active 链接、CTA 按钮） |
| `--color-code-text` | `#171717` | 代码块文字 |
| `--color-code-keyword` | `#7C3AED` | 关键字 |
| `--color-code-string` | `#16A34A` | 字符串 |
| `--color-code-comment` | `#737373` | 注释 |
| `--color-code-function` | `#2563EB` | 函数名 |
| `--color-code-number` | `#DC2626` | 数字 |

### 2.2 颜色 — Dark Mode

| Token | 值 | 用途 |
|------|----|------|
| `--color-bg` | `#0A0A0A` | 页面背景 |
| `--color-bg-subtle` | `#141414` | 代码块背景 |
| `--color-bg-muted` | `#1F1F1F` | hover 态 |
| `--color-border` | `#262626` | 主边框 |
| `--color-border-strong` | `#404040` | 强调边框 |
| `--color-text` | `#FAFAFA` | 主文字 |
| `--color-text-secondary` | `#A3A3A3` | 次要文字 |
| `--color-text-muted` | `#737373` | 辅助文字 |
| `--color-link` | `#FAFAFA` | 链接默认 |
| `--color-link-hover` | `#FFFFFF` | 链接 hover |
| `--color-accent` | `#3B82F6` | 强调色 |
| `--color-code-text` | `#E5E5E5` | 代码块文字 |
| `--color-code-keyword` | `#A78BFA` | 关键字 |
| `--color-code-string` | `#4ADE80` | 字符串 |
| `--color-code-comment` | `#737373` | 注释 |
| `--color-code-function` | `#60A5FA` | 函数名 |
| `--color-code-number` | `#F87171` | 数字 |

### 2.3 字体

```css
--font-sans: 'Geist Sans', 'Inter', -apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif;
--font-mono: 'Geist Mono', 'JetBrains Mono', 'Fira Code', Consolas, monospace;
```

> Geist Sans 字体文件从 <https://github.com/vercel/geist-font> 拿 woff2，自托管到 CDN。Inter 作为 fallback。中文走系统字体栈（PingFang SC / Microsoft YaHei）。

### 2.4 字号阶梯

| Token | 字号 | 行高 | 用途 |
|------|------|------|------|
| `--text-xs` | 12px | 16px | 标签、面包屑、日期 |
| `--text-sm` | 14px | 20px | 次要文字、摘要 |
| `--text-base` | 16px | 24px | 正文（默认） |
| `--text-lg` | 18px | 28px | 强调正文 |
| `--text-xl` | 20px | 28px | h3 |
| `--text-2xl` | 24px | 32px | h2（响应式 28px/32px） |
| `--text-3xl` | 30px | 36px | h1（响应式 36px/40px） |
| `--text-4xl` | 36px | 40px | 首页大标题（响应式 48px/56px） |

### 2.5 间距栅格（8px 节奏）

```
4 / 8 / 12 / 16 / 24 / 32 / 48 / 64 / 96 / 128
```

- `--space-1: 4px`
- `--space-2: 8px`
- `--space-3: 12px`
- `--space-4: 16px`
- `--space-6: 24px`
- `--space-8: 32px`
- `--space-12: 48px`
- `--space-16: 64px`
- `--space-24: 96px`

### 2.6 圆角

- `--radius-sm: 4px`（标签、小按钮）
- `--radius-md: 6px`（代码块、输入框、卡片）
- `--radius-lg: 8px`（大卡片、模态）
- `--radius-full: 9999px`（头像、圆形按钮）

### 2.7 阴影

- `--shadow-sm: 0 1px 2px rgba(0,0,0,0.04)`（代码块、卡片默认态）
- `--shadow-md: 0 4px 12px rgba(0,0,0,0.08)`（卡片 hover）
- `--shadow-lg: 0 8px 24px rgba(0,0,0,0.12)`（浮层、模态）

### 2.8 过渡

- `--transition-duration: 150ms`
- `--transition-easing: cubic-bezier(0.4, 0, 0.2, 1)`
- `--transition-fast: 100ms cubic-bezier(0.4, 0, 0.2, 1)`

### 2.9 内容容器宽度

- `--container-prose: 720px`（文章详情页正文）
- `--container-wide: 1080px`（首页列表、关于页）
- `--container-full: 1280px`（最大页面宽度）
- 页面外边距：移动端 `--space-4`（16px），桌面端 `--space-8`（32px）

---

## 3. 页面清单与布局规格

### 3.1 全局 Header（所有页面共享）

- 高度：64px（桌面）/ 56px（移动）
- 内容：左侧 logo 文字「lexisflow」（Geist Sans 600，18px）/ 右侧导航链接（Home / Archive / About / RSS）
- 背景透明，sticky 顶部，背景模糊 `backdrop-filter: blur(12px)`，半透明白色 `rgba(255,255,255,0.8)`（dark mode 对应 `rgba(10,10,10,0.8)`）
- 底部 1px border `--color-border`
- 右上角暗色模式切换按钮（图标按钮，sun/moon 切换）

### 3.2 全局 Footer

- 顶部 1px border
- 内容：左侧版权 `© 2026 losita.` / 右侧社交链接（GitHub / Twitter / Email）
- 字号 `--text-sm`，颜色 `--color-text-muted`
- 上下 padding `--space-12`（48px）

### 3.3 首页（Home — 文章列表）

- **容器**：`--container-wide` (1080px)，居中
- **顶部 Hero 区域**（占满首屏，min-height: 60vh）：
  - 大标题「lexisflow」`--text-4xl`（响应式到 56px），weight 700
  - 副标题「where words flow.」`--text-lg`，颜色 `--color-text-secondary`
  - 不放图片，纯文字 hero（参考 Vercel 风格的克制感）
- **文章列表区域**：
  - 单栏，最大宽度 720px（与文章详情页对齐）
  - 每篇文章卡片占一行，垂直排列：
    - 标题（h2，`--text-2xl`，weight 600，hover 变 `--color-link-hover`）
    - 摘要（`--text-sm`，颜色 `--color-text-secondary`，2 行截断）
    - 元信息行：日期 / 阅读时长 / 标签（用 · 分隔，`--text-xs`，颜色 `--color-text-muted`）
  - 卡片之间用 1px `--color-border` 分隔，padding `--space-6` 上下
- **分页**：底部「Older posts →」链接（`--text-sm`，单链接式分页，不用页码按钮组）

### 3.4 文章详情页（Post Detail）

- **容器**：`--container-prose` (720px)，居中
- **文章头部**：
  - 面包屑：`Blog` 链接（`--text-xs`，颜色 `--color-text-muted`）
  - 标题（h1，`--text-3xl`，weight 700，响应式 36px/40px）
  - 元信息行（横向 flex）：作者头像（32px 圆形）+ 作者名 + 日期 + 阅读时长（用 · 分隔）
- **正文**（`--space-8` 与头部间距）：
  - 段落 `--text-base`，行高 1.5，段落间距 `--space-4`（16px）
  - h2：`--text-2xl`，weight 600，上下间距 `--space-12` (48px) / `--space-6` (24px)
  - h3：`--text-xl`，weight 600，上下间距 `--space-8` / `--space-4`
  - 列表：左侧 padding `--space-6`，项目间距 `--space-2`
  - 引用块：左侧 3px border `--color-border-strong`，padding-left `--space-4`，颜色 `--color-text-secondary`
  - 行内代码：背景 `--color-bg-subtle`，padding 2px 6px，圆角 `--radius-sm`，字号 `--text-sm`，字体 `--font-mono`
  - 代码块：见下方 §4.2 CodeBlock
  - 图片：宽度 100%，圆角 `--radius-md`，1px border `--color-border`
  - 链接：默认 `--color-link`，hover 下划线 + `--color-link-hover`
- **文章底部**（正文结束后 `--space-16` 间距）：
  - 标签列表（横向，`--text-xs`，每个标签是小药丸按钮，圆角 `--radius-full`，padding 4px 12px，背景 `--color-bg-subtle`）
  - 分隔线（1px border `--color-border`）
  - 「Previous Post / Next Post」导航（左右两列，hover 箭头位移效果）

### 3.5 归档页（Archive）

- **容器**：`--container-prose` (720px)，居中
- **页面标题**：「Archive」`--text-3xl`
- **年份分组**：每年一个 h2（`--text-2xl`），下方文章列表
- **文章行**：日期（`--text-sm`，`--color-text-muted`，固定宽度 80px） + 标题（`--text-base`，hover 变 link-hover），横向排列，padding `--space-3` 上下

### 3.6 关于页（About）

- **容器**：`--container-prose` (720px)，居中
- 内容由 markdown 渲染（复用文章详情页的正文样式）

### 3.7 404 页

- 居中大字「404」`--text-4xl`，weight 700
- 副文「Page not found」`--text-lg`，`--color-text-secondary`
- 返回首页链接

---

## 4. 组件清单与规格

### 4.1 Button

- **变体**：
  - `primary`：背景 `--color-text`，文字 `--color-bg`（深底浅字），hover 透明度 0.9
  - `secondary`：透明背景，1px border `--color-border`，hover 背景 `--color-bg-muted`
  - `ghost`：透明背景，hover 背景 `--color-bg-muted`
- **尺寸**：
  - `md`：padding 8px 16px，`--text-sm`，圆角 `--radius-md`
  - `lg`：padding 12px 24px，`--text-base`，圆角 `--radius-md`
- **过渡**：`--transition-duration --transition-easing`
- **focus**：2px `--color-accent` 描边，offset 2px

### 4.2 CodeBlock

- 容器：背景 `--color-bg-subtle`，1px border `--color-border`，圆角 `--radius-md`，padding 16px 20px，`--shadow-sm`
- 字体：`--font-mono`，字号 `--text-sm` (14px)，行高 1.6
- **隐藏行号**（硬约束）
- 语法高亮用 Prism，颜色见 §2.1 / §2.2 的 `--color-code-*`
- 顶部右上角：复制按钮（图标按钮，hover 显示，复制成功后变 ✓ 持续 2s）
- 语言标签：左上角小字 `--text-xs` `--color-text-muted`，显示代码块语言（如 `ts` / `go`）
- 横向滚动：超出宽度时 x 轴滚动，滚动条样式细窄

### 4.3 PostCard（列表卡片）

- 容器：无背景，无 border，纯文字布局
- 标题：`h2` `--text-2xl` (24px)，weight 600，`--color-text`，hover `--color-link-hover`
- 摘要：`--text-sm` `--color-text-secondary`，2 行截断（`-webkit-line-clamp: 2`）
- 元信息：`--text-xs` `--color-text-muted`，横向 flex，`·` 分隔
- 上下 padding `--space-6` (24px)，下方 1px border `--color-border`
- hover 时整张卡片向右位移 2px（仅标题颜色变化，不位移整卡——更克制）

### 4.4 ArticleHeader

- 面包屑：`--text-xs` `--color-text-muted`，hover `--color-text`
- 标题：`--text-3xl` weight 700
- 元信息行：
  - 头像 32px 圆形
  - 作者名 `--text-sm` weight 500
  - 日期 `--text-sm` `--color-text-muted`
  - 阅读时长 `--text-sm` `--color-text-muted`
  - 之间用 `·` 分隔，间距 `--space-2`

### 4.5 Pagination

- 单链接式：底部居中「Older posts →」`--text-sm`，hover 箭头右移 2px
- 不使用页码按钮组（KISS）

### 4.6 Tag

- 药丸形：圆角 `--radius-full`，padding 4px 12px
- 背景 `--color-bg-subtle`，文字 `--text-xs` `--color-text-secondary`
- hover：背景 `--color-bg-muted`

### 4.7 ThemeToggle

- 图标按钮：32px × 32px，圆角 `--radius-md`
- 图标：sun（亮色模式）/ moon（暗色模式），用 SVG，stroke 1.5px
- 点击切换 `<html>` 的 `data-theme` 属性
- 持久化到 localStorage，初始读取 localStorage > prefers-color-scheme > 默认 light

### 4.8 InlineCode

- 背景 `--color-bg-subtle`
- padding 2px 6px
- 圆角 `--radius-sm`
- 字体 `--font-mono`，字号 `--text-sm`
- 颜色 `--color-code-text`

### 4.9 Blockquote

- 左侧 3px border `--color-border-strong`
- padding-left `--space-4`
- 文字颜色 `--color-text-secondary`
- 字号 `--text-base`，斜体可选

### 4.10 Image

- width 100%，圆角 `--radius-md`
- 1px border `--color-border`
- alt 文字作为 caption 时：`--text-xs` `--color-text-muted`，居中

---

## 5. 交互细节

### 5.1 链接

- 默认：颜色 `--color-link`，无下划线
- hover：颜色 `--color-link-hover`，下划线出现（1px，offset 2px）
- focus：2px `--color-accent` 描边，offset 2px
- active：颜色 `--color-accent`

### 5.2 滚动行为

- 文章详情页正文区：滚动时保持平滑，禁用惯性滚动
- Header sticky，滚动时背景模糊不变
- 暗色模式切换：立即切换，不加过渡（避免 150ms 的颜色过渡造成闪烁）

### 5.3 加载状态

- 文章详情页：先显示骨架屏（标题占位灰条 + 段落占位灰条，shimmer 动画 1.2s 循环），数据回来后渐入
- 文章列表页：先显示 5 个骨架卡片，数据回来后逐个渐入（stagger 50ms）

### 5.4 错误状态

- 404：见 §3.7
- 500：居中显示「Something went wrong」+ 重试按钮
- 网络错误：toast 提示「网络异常，请稍后重试」，3s 自动消失

### 5.5 代码块复制

- hover 代码块时右上角显示复制按钮（透明 → opacity 1，150ms 过渡）
- 点击复制后：按钮变 ✓ 图标 + 颜色变 `--color-code-string`，2s 后恢复

---

## 6. 暗色模式实现策略

- CSS 变量层切换：所有颜色 token 都定义为 CSS 变量，`<html data-theme="dark">` 时覆盖
- 不引入额外 CSS-in-JS 库，纯 CSS 变量 + data 属性
- 切换不持久化到服务端（仅 localStorage）
- 首次访问读取顺序：localStorage > prefers-color-scheme > 默认 light
- 为避免 FOUC（闪白），在 `index.html` 的 `<head>` 内联一段 JS，在 React 渲染前就设置 `data-theme`

---

## 7. 响应式断点

| 断点 | 宽度 | 适配 |
|------|------|------|
| `sm` | 640px | 手机 |
| `md` | 768px | 平板竖屏 |
| `lg` | 1024px | 平板横屏 / 小笔记本 |
| `xl` | 1280px | 桌面 |

- 移动端（< md）：容器 padding `--space-4` (16px)，标题字号降一级，Header 高度 56px
- 桌面端（≥ md）：容器 padding `--space-8` (32px)，标题正常字号，Header 高度 64px

---

## 8. 动效与微交互

- **不滥用动效**。仅在以下场景使用：
  - 链接 hover 下划线出现（150ms）
  - 按钮 hover 背景渐变（150ms）
  - 卡片 hover 标题颜色变化（150ms）
  - 代码块复制按钮显隐（150ms）
  - 暗色模式切换：立即切换，无过渡
  - 骨架屏 shimmer（1.2s 循环）
- **禁止**：页面入场动画、滚动视差、3D 变换、emoji 弹跳等花哨效果

---

## 9. 可访问性（A11y）硬约束

- 所有交互元素必须有可见 focus 态（2px `--color-accent` 描边）
- 颜色对比度：正文 ≥ 7:1（AAA），次要文字 ≥ 4.5:1（AA）
- 图片必须有 alt
- 按钮必须有 `aria-label`（图标按钮）
- 暗色模式切换按钮 `aria-label="切换暗色模式"`
- 代码块复制按钮 `aria-label="复制代码"`
- 跳过链接（skip link）：Tab 第一个焦点是「跳到主内容」链接

---

## 10. 技术约束

- 框架：Vite + React 19 + TypeScript（不切栈）
- 不引入 Tailwind / CSS-in-JS 库——纯 CSS Modules + CSS 变量（KISS）
- 不引入动画库（framer-motion 等）——CSS transition 足够
- 字体自托管（Geist Sans woff2 上 CDN），不依赖 Google Fonts
- 图标用内联 SVG，不引入图标库
- 静态资源路径走 CDN（`base: 'https://cdn.example.com/'`，详见静态资源分离方案文档）

---

## 11. 不做的事（YAGNI）

- 不做评论系统（先靠外部 Disqus/Giscus，或留接口后期接）
- 不做搜索（v1 用浏览器原生 Ctrl+F 足够）
- 不做 TOC 侧边栏（Vercel 也没做，单栏长文最纯粹）
- 不做阅读进度条
- 不做分享到微信/微博按钮（用系统 share API）
- 不做后台管理界面（admin 后端有，前端 v1 不做）
- 不做 i18n 切换（v1 仅中文）

---

## 12. 给 design skill 的具体任务

请基于本 spec 出**两屏高保真原型**：

1. **首页（Home）首屏完整视觉**
   - 包含：sticky header（含 logo、导航、暗色模式切换按钮）+ Hero（大标题 + 副标题）+ 文章列表前 3 张卡片 + footer
   - 浅色模式
   - 桌面端 1280px 宽

2. **文章详情页（Post Detail）首屏完整视觉**
   - 包含：sticky header + 文章头部（面包屑、标题、作者头像+元信息）+ 正文前 200px（含一个 h2 + 一段正文 + 一个代码块 + 一段正文）
   - 浅色模式
   - 桌面端 1280px 宽

**额外要求**：
- 严格遵循 §2 的所有 design tokens，颜色、字号、间距、圆角必须用 spec 里的具体数值
- 代码块要展示完整的复制按钮、语言标签、语法高亮配色
- Hero 区域不放图片，纯文字
- 文章卡片的标题、摘要、元信息行要真实可读（不要 Lorem ipsum，用真实技术博客风格的内容，比如「用 Go 实现一个分布式锁」「React 19 的新特性解析」之类）
- 原型以 HTML 单文件输出，CSS 内联在 `<style>` 标签中，可以直接在浏览器打开看效果

---

## 13. 验收清单

- [ ] 配色严格使用 §2.1 / §2.2 的 token 值，不得自创颜色
- [ ] 字号严格使用 §2.4 的阶梯
- [ ] 间距严格使用 8px 栅格（§2.5）
- [ ] 容器宽度 720px / 1080px 按页面类型正确使用
- [ ] 代码块样式符合 §4.2（浅灰背景、6px 圆角、隐藏行号、复制按钮、语言标签）
- [ ] 链接默认无下划线，hover 显示
- [ ] 暗色模式切换按钮可见且可点击
- [ ] Header sticky + 背景模糊
- [ ] 内容真实可读，非 Lorem ipsum
- [ ] 桌面端 1280px 宽度
