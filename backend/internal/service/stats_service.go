package service

import (
	"context"
	"math"
	"time"

	"github.com/LoveLosita/lexisflow/internal/repository"
)

// StatsService 定义仪表盘统计业务逻辑接口。
//
// 依赖 repository.PostRepository 一个抽象，具体实现由 fx 装配阶段注入。
// 不走缓存（spec 缓存策略章节明确将 /api/admin/* 列入"不缓存"清单，
// 管理端实时性要求高）。
type StatsService interface {
	// Overview 返回仪表盘统计概览：四个绝对值（总数/已发布/草稿/本月新增）
	// 与四个趋势项（对比上月同口径数据）。
	Overview(ctx context.Context) (*StatsOverview, error)
}

type statsService struct {
	postRepo repository.PostRepository
}

// NewStatsService 构造一个 StatsService 实现。
func NewStatsService(postRepo repository.PostRepository) StatsService {
	return &statsService{postRepo: postRepo}
}

// Overview 返回仪表盘统计概览（不走缓存）。
//
// 趋势对比口径（统一为"当前存量 vs 上月底存量"）：
//   - total：当前总数 vs (当前总数 - 本月新增)，本月新增按 created_at 在本月且不分状态
//   - published：当前已发布数 vs (当前已发布数 - 本月新增的已发布)
//   - draft：当前草稿数 vs (当前草稿数 - 本月新增的草稿)
//   - this_month：本月新增 vs 上月新增（均按 created_at，不分状态）
//
// "本月"指当月 1 日 00:00 至现在所在月份的末尾（[thisMonthStart, thisMonthEnd)）；
// "上月"指 [lastMonthStart, thisMonthStart)。用半开区间避免月末边界歧义。
//
// 趋势规则（见 StatsTrend）：上月为 0 时 direction=up、percent=100（避免除零）；
// 当前与上月均为 0 时为 flat。percent 用四舍五入取整（math.Round → int），保留正负号。
func (s *statsService) Overview(ctx context.Context) (*StatsOverview, error) {
	now := time.Now()
	loc := now.Location()
	thisMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	thisMonthEnd := thisMonthStart.AddDate(0, 1, 0)
	lastMonthStart := thisMonthStart.AddDate(0, -1, 0)

	// 存量统计
	total, err := s.postRepo.CountByStatus(ctx, "")
	if err != nil {
		return nil, err
	}
	published, err := s.postRepo.CountByStatus(ctx, "published")
	if err != nil {
		return nil, err
	}
	draft, err := s.postRepo.CountByStatus(ctx, "draft")
	if err != nil {
		return nil, err
	}

	// 本月新增（含按状态细分）
	thisMonthNew, err := s.postRepo.CountCreatedBetweenByStatus(ctx, thisMonthStart, thisMonthEnd, "")
	if err != nil {
		return nil, err
	}
	thisMonthPublishedNew, err := s.postRepo.CountCreatedBetweenByStatus(ctx, thisMonthStart, thisMonthEnd, "published")
	if err != nil {
		return nil, err
	}
	thisMonthDraftNew, err := s.postRepo.CountCreatedBetweenByStatus(ctx, thisMonthStart, thisMonthEnd, "draft")
	if err != nil {
		return nil, err
	}

	// 上月新增（不分状态，用于 this_month 趋势对比）
	lastMonthNew, err := s.postRepo.CountCreatedBetweenByStatus(ctx, lastMonthStart, thisMonthStart, "")
	if err != nil {
		return nil, err
	}

	// 趋势：上月存量 = 当前存量 - 本月新增（同口径）
	trends := StatsOverviewTrends{
		Total:     calcTrend(total, total-thisMonthNew),
		Published: calcTrend(published, published-thisMonthPublishedNew),
		Draft:     calcTrend(draft, draft-thisMonthDraftNew),
		ThisMonth: calcTrend(thisMonthNew, lastMonthNew),
	}

	return &StatsOverview{
		TotalPosts:     uint64(total),
		PublishedPosts: uint64(published),
		DraftPosts:     uint64(draft),
		ThisMonthNew:   uint64(thisMonthNew),
		Trends:         trends,
	}, nil
}

// calcTrend 计算本月（current）vs 上月（last）的趋势。
//
// direction：current > last = up，< last = down，== last = flat。
// percent：(current - last) / last * 100，四舍五入取整（math.Round → int），保留正负号；flat 时为 0。
// last == 0 时：current 也为 0 → flat（无变化）；current > 0 → up + 100（避免除零）。
func calcTrend(current, last int64) StatsTrend {
	if last == 0 {
		if current == 0 {
			return StatsTrend{Direction: "flat", Percent: 0}
		}
		return StatsTrend{Direction: "up", Percent: 100}
	}
	if current == last {
		return StatsTrend{Direction: "flat", Percent: 0}
	}
	percent := int(math.Round(float64(current-last) / float64(last) * 100))
	if current > last {
		return StatsTrend{Direction: "up", Percent: percent}
	}
	return StatsTrend{Direction: "down", Percent: percent}
}
