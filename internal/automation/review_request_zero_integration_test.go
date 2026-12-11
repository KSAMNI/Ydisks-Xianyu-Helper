package automation

import (
	"testing"
	"time"
	"xianyu-go/internal/db"
)

// TestReviewRequestZeroIntegration 用 t 验证显式零的配置、旧键优先级及下一轮调度资格，不调用平台。
func TestReviewRequestZeroIntegration(t *testing.T) {
	// cases 列出默认、零、非法及历史字段覆盖策略。
	cases := []struct {
		// raw 是原始 JSON，after、repeat 是预期首次与重复小时数。
		raw           string
		after, repeat int
	}{
		{`{}`, 72, 24},
		{`{"after_shipped_hours":0,"repeat_interval_hours":0}`, 0, 0},
		{`{"after_shipped_hours":"0","repeat_interval_hours":"0"}`, 0, 0},
		{`{"after_shipped_hours":0,"first_delay_hours":2}`, 2, 24},
		{`{"after_shipped_hours":2,"first_delay_hours":0}`, 0, 24},
		{`{"after_shipped_hours":"","repeat_interval_hours":-1}`, 72, 24},
		{`{"after_shipped_hours":0.5}`, 72, 24},
	}
	// scenario 是单项配置策略，未修改原有最大次数与时间窗。
	for _, scenario := range cases {
		// cfg 是实际解析的等待策略。
		cfg := parseReviewRuleConfig(scenario.raw)
		if cfg.AfterShippedHours != scenario.after || cfg.RepeatIntervalHours != scenario.repeat {
			t.Fatalf("配置 %s 等待策略=%+v", scenario.raw, cfg)
		}
	}
	// order 是刚发货的本地订单，零小时应在下一次扫描中满足等待条件。
	order := db.Order{ShippedAt: time.Now().UTC().Add(-time.Second).Format(time.RFC3339)}
	// rule 是显式零等待规则，仍经过原最大次数与回溯窗口校验。
	rule := db.AutomationRule{ConfigJSON: `{"after_shipped_hours":0}`}
	if !reviewRequestRuleDue(order, rule) {
		t.Fatal("显式零小时未获得下一轮求评价资格")
	}
}

// TestPendingShipSeenSetSameClockTick 用 t 验证同刻度观测只保留实际在本轮候选集合中的订单。
func TestPendingShipSeenSetSameClockTick(t *testing.T) {
	// scheduler、tick 提供独立观测表与固定同刻度时钟。
	scheduler, tick := &Scheduler{}, time.Unix(100, 0)
	scheduler.observePendingShip("present", tick)
	scheduler.observePendingShip("absent", tick)
	scheduler.pruneUnseenPendingShip(tick, map[string]struct{}{"present": {}})
	scheduler.pendingShipMu.Lock()
	defer scheduler.pendingShipMu.Unlock()
	if len(scheduler.pendingShipObserved) != 1 {
		t.Fatalf("同刻度缺席记录未清除: %d", len(scheduler.pendingShipObserved))
	}
	// present 表示实际候选仍被保留，不能重置其首次观测窗口。
	if _, present := scheduler.pendingShipObserved["present"]; !present {
		t.Fatal("当前候选被误清除")
	}
}
