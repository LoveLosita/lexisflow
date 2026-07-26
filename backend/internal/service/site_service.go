package service

import (
	"context"
	"encoding/json"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// SiteInfoService 定义站点信息业务逻辑接口。
//
// 依赖 repository.SiteInfoRepository、Cache、*cacheLoader。
// GetAbout 走缓存（spec 缓存策略：GET /api/site/about → lexisflow:site:about，7d）。
// Update 失效缓存（site:about + 全量文章详情，因 author 注入自 site_info）。
type SiteInfoService interface {
	// GetAbout 返回关于页内容（走缓存）。
	GetAbout(ctx context.Context) (*AboutPage, error)
	// Update 更新站点信息并失效相关缓存。
	// spec 说 site_info 通过迁移/SQL 维护，暂不做后台编辑入口，但 service 层提供方法备用。
	Update(ctx context.Context, info *model.SiteInfo) error
}

type siteInfoService struct {
	repo   repository.SiteInfoRepository
	cache  Cache        // 写时失效（Del / DeleteByPattern）
	loader *cacheLoader // 读时 cache-aside + singleflight
}

// NewSiteInfoService 构造一个 SiteInfoService 实现。
//
// 内部基于 cache 构造 *cacheLoader（沿用 PostService 模式），调用方无需传入 loader。
// 写缓存时调用 Cache.Set(ctx, key, value, 0)，ttl=0 由 Cache 实现使用自身默认 TTL。
func NewSiteInfoService(repo repository.SiteInfoRepository, cache Cache) SiteInfoService {
	return &siteInfoService{
		repo:   repo,
		cache:  cache,
		loader: NewCacheLoader(cache),
	}
}

// GetAbout 返回关于页内容（走缓存）。
//
// 缓存 key 为 siteAboutKey()，load 闭包查 siteInfoRepo.GetSingleton
// （未找到返回 ErrNotFound，site_info 应总有 id=1 记录），构造 AboutPage DTO 后序列化。
// 命中时反序列化为 AboutPage 返回。
//
// Redis 故障时 cacheLoader 内部降级直查 DB（不写缓存），不影响业务可用性。
func (s *siteInfoService) GetAbout(ctx context.Context) (*AboutPage, error) {
	raw, err := s.loader.GetOrLoad(ctx, siteAboutKey(), 0, func(ctx context.Context) (string, error) {
		si, err := s.repo.GetSingleton(ctx)
		if err != nil {
			return "", err
		}
		if si == nil {
			return "", ErrNotFound
		}
		page := buildAboutPage(si)
		data, mErr := json.Marshal(page)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}

	var page AboutPage
	if err := json.Unmarshal([]byte(raw), &page); err != nil {
		// 缓存损坏：降级直查 DB（不重写缓存，避免与 loader 写入竞态，沿用 PostService 模式）
		si, dErr := s.repo.GetSingleton(ctx)
		if dErr != nil {
			return nil, dErr
		}
		if si == nil {
			return nil, ErrNotFound
		}
		page = buildAboutPage(si)
		return &page, nil
	}
	return &page, nil
}

// Update 更新站点信息。
//
// 缓存失效由 GORM After* 钩子自动触发（SiteInfo AfterUpdate → InvalidateOnSiteInfoChange），
// 失效范围：site:about + 所有 post:slug:*（author 注入自 site_info）。
// service 层无需手动调用 Del，业务逻辑与缓存解耦。
func (s *siteInfoService) Update(ctx context.Context, info *model.SiteInfo) error {
	return s.repo.Update(ctx, info)
}

// buildAboutPage 从 model.SiteInfo 构造 AboutPage DTO。
//
// Author 字段复用 post_service.buildAuthor 的构造逻辑（derefStr / parseBio），
// 保证关于页与文章详情页的 AuthorCard 字段一致（spec 跨页面公共组件要求）。
// Sections 从 about_sections JSON 反序列化，nil/解析失败时返回空切片。
func buildAboutPage(si *model.SiteInfo) AboutPage {
	return AboutPage{
		Author: Author{
			Name:   si.AuthorName,
			Role:   derefStr(si.AuthorRole),
			Avatar: derefStr(si.AuthorAvatar),
			Bio:    parseBio(si.AuthorBio),
			Social: AuthorSocial{
				Github:  derefStr(si.SocialGithub),
				Twitter: derefStr(si.SocialTwitter),
				Email:   derefStr(si.SocialEmail),
			},
		},
		Sections: parseAboutSections(si.AboutSections),
	}
}

// parseAboutSections 把 site_info.about_sections（JSON 数组）反序列化为 []AboutSection。
// nil 或解析失败时返回空切片（前端按无段落处理）。
func parseAboutSections(sections *string) []AboutSection {
	if sections == nil || *sections == "" {
		return []AboutSection{}
	}
	var arr []AboutSection
	if err := json.Unmarshal([]byte(*sections), &arr); err != nil {
		return []AboutSection{}
	}
	return arr
}

// =============================================================================
// LinkService
// =============================================================================

// LinkService 定义友链业务逻辑接口。
//
// 依赖 repository.LinkRepository、Cache、*cacheLoader。
// ListLinks 走缓存（spec 缓存策略：GET /api/links → lexisflow:links，7d）。
// spec 说友链通过迁移/SQL 维护，暂不做 Create/Delete service 方法（YAGNI）。
type LinkService interface {
	// ListLinks 返回友链列表（走缓存）。
	ListLinks(ctx context.Context) ([]LinkItem, error)
}

type linkService struct {
	repo   repository.LinkRepository
	cache  Cache        // 写时失效（Del），当前无写方法，预留
	loader *cacheLoader // 读时 cache-aside + singleflight
}

// NewLinkService 构造一个 LinkService 实现。
//
// 内部基于 cache 构造 *cacheLoader（沿用 PostService 模式）。
func NewLinkService(repo repository.LinkRepository, cache Cache) LinkService {
	return &linkService{
		repo:   repo,
		cache:  cache,
		loader: NewCacheLoader(cache),
	}
}

// ListLinks 返回友链列表（走缓存）。
//
// 缓存 key 为 linksKey()，load 闭包查 linkRepo.ListAll，转 LinkItem DTO 后序列化。
// 命中时反序列化为 []LinkItem 返回。
//
// Redis 故障时 cacheLoader 内部降级直查 DB（不写缓存），不影响业务可用性。
func (s *linkService) ListLinks(ctx context.Context) ([]LinkItem, error) {
	raw, err := s.loader.GetOrLoad(ctx, linksKey(), 0, func(ctx context.Context) (string, error) {
		links, err := s.repo.ListAll(ctx)
		if err != nil {
			return "", err
		}
		items := make([]LinkItem, len(links))
		for i, l := range links {
			items[i] = LinkItem{
				Name:        l.Name,
				URL:         l.URL,
				Description: l.Description,
			}
		}
		data, mErr := json.Marshal(items)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}

	var items []LinkItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		// 缓存损坏：降级直查 DB（不重写缓存，沿用 PostService 模式）
		links, dErr := s.repo.ListAll(ctx)
		if dErr != nil {
			return nil, dErr
		}
		result := make([]LinkItem, len(links))
		for i, l := range links {
			result[i] = LinkItem{
				Name:        l.Name,
				URL:         l.URL,
				Description: l.Description,
			}
		}
		return result, nil
	}
	return items, nil
}
