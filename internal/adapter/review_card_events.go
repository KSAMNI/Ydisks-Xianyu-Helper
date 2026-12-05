package adapter

import (
	"context"
	"errors"
	"strings"
	"time"

	"xianyu-go/internal/automation"
	"xianyu-go/internal/db"
	"xianyu-go/internal/engine"
	"xianyu-go/internal/reviewcard"
)

// HandleReviewCard 记录评价卡片的分类事实，并在买家完成评价时把任务交给自动化中心。
// fact 是引擎解析出的非敏感分类事实；task 为空表示该卡片不能证明买家已评价（例如本账号评价买家）。
// 事实写入失败必须上抛，避免评价事实与自动化结论静默不一致。
func (a *Adapter) HandleReviewCard(ctx context.Context, fact engine.ReviewCardFact, task *automation.Task) error {
	if a == nil || a.store == nil || a.store.OrderReviewFacts == nil {
		return errors.New("评价事实仓储未初始化")
	}
	// record 是待持久化的评价事实；识别结果由是否存在可执行任务决定。
	record := db.OrderReviewFact{
		CookieID: fact.AccountID, OrderID: fact.OrderID, ItemID: fact.ItemID, ChatID: fact.ChatID, BuyerID: fact.BuyerID,
		StageKey: fact.StageKey, StageCode: fact.StageCode, Actor: fact.Actor,
		ConfirmWithReceipt: fact.ConfirmWithReceipt, FactKey: fact.FactKey,
		Source:     db.ReviewFactSourceWS,
		OccurredAt: time.UnixMilli(fact.OccurredAt).UTC().Format(time.RFC3339Nano),
	}
	if task != nil {
		record.Outcome = db.ReviewFactOutcomeRecorded
	} else {
		record.Outcome = db.ReviewFactOutcomeUnrecognized
		record.Reason = reviewFactUnrecognizedReason(fact)
	}
	// recordErr 保存评价事实写入错误；失败必须上抛，不能静默丢弃分类结论。
	if _, recordErr := a.store.OrderReviewFacts.Record(ctx, record); recordErr != nil {
		return recordErr
	}
	if task == nil || a.automation == nil {
		return nil
	}
	return a.automation.HandleTask(ctx, *task)
}

// reviewFactUnrecognizedReason 说明评价卡片为什么没有进入自动化，便于人工核对与后续补发。
func reviewFactUnrecognizedReason(fact engine.ReviewCardFact) string {
	switch {
	case strings.TrimSpace(fact.StageKey) == "":
		return "missing_business_key"
	case fact.Actor == string(reviewcard.ActorSeller):
		return "seller_rated_buyer"
	case strings.TrimSpace(fact.Actor) == "":
		return "unknown_review_actor"
	default:
		return "no_automation_task"
	}
}
