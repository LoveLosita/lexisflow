-- 000004_posts_enhance.up.sql
-- posts 表增强字段：read_time（阅读时间，分钟）+ toc（目录 JSON）
-- 依赖 000001_init_schema 已创建 posts 表

ALTER TABLE `posts` ADD COLUMN `read_time` INT  NOT NULL DEFAULT 0;
ALTER TABLE `posts` ADD COLUMN `toc`        TEXT DEFAULT NULL;
