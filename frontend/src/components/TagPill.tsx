// 标签胶囊 — spec §4.6 Tag
// 药丸形：圆角 radius-full，padding 4px 12px，背景 bg-subtle，hover bg-muted

import { Link } from 'react-router-dom'
import type { Tag } from '../types'
import styles from './TagPill.module.css'

interface TagPillProps {
  tag: Tag
}

export default function TagPill({ tag }: TagPillProps) {
  return (
    <Link to={`/tags/${tag.slug}`} className={styles.pill}>
      {tag.name}
    </Link>
  )
}
