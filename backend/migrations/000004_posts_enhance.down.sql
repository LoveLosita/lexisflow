-- 000004_posts_enhance.down.sql
-- 回滚 000004_posts_enhance 迁移
-- 删除顺序：先删 toc，后删 read_time（与 up 添加顺序相反）

ALTER TABLE `posts` DROP COLUMN `toc`;
ALTER TABLE `posts` DROP COLUMN `read_time`;
