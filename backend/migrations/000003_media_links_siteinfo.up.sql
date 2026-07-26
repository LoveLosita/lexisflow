-- 000003_media_links_siteinfo.up.sql
-- 媒体库 + 友链 + 站点信息（单行表）
-- 字符集统一 utf8mb4 + utf8mb4_unicode_ci，与 000001 保持一致

-- =========================================================
-- media：媒体文件表
-- =========================================================
CREATE TABLE `media` (
    `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `filename`      VARCHAR(255)    NOT NULL,
    `original_name` VARCHAR(255)    NOT NULL,
    `mime_type`     VARCHAR(100)    NOT NULL,
    `size`          BIGINT UNSIGNED NOT NULL,
    `url`           VARCHAR(500)    NOT NULL,
    `width`         INT             DEFAULT NULL,
    `height`        INT             DEFAULT NULL,
    `uploaded_at`   DATETIME        NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_media_uploaded_at_desc` (`uploaded_at` DESC),
    KEY `idx_media_original_name` (`original_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- =========================================================
-- links：友链表
-- =========================================================
CREATE TABLE `links` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `name`        VARCHAR(100)    NOT NULL,
    `url`         VARCHAR(500)    NOT NULL,
    `description` VARCHAR(200)    DEFAULT NULL,
    `sort_order`  INT             NOT NULL DEFAULT 0,
    `created_at`  DATETIME        NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_links_sort_order` (`sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- =========================================================
-- site_info：站点信息（单行表，id 固定为 1）
-- author_bio / about_sections 存 JSON 字符串
-- =========================================================
CREATE TABLE `site_info` (
    `id`             TINYINT        NOT NULL,
    `author_name`    VARCHAR(50)    NOT NULL,
    `author_role`    VARCHAR(100)   DEFAULT NULL,
    `author_avatar`  VARCHAR(500)   DEFAULT NULL,
    `author_bio`     TEXT           DEFAULT NULL,
    `social_github`  VARCHAR(200)   DEFAULT NULL,
    `social_twitter` VARCHAR(200)   DEFAULT NULL,
    `social_email`   VARCHAR(200)   DEFAULT NULL,
    `about_sections` TEXT           DEFAULT NULL,
    `updated_at`     DATETIME       NOT NULL,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 初始化单行数据（id=1）
INSERT INTO `site_info` (`id`, `author_name`, `author_role`, `author_avatar`, `author_bio`, `social_github`, `social_twitter`, `social_email`, `about_sections`, `updated_at`) VALUES
    (1, 'losita', '后端工程师', NULL, '["热爱技术与写作的后端工程师"]', 'https://github.com/losita', '', 'hi@lexisflow.dev', '[{"title":"关于本站","text":"这是我的个人技术博客，记录学习与思考。"}]', NOW());
