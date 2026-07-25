-- 000001_init_schema.up.sql
-- lexisflow 初始 schema：posts + users 表
-- 字符集统一 utf8mb4 + utf8mb4_unicode_ci，支持 emoji 与多语言内容

-- =========================================================
-- posts：文章表
-- =========================================================
CREATE TABLE `posts` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `slug`            VARCHAR(200)    NOT NULL,
    `title`           VARCHAR(200)    NOT NULL,
    `summary`         VARCHAR(500)    DEFAULT NULL,
    `content_markdown` MEDIUMTEXT     NOT NULL,
    `content_html`    MEDIUMTEXT      NOT NULL,
    `status`          VARCHAR(20)     NOT NULL DEFAULT 'draft',
    `published_at`    DATETIME        DEFAULT NULL,
    `created_at`      DATETIME        NOT NULL,
    `updated_at`      DATETIME        NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uniq_posts_slug` (`slug`),
    KEY `idx_posts_status_published_at` (`status`, `published_at` DESC),
    KEY `idx_posts_status_updated_at` (`status`, `updated_at` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- =========================================================
-- users：管理员账户表
-- =========================================================
CREATE TABLE `users` (
    `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `username`      VARCHAR(50)     NOT NULL,
    `password_hash` VARCHAR(255)    NOT NULL,
    `created_at`    DATETIME        NOT NULL,
    `updated_at`    DATETIME        NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uniq_users_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
