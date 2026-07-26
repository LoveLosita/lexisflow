package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// =============================================================================
// StatsService 单元测试
//
// 复用 post_service_test.go 中的 mockPostRepository，不重复定义 mock（遵循 DRY）。
// StatsService 不依赖缓存（管理端实时性要求），构造只需 postRepo。
// =============================================================================

// newStatsServiceForTest 用统一的 mock 依赖构造 StatsService，减少测试重复代码。
func newStatsServiceForTest(postRepo *mockPostRepository) StatsService {
	return NewStatsService(postRepo)
}

// monthBounds 返回本月与上月的时间区间，供测试构造数据使用。
//   - thisMonthStart, thisMonthEnd：[本月1日, 下月1日)
//   - lastMonthStart：上月1日
//
// 与 statsService.Overview 内部计算口径一致，保证测试数据落点正确。
func monthBounds(t time.Time) (thisMonthStart, thisMonthEnd, lastMonthStart time.Time) {
	loc := t.Location()
	thisMonthStart = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	thisMonthEnd = thisMonthStart.AddDate(0, 1, 0)
	lastMonthStart = thisMonthStart.AddDate(0, -1, 0)
	return
}

// --- Overview 测试 ---

func TestStatsService_Overview_Success(t *testing.T) {
	// Scenario：混合存量（已发布/草稿/本月新增/上月新增），验证四个绝对值与趋势方向
	postRepo := newMockPostRepository()
	svc := newStatsServiceForTest(postRepo)

	now := time.Now()
	thisStart, thisEnd, lastStart := monthBounds(now)

	// 历史文章（CreatedAt 在更早，非本月非上月）
	hist := now.AddDate(0, -3, 0)
	// 本月新增：2 已发布 + 1 草稿
	postRepo.posts[1] = &model.Post{ID: 1, Status: "published", CreatedAt: thisStart.Add(24 * time.Hour)}
	postRepo.posts[2] = &model.Post{ID: 2, Status: "published", CreatedAt: thisStart.Add(48 * time.Hour)}
	postRepo.posts[3] = &model.Post{ID: 3, Status: "draft", CreatedAt: thisStart.Add(72 * time.Hour)}
	// 上月新增：1 已发布 + 1 草稿
	postRepo.posts[4] = &model.Post{ID: 4, Status: "published", CreatedAt: lastStart.Add(24 * time.Hour)}
	postRepo.posts[5] = &model.Post{ID: 5, Status: "draft", CreatedAt: lastStart.Add(48 * time.Hour)}
	// 历史存量（更早）
	postRepo.posts[6] = &model.Post{ID: 6, Status: "published", CreatedAt: hist}
	postRepo.posts[7] = &model.Post{ID: 7, Status: "draft", CreatedAt: hist}

	// 确保本月/上月边界正确（thisEnd 不应计入本月）
	postRepo.posts[8] = &model.Post{ID: 8, Status: "published", CreatedAt: thisEnd} // 下月1日，不计入本月

	ov, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 绝对值：total=8, published=5 (1,2,4,6,8), draft=3 (3,5,7), thisMonthNew=3 (1,2,3)
	if ov.TotalPosts != 8 {
		t.Errorf("expected total 8, got %d", ov.TotalPosts)
	}
	if ov.PublishedPosts != 5 {
		t.Errorf("expected published 5, got %d", ov.PublishedPosts)
	}
	if ov.DraftPosts != 3 {
		t.Errorf("expected draft 3, got %d", ov.DraftPosts)
	}
	if ov.ThisMonthNew != 3 {
		t.Errorf("expected this_month_new 3, got %d", ov.ThisMonthNew)
	}

	// 趋势：total 上月存量 = 8 - 3 = 5，current 8 → up
	if ov.Trends.Total.Direction != "up" {
		t.Errorf("expected total trend up, got %s", ov.Trends.Total.Direction)
	}
	// published 上月存量 = 5 - 2 = 3，current 5 → up
	if ov.Trends.Published.Direction != "up" {
		t.Errorf("expected published trend up, got %s", ov.Trends.Published.Direction)
	}
	// draft 上月存量 = 3 - 1 = 2，current 3 → up
	if ov.Trends.Draft.Direction != "up" {
		t.Errorf("expected draft trend up, got %s", ov.Trends.Draft.Direction)
	}
	// this_month：current 3 vs last 2 → up
	if ov.Trends.ThisMonth.Direction != "up" {
		t.Errorf("expected this_month trend up, got %s", ov.Trends.ThisMonth.Direction)
	}
}

