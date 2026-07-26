// Package controller
// site_controller.go 实现站点信息（关于页）与友链相关的 HTTP handler。
//
// 路由分组：
//   - 公开只读（GET /api/site/about, GET /api/links）
//
// controller 依赖 service.SiteInfoService 与 service.LinkService 两个接口。
// 友链与关于页同属"站点信息"范畴，合并到一个 controller 便于装配；
// 若未来友链独立扩展，可拆分为 LinkController（YAGNI，暂不拆）。
package controller

import (
	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/httpx"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// SiteController 处理站点信息（关于页）与友链相关的 HTTP 请求。
type SiteController struct {
	siteInfoSvc service.SiteInfoService
	linkSvc     service.LinkService
}

// NewSiteController 构造一个 SiteController。
func NewSiteController(siteInfoSvc service.SiteInfoService, linkSvc service.LinkService) *SiteController {
	return &SiteController{siteInfoSvc: siteInfoSvc, linkSvc: linkSvc}
}

// GetAbout 处理 GET /api/site/about。
//
// 返回关于页内容（author + sections），走缓存。spec 第 11 接口。
func (sc *SiteController) GetAbout(c *gin.Context) {
	page, err := sc.siteInfoSvc.GetAbout(c.Request.Context())
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, page)
}

// ListLinks 处理 GET /api/links。
//
// 返回友链列表（按 sort_order 升序），走缓存。spec 第 10 接口。
func (sc *SiteController) ListLinks(c *gin.Context) {
	links, err := sc.linkSvc.ListLinks(c.Request.Context())
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, links)
}
