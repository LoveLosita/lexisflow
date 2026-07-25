-- 000001_init_schema.down.sql
-- 回滚 000001_init_schema 迁移
-- 删除顺序：先建的后删（本阶段两表无外键关系，顺序无依赖，保持习惯仍按反向）

DROP TABLE IF EXISTS `posts`;
DROP TABLE IF EXISTS `users`;