func TestStatsService_Overview_Empty(t *testing.T) {
	// Scenario：无文章时全部为 0，趋势 flat
	postRepo := newMockPostRepository()
	svc := newStatsServiceForTest(postRepo)

	ov, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ov.TotalPosts != 0 || ov.PublishedPosts != 0 || ov.DraftPosts != 0 || ov.ThisMonthNew != 0 {
		t.Errorf("expected all zeros for empty repo, got %+v", ov)
	}
	// 全为 0 时趋势 flat
	if ov.Trends.Total.Direction != "flat" || ov.Trends.Total.Percent != 0 {
		t.Errorf("expected total flat/0, got %s/%d", ov.Trends.Total.Direction, ov.Trends.Total.Percent)
	}
	if ov.Trends.ThisMonth.Direction != "flat" || ov.Trends.ThisMonth.Percent != 0 {
		t.Errorf("expected this_month flat/0, got %s/%d", ov.Trends.ThisMonth.Direction, ov.Trends.ThisMonth.Percent)
	}
}

func TestStatsService_Overview_TrendDown(t *testing.T) {
	// Scenario：本月新增 < 上月新增，direction=down
	postRepo := newMockPostRepository()
	svc := newStatsServiceForTest(postRepo)

	now := time.Now()
	thisStart, _, lastStart := monthBounds(now)

	// 本月 1 篇，上月 4 篇（均 published）
	postRepo.posts[1] = &model.Post{ID: 1, Status: "published", CreatedAt: thisStart.Add(24 * time.Hour)}
	postRepo.posts[2] = &model.Post{ID: 2, Status: "published", CreatedAt: lastStart.Add(24 * time.Hour)}
	postRepo.posts[3] = &model.Post{ID: 3, Status: "published", CreatedAt: lastStart.Add(48 * time.Hour)}
	postRepo.posts[4] = &model.Post{ID: 4, Status: "published", CreatedAt: lastStart.Add(72 * time.Hour)}
	postRepo.posts[5] = &model.Post{ID: 5, Status: "published", CreatedAt: lastStart.Add(96 * time.Hour)}

	ov, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// this_month：current 1 vs last 4 → down
	if ov.Trends.ThisMonth.Direction != "down" {
		t.Errorf("expected this_month trend down, got %s", ov.Trends.ThisMonth.Direction)
	}
	// percent = round((1-4)/4*100) = round(-75) = -75
	if ov.Trends.ThisMonth.Percent != -75 {
		t.Errorf("expected this_month percent -75, got %d", ov.Trends.ThisMonth.Percent)
	}
}

func TestStatsService_Overview_TrendFlat(t *testing.T) {
	// Scenario：本月新增 == 上月新增，direction=flat
	postRepo := newMockPostRepository()
	svc := newStatsServiceForTest(postRepo)

	now := time.Now()
	thisStart, _, lastStart := monthBounds(now)

	// 本月 2 篇，上月 2 篇
	postRepo.posts[1] = &model.Post{ID: 1, Status: "published", CreatedAt: thisStart.Add(24 * time.Hour)}
	postRepo.posts[2] = &model.Post{ID: 2, Status: "published", CreatedAt: thisStart.Add(48 * time.Hour)}
	postRepo.posts[3] = &model.Post{ID: 3, Status: "published", CreatedAt: lastStart.Add(24 * time.Hour)}
	postRepo.posts[4] = &model.Post{ID: 4, Status: "published", CreatedAt: lastStart.Add(48 * time.Hour)}

	ov, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// this_month：current 2 vs last 2 → flat
	if ov.Trends.ThisMonth.Direction != "flat" {
		t.Errorf("expected this_month trend flat, got %s", ov.Trends.ThisMonth.Direction)
	}
	if ov.Trends.ThisMonth.Percent != 0 {
		t.Errorf("expected this_month percent 0, got %d", ov.Trends.ThisMonth.Percent)
	}
}

