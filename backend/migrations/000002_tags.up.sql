-- 000002_tags.up.sql
-- 标签体系：tags 表 + post_tags 关联表
-- 字符集统一 utf8mb4 + utf8mb4_unicode_ci，与 000001 保持一致

-- =========================================================
-- tags：标签表
-- =========================================================
CREATE TABLE `tags` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `name`        VARCHAR(50)     NOT NULL,
    `slug`        VARCHAR(50)     NOT NULL,
    `description` VARCHAR(200)    DEFAULT NULL,
    `created_at`  DATETIME        NOT NULL,
    `updated_at`  DATETIME        NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uniq_tags_slug` (`slug`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- =========================================================
-- post_tags：文章-标签关联表（多对多）
-- 复合主键 (post_id, tag_id)；双外键均 ON DELETE CASCADE
-- =========================================================
CREATE TABLE `post_tags` (
    `post_id`    BIGINT UNSIGNED NOT NULL,
    `tag_id`     BIGINT UNSIGNED NOT NULL,
    `created_at` DATETIME        NOT NULL,
    PRIMARY KEY (`post_id`, `tag_id`),
    KEY `idx_post_tags_tag_id_post_id` (`tag_id`, `post_id`),
    CONSTRAINT `fk_post_tags_posts` FOREIGN KEY (`post_id`) REFERENCES `posts` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_post_tags_tags` FOREIGN KEY (`tag_id`) REFERENCES `tags` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
