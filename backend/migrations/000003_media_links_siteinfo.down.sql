-- 000003_media_links_siteinfo.down.sql
-- 回滚 000003_media_links_siteinfo 迁移
-- 三表无外键依赖，按反向声明顺序删除（site_info → links → media）

DROP TABLE IF EXISTS `site_info`;
DROP TABLE IF EXISTS `links`;
DROP TABLE IF EXISTS `media`;
