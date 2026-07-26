// 后台编辑器 — 路由 /admin/posts/new 与 /admin/posts/:id/edit
// 标题 + slug + Vditor Markdown 编辑器（即时渲染模式）+ 标签输入 + 摘要 + 保存/发布

import Vditor from 'vditor'
import 'vditor/dist/index.css'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { createPost, getAdminPostByID, getAdminTags, updatePost } from '../api/admin'
import type { PostStatus, Tag } from '../types'
import styles from './AdminEditor.module.css'

function formatDate(iso: string): string {
  return iso.slice(0, 16).replace('T', ' ')
}

export default function AdminEditor() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const isEdit = Boolean(id)

  // 表单状态
  const [title, setTitle] = useState('')
  const [slug, setSlug] = useState('')
  const [content, setContent] = useState('')
  const [summary, setSummary] = useState('')
  const [status, setStatus] = useState<PostStatus>('draft')
  const [tags, setTags] = useState<string[]>([])

  // 标签输入
  const [tagInput, setTagInput] = useState('')
  const [allTags, setAllTags] = useState<Tag[]>([])

  // 页面状态
  const [loading, setLoading] = useState(isEdit)
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [saveMsg, setSaveMsg] = useState<string | null>(null)
  const [lastSaved, setLastSaved] = useState<string | null>(null)

  // Vditor 实例管理
  const containerRef = useRef<HTMLDivElement>(null)
  const vditorRef = useRef<Vditor | null>(null)
  // pendingContentRef：远程加载的文章内容，等 Vditor 初始化完成后回填
  const pendingContentRef = useRef('')
  // readyRef：标记 after 钩子是否已触发（Vditor 真正就绪）
  // 用于防御 React 19 StrictMode 双调用：第一次 unmount 时 Vditor 可能还在异步初始化，
  // 此时 destroy 会访问未初始化的内部属性导致 TypeError。
  const readyRef = useRef(false)
  const [vditorReady, setVditorReady] = useState(false)

  // 初始化 Vditor（仅在组件挂载时执行一次）
  // 注意：React 19 StrictMode 下会双调用，需在清理函数里 destroy
  useEffect(() => {
    if (!containerRef.current) return
    // StrictMode 第二次挂载时，容器 DOM 可能残留上一次的 Vditor 节点，先清空
    containerRef.current.innerHTML = ''
    let destroyed = false
    readyRef.current = false
    const vd = new Vditor(containerRef.current, {
      height: 520,
      mode: 'ir', // 即时渲染模式：边编辑边渲染，所见即所得的中间形态
      placeholder: '在这里输入 Markdown…',
      cache: { enable: false }, // 关闭本地缓存，避免脏数据
      preview: {
        hljs: { lineNumber: true, style: 'github' },
      },
      toolbar: [
        'headings', 'bold', 'italic', 'strike', '|',
        'line', 'quote', 'list', 'ordered-list', 'check', 'outdent', 'indent', '|',
        'code', 'inline-code', 'link', 'table', '|',
        'undo', 'redo', '|',
        'edit-mode', 'preview', 'fullscreen', 'outline',
      ],
      input: (value) => {
        // ir 模式下 value 参数不可靠（常传空字符串），改用 getValue() 兜底
        const real = value || vd.getValue() || ''
        setContent(real)
      },
      after: () => {
        if (destroyed) return
        readyRef.current = true
        // 远程加载的内容可能在 Vditor 就绪前就到了，这里回填
        if (pendingContentRef.current) {
          vd.setValue(pendingContentRef.current)
        }
        setVditorReady(true)
      },
    })
    vditorRef.current = vd
    return () => {
      destroyed = true
      // 仅在 Vditor 真正就绪后才 destroy，否则跳过（构造未完成时 destroy 会 TypeError）
      if (readyRef.current) {
        try {
          vd.destroy()
        } catch {
          // 防御性兜底：destroy 内部访问的属性可能已失效
        }
      }
      readyRef.current = false
      vditorRef.current = null
      setVditorReady(false)
    }
  }, [])

  // 编辑模式：拉取文章详情回填
  // 注意：依赖只放 [id]，不放 vditorReady——否则 vditorReady 变化会重跑 effect，
  // 导致 loading 来回切换、组件卸载、Vditor 被反复 destroy。
  // 内容回填完全交给 Vditor 的 after 钩子（通过 pendingContentRef 传递）。
  useEffect(() => {
    if (!id) return
    const numId = Number(id)
    if (!Number.isFinite(numId)) {
      setError('无效的文章 ID')
      setLoading(false)
      return
    }
    let cancelled = false
    async function load() {
      setLoading(true)
      setError(null)
      try {
        const post = await getAdminPostByID(numId)
        if (cancelled) return
        setTitle(post.title)
        setSlug(post.slug)
        setSummary(post.summary)
        setStatus(post.status)
        setTags(post.tags.map((t) => t.name))
        setLastSaved(post.updated_at)
        // 暂存内容，由 Vditor after 钩子回填（若 Vditor 已就绪则立即 setValue）
        pendingContentRef.current = post.content_markdown
        setContent(post.content_markdown)
        if (readyRef.current && vditorRef.current) {
          vditorRef.current.setValue(post.content_markdown)
        }
      } catch (err) {
        if (cancelled) return
        setError(err instanceof Error ? err.message : '加载文章失败')
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    load()
    return () => {
      cancelled = true
    }
  }, [id])

  // 拉取所有标签（用于补全）
  useEffect(() => {
    let cancelled = false
    async function loadTags() {
      try {
        const res = await getAdminTags()
        if (!cancelled) setAllTags(res.data ?? [])
      } catch {
        // 标签加载失败不阻断编辑
      }
    }
    loadTags()
    return () => {
      cancelled = true
    }
  }, [])

  // 标签补全建议（输入非空时过滤）
  const tagSuggestions = useMemo(() => {
    const q = tagInput.trim().toLowerCase()
    if (!q) return []
    return allTags
      .filter((t) => t.name.toLowerCase().includes(q) && !tags.includes(t.name))
      .slice(0, 5)
  }, [tagInput, allTags, tags])

  const handleAddTag = (name: string) => {
    const trimmed = name.trim()
    if (!trimmed || tags.includes(trimmed)) {
      setTagInput('')
      return
    }
    setTags([...tags, trimmed])
    setTagInput('')
  }

  const handleRemoveTag = (name: string) => {
    setTags(tags.filter((t) => t !== name))
  }

  const handleTagInputKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' || e.key === ',') {
      e.preventDefault()
      handleAddTag(tagInput)
    } else if (e.key === 'Backspace' && tagInput === '' && tags.length > 0) {
      setTags(tags.slice(0, -1))
    }
  }

  // 保存（status 由参数决定，支持 draft / published）
  const handleSave = async (targetStatus: PostStatus) => {
    // 多级兜底取编辑器内容：
    // 1. Vditor.getValue()（ir 模式下可能不可靠）
    // 2. React state（input 回调同步的值）
    // 3. 直接从 DOM 取可见编辑区的 innerText（最后防线）
    let realContent = vditorRef.current?.getValue() || content
    if (!realContent.trim() && containerRef.current) {
      const visible = containerRef.current.querySelector(
        '.vditor-ir pre.vditor-reset, .vditor-wysiwyg pre.vditor-reset, .vditor-sv pre.vditor-reset',
      )
      realContent = visible?.textContent || ''
    }
    if (!title.trim()) {
      setError('标题不能为空')
      return
    }
    if (!realContent.trim()) {
      setError('正文不能为空')
      return
    }
    setSaving(true)
    setError(null)
    setSaveMsg(null)
    const body = {
      title: title.trim(),
      slug: slug.trim() || undefined,
      content_markdown: realContent,
      summary: summary.trim() || undefined,
      status: targetStatus,
      tags,
    }
    try {
      if (isEdit && id) {
        const updated = await updatePost(Number(id), body)
        setLastSaved(updated.updated_at)
        setStatus(updated.status)
        setSaveMsg(targetStatus === 'published' ? '已发布' : '草稿已保存')
      } else {
        const created = await createPost(body)
        setSaveMsg(targetStatus === 'published' ? '已发布' : '草稿已保存')
        // 新建成功后跳转到编辑页（带上新 id），便于继续编辑
        navigate(`/admin/posts/${created.id}/edit`, { replace: true })
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : '保存失败'
      setError(msg)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className={styles.editor}>
      {loading && (
        <div className={styles.state}>
          <p className={styles.stateText}>加载中…</p>
        </div>
      )}
      <div className={styles.card} style={{ display: loading ? 'none' : undefined }}>
        <div className={styles.cardHead}>
          <div className={styles.cardHeadLeft}>
            <span className={styles.badge}>{isEdit ? '编辑现有文章' : '写新文章'}</span>
            {lastSaved && (
              <span className={styles.meta}>最后保存：{formatDate(lastSaved)}</span>
            )}
          </div>
          <Link to="/admin/media" className={styles.headLink}>
            查看媒体库
          </Link>
        </div>

        {/* 标题输入 */}
        <input
          type="text"
          className={styles.titleInput}
          placeholder="文章标题"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          aria-label="文章标题"
        />

        {/* slug 输入 */}
        <div className={styles.slug}>
          <span className={styles.slugPrefix}>/posts/</span>
          <input
            type="text"
            className={styles.slugInput}
            placeholder="url-slug"
            value={slug}
            onChange={(e) => setSlug(e.target.value)}
            aria-label="URL slug"
          />
        </div>

        {/* Vditor 编辑器容器 */}
        <div className={styles.editorWrap} ref={containerRef} />

        {/* 底部工具栏 */}
        <div className={styles.toolbar}>
          <div className={styles.toolbarField}>
            <span className={styles.toolbarLabel}>标签</span>
            <div className={styles.tagInput}>
              {tags.map((name) => (
                <span key={name} className={styles.tagChip}>
                  {name}
                  <button
                    type="button"
                    className={styles.tagChipRemove}
                    aria-label={`移除标签 ${name}`}
                    onClick={() => handleRemoveTag(name)}
                  >
                    ×
                  </button>
                </span>
              ))}
              <input
                type="text"
                className={styles.tagEntry}
                placeholder="添加标签后回车"
                value={tagInput}
                onChange={(e) => setTagInput(e.target.value)}
                onKeyDown={handleTagInputKeyDown}
                aria-label="添加标签"
              />
              {tagSuggestions.length > 0 && (
                <ul className={styles.tagSuggest} role="listbox" aria-label="标签建议">
                  {tagSuggestions.map((t) => (
                    <li key={t.slug}>
                      <button
                        type="button"
                        className={styles.tagSuggestItem}
                        onClick={() => handleAddTag(t.name)}
                      >
                        {t.name}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>

          <div className={styles.toolbarField}>
            <label className={styles.toolbarLabel} htmlFor="excerpt-input">
              摘要
            </label>
            <input
              id="excerpt-input"
              type="text"
              className={styles.excerptInput}
              placeholder="一句话摘要，留空则自动截取正文"
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
            />
          </div>

          {error && <p className={styles.error}>{error}</p>}
          {saveMsg && !error && <p className={styles.saveMsg}>{saveMsg}</p>}

          <div className={styles.toolbarActions}>
            <button
              type="button"
              className={`${styles.btn} ${styles.btnSecondary}`}
              disabled={saving}
              onClick={() => handleSave('draft')}
            >
              {saving ? '保存中…' : '保存草稿'}
            </button>
            <button
              type="button"
              className={`${styles.btn} ${styles.btnPrimary}`}
              disabled={saving}
              onClick={() => handleSave('published')}
            >
              {saving ? '发布中…' : status === 'published' ? '更新发布' : '发布'}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