func TestStatsService_Overview_TrendLastMonthZero(t *testing.T) {
	// Scenario：上月为 0，本月 > 0 → up/100（避免除零）
	postRepo := newMockPostRepository()
	svc := newStatsServiceForTest(postRepo)

	now := time.Now()
	thisStart, _, _ := monthBounds(now)

	// 仅本月 3 篇，上月无
	postRepo.posts[1] = &model.Post{ID: 1, Status: "published", CreatedAt: thisStart.Add(24 * time.Hour)}
	postRepo.posts[2] = &model.Post{ID: 2, Status: "draft", CreatedAt: thisStart.Add(48 * time.Hour)}
	postRepo.posts[3] = &model.Post{ID: 3, Status: "published", CreatedAt: thisStart.Add(72 * time.Hour)}

	ov, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// this_month：current 3 vs last 0 → up/100
	if ov.Trends.ThisMonth.Direction != "up" {
		t.Errorf("expected this_month trend up (last=0), got %s", ov.Trends.ThisMonth.Direction)
	}
	if ov.Trends.ThisMonth.Percent != 100 {
		t.Errorf("expected this_month percent 100 (last=0), got %d", ov.Trends.ThisMonth.Percent)
	}
	// total：current 3 vs last存量 = 3 - 3 = 0 → up/100
	if ov.Trends.Total.Direction != "up" {
		t.Errorf("expected total trend up (last=0), got %s", ov.Trends.Total.Direction)
	}
	if ov.Trends.Total.Percent != 100 {
		t.Errorf("expected total percent 100 (last=0), got %d", ov.Trends.Total.Percent)
	}
}

func TestStatsService_Overview_CountByStatusError(t *testing.T) {
	// Scenario：CountByStatus 失败时返回错误
	postRepo := newMockPostRepository()
	postRepo.countByStatusErr = errors.New("db down")
	svc := newStatsServiceForTest(postRepo)

	_, err := svc.Overview(context.Background())
	if err == nil {
		t.Fatal("expected error when CountByStatus fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped countByStatusErr, got %v", err)
	}
}

func TestStatsService_Overview_CountCreatedBetweenError(t *testing.T) {
	// Scenario：CountCreatedBetweenByStatus 失败时返回错误
	postRepo := newMockPostRepository()
	postRepo.countCreatedBetweenErr = errors.New("db down")
	svc := newStatsServiceForTest(postRepo)

	_, err := svc.Overview(context.Background())
	if err == nil {
		t.Fatal("expected error when CountCreatedBetweenByStatus fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped countCreatedBetweenErr, got %v", err)
	}
}

// --- calcTrend 单元测试 ---

func TestCalcTrend(t *testing.T) {
	// Scenario：覆盖 calcTrend 的所有分支
	cases := []struct {
		name       string
		current    int64
		last       int64
		wantDir    string
		wantPct    int
	}{
		{"both zero", 0, 0, "flat", 0},
		{"last zero current positive", 5, 0, "up", 100},
		{"equal", 10, 10, "flat", 0},
		{"up 100%", 20, 10, "up", 100},
		{"up 50%", 15, 10, "up", 50},
		{"up 33%", 4, 3, "up", 33},       // round(33.33) = 33
		{"up 67%", 5, 3, "up", 67},       // round(66.67) = 67
		{"down 50%", 5, 10, "down", -50},
		{"down 75%", 1, 4, "down", -75},
		{"down 100%", 0, 5, "down", -100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := calcTrend(c.current, c.last)
			if got.Direction != c.wantDir {
				t.Errorf("calcTrend(%d, %d) direction = %s, want %s",
					c.current, c.last, got.Direction, c.wantDir)
			}
			if got.Percent != c.wantPct {
				t.Errorf("calcTrend(%d, %d) percent = %d, want %d",
					c.current, c.last, got.Percent, c.wantPct)
			}
		})
	}
}
