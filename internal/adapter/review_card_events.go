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

// HandleReviewCard 记录评价卡片的分类事实，并把该卡片解析出的自动化任务交给自动化中心。
// fact 是引擎解析出的非敏感分类事实；fact.BuyerReviewed 为 false 时该卡片不能证明买家已评价，
// 任务只可能是“买家确认收货”带来的订单完成事实（task 也可能为空，例如本账号评价买家）。
// 事实写入失败必须上抛，避免评价事实与自动化结论静默不一致。
func (a *Adapter) HandleReviewCard(ctx context.Context, fact engine.ReviewCardFact, task *automation.Task) error {
	if a == nil || a.store == nil || a.store.OrderReviewFacts == nil {
		return errors.New("评价事实仓储未初始化")
	}
	// record 是待持久化的评价事实；识别结果由“是否证明买家完成评价”决定，而不是由任务是否为空决定，
	// 因为买家确认收货卡片会携带订单完成任务，却仍然没有证明买家评价。
	record := db.OrderReviewFact{
		CookieID: fact.AccountID, OrderID: fact.OrderID, ItemID: fact.ItemID, ChatID: fact.ChatID, BuyerID: fact.BuyerID,
		StageKey: fact.StageKey, StageCode: fact.StageCode, Actor: fact.Actor,
		ConfirmWithReceipt: fact.ConfirmWithReceipt, FactKey: fact.FactKey,
		Source:     db.ReviewFactSourceWS,
		OccurredAt: time.UnixMilli(fact.OccurredAt).UTC().Format(time.RFC3339Nano),
	}
	if fact.BuyerReviewed {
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

// reviewFactUnrecognizedReason 说明评价卡片为什么没有被判定为“买家已完成评价”，便于人工核对与后续补发。
// 买家确认收货卡片是线上最常见的误发来源：它在买家未评价时也会推送，因此必须给出独立原因码。
func reviewFactUnrecognizedReason(fact engine.ReviewCardFact) string {
	switch {
	case fact.ConfirmWithReceipt:
		return "receipt_confirmed_without_review"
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
