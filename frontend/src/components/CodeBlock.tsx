// 代码块 — spec §4.2 CodeBlock
// 浅灰背景 + 1px border + 6px 圆角 + 隐藏行号 + Prism 语法高亮
// 左上角语言标签 / 右上角复制按钮（hover 显示，复制成功 ✓ 持续 2s）
// 横向滚动 / 颜色用 §2.1/§2.2 的 --color-code-* 变量

import { useEffect, useRef, useState } from 'react'
import Prism from 'prismjs'
// 按依赖顺序导入语言组件（prismjs 主入口已含 markup/css/clike/javascript）
import 'prismjs/components/prism-typescript'
import 'prismjs/components/prism-jsx'
import 'prismjs/components/prism-tsx'
import 'prismjs/components/prism-go'
import 'prismjs/components/prism-bash'
import 'prismjs/components/prism-json'
import 'prismjs/components/prism-yaml'
import 'prismjs/components/prism-markdown'
import 'prismjs/components/prism-python'
import styles from './CodeBlock.module.css'

interface CodeBlockProps {
  code: string
  language?: string
}

export default function CodeBlock({ code, language = 'plaintext' }: CodeBlockProps) {
  const codeRef = useRef<HTMLElement>(null)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!codeRef.current) return
    try {
      const grammar = Prism.languages[language] ?? Prism.languages.plaintext
      const html = Prism.highlight(code, grammar, language)
      codeRef.current.innerHTML = html
    } catch {
      codeRef.current.textContent = code
    }
  }, [code, language])

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      // 剪贴板不可用时静默失败（旧浏览器 / 无 https）
    }
  }

  return (
    <div className={styles.wrapper}>
      <span className={styles.langLabel} aria-hidden="true">
        {language}
      </span>
      <button
        type="button"
        className={styles.copyBtn}
        onClick={handleCopy}
        aria-label="复制代码"
      >
        {copied ? '✓' : '复制'}
      </button>
      <pre className={styles.pre}>
        <code ref={codeRef} className={`language-${language}`} />
      </pre>
    </div>
  )
}
