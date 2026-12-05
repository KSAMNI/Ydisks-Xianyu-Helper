package chat

import (
	"strings"

	"xianyu-go/internal/reviewcard"
)

// reviewClassification 返回写入聊天消息的评价分类文本（完成方与业务键）。
// messageType 是平台消息类型，只有系统卡片才可能携带评价分类；
// reviewActor 与 reviewStage 是调用方已解析出的分类，显式提供时优先使用；raw 是原始载荷，用于兜底解析。
// 非评价卡片返回两个空字符串，调用方据此保持普通系统消息样式。
func reviewClassification(messageType, reviewActor, reviewStage string, raw map[string]any) (string, string) {
	// review 保存评价卡片的分类结果；调用方显式提供时优先使用，否则从原始载荷解析。
	review := reviewcard.Stage{
		Actor:    reviewcard.Actor(strings.TrimSpace(reviewActor)),
		Key:      strings.TrimSpace(reviewStage),
		IsReview: strings.TrimSpace(reviewStage) != "",
	}
	if messageType == "system" && review.Key == "" {
		review = reviewcard.FromRaw(raw)
	}
	if !review.IsReview {
		return "", ""
	}
	return string(review.Actor), review.Key
}
