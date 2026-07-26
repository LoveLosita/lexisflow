-- 000002_tags.down.sql
-- 回滚 000002_tags 迁移
-- 删除顺序：先关联表 post_tags，后主表 tags（避免外键约束阻删）

DROP TABLE IF EXISTS `post_tags`;
DROP TABLE IF EXISTS `tags`;
