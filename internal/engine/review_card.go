package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"xianyu-go/internal/automation"
	"xianyu-go/internal/reviewcard"
)

// reviewCardRecorder 是可选的评价卡片处理端口：记录评价分类事实，并在买家完成评价时触发自动化。
// 旧 Handler 实现不必承担该能力；未实现时引擎退化为只触发自动化，不写评价事实。
type reviewCardRecorder interface {
	// HandleReviewCard 保存评价分类事实；task 非空时由实现方交给自动化中心。
	HandleReviewCard(ctx context.Context, fact ReviewCardFact, task *automation.Task) error
}

// ReviewCardFact 是引擎交给业务层的评价卡片分类事实，不含 Cookie、Token 或消息正文。
type ReviewCardFact struct {
	// AccountID 是收到该卡片的账号标识。
	AccountID string
	// OrderID 是卡片指向的订单号；无法解析时为空。
	OrderID string
	// ItemID 是卡片指向的商品标识；无法解析时为空。
	ItemID string
	// ChatID 是卡片所属会话标识；无法解析时为空。
	ChatID string
	// BuyerID 是卡片携带的买家平台标识；无法解析时为空。
	BuyerID string
	// StageKey 是命中的平台评价业务键，例如 BUYER_RATE_SELLER。
	StageKey string
	// StageCode 是业务键前的平台阶段码，例如 10、20。
	StageCode string
	// Actor 是完成评价的一方：buyer、seller、both 或空字符串（无法区分）。
	Actor string
	// ConfirmWithReceipt 表示该卡片是买家确认收货卡片；它只证明订单完成，不证明买家已完成评价。
	ConfirmWithReceipt bool
	// BuyerReviewed 表示该卡片已经证明买家本人完成评价，是评价赠品唯一的触发依据。
	BuyerReviewed bool
	// FactKey 是本次卡片的稳定去重键，不含任何凭证。
	FactKey string
	// OccurredAt 是本地接纳该卡片的 Unix 毫秒时间。
	OccurredAt int64
}

// handleReviewCard 处理平台评价系统卡片：先写入聊天记录，再记录评价事实并在买家完成评价时触发自动化。
// ctx 来自账号生命周期；decrypted 是已解密报文；review 是同一报文的分类结果；observedAt 是本地接纳时间。
// 聊天入库失败只记录日志，不得阻断评价事实与自动化；评价事实写入失败由实现方返回错误，由调用方记录。
func (d *messageDispatcher) handleReviewCard(ctx context.Context, decrypted map[string]any, review reviewcard.Stage, observedAt int64) {
	// task 是统一入口解析出的自动化任务；只有买家完成评价（含互评完成）时才非空。
	task := automation.ExtractTaskFromWS(d.cookieID, d.currentCookie(), decrypted)
	// handler 是当前账号的业务处理器；缺失时不产生任何持久化副作用。
	handler := d.currentHandler()
	if handler == nil {
		return
	}
	// message 是写入聊天记录的系统卡片；构造失败说明报文缺少可展示文案，只跳过展示。
	if message := extractReviewCardMessage(decrypted, d.cookieID, d.currentCookie(), review); message != nil {
		message.ObservedAt = observedAt
		// err 保存评价卡片入库错误；失败只记录日志，不阻断后续事实记录与自动化。
		if err := handler.HandleChatMessage(ctx, *message); err != nil {
			d.logger.WarnContext(ctx, "评价卡片入库失败", "err", err, "chat_id", message.ChatID, "stage", review.Key)
		}
	}
	// recorder 是评价事实记录端口；未实现时退化为只触发自动化，保持旧集成兼容。
	// fact 是本次卡片的分类事实；交易标识优先取自动化任务已解析出的字段。
	fact := ReviewCardFact{
		AccountID: d.cookieID, StageKey: review.Key, StageCode: review.Code, Actor: string(review.Actor),
		ConfirmWithReceipt: review.ConfirmWithReceipt, BuyerReviewed: review.TriggersBuyerGift(), OccurredAt: observedAt,
		FactKey: reviewCardFactKey(d.cookieID, decrypted, review),
	}
	if task != nil {
		fact.OrderID, fact.ItemID, fact.ChatID, fact.BuyerID = task.OrderID, task.ItemID, task.ChatID, task.BuyerID
	}
	// recorder、supported 保存当前处理器是否实现评价事实端口；未实现时退化为只触发自动化。
	recorder, supported := handler.(reviewCardRecorder)
	if !supported {
		if task != nil {
			// err 保存旧集成直接触发自动化的错误；只记录日志，避免影响 WS 接收循环。
			if err := handler.HandleSystemEvent(ctx, *task); err != nil {
				d.logger.ErrorContext(ctx, "处理评价自动化事件失败", "err", err)
			}
		}
		return
	}
	// err 保存评价事实记录错误；失败说明事实与自动化结论可能不一致，必须记录。
	if err := recorder.HandleReviewCard(ctx, fact, task); err != nil {
		d.logger.ErrorContext(ctx, "记录评价事实失败", "err", err, "stage", review.Key)
	}
}

// reviewCardFactKey 生成评价事实的稳定去重键：优先使用平台消息标识，缺失时对脱敏事实取摘要。
// accountID、decrypted 与 review 只参与键计算，不会写入日志或数据库正文。
func reviewCardFactKey(accountID string, decrypted map[string]any, review reviewcard.Stage) string {
	// messageID 是平台消息标识，同一卡片重复推送时保持不变。
	if messageID := extractMessageID(decrypted); messageID != "" {
		return "ws:" + review.Key + ":" + messageID
	}
	// session 是缺少消息标识时的会话兜底事实，允许为空。
	session := ""
	// m1、ok 是平台聊天信封主体及其类型判断结果；缺失时无法取得会话标识。
	if m1, ok := decrypted["1"].(map[string]any); ok {
		session = toString(m1["2"])
	}
	// digest 保存账号、业务键、会话与平台时间的脱敏指纹，保证同一卡片得到同一键。
	digest := sha256.Sum256([]byte(strings.Join([]string{accountID, review.Key, review.Code, session, toString(decrypted["5"])}, "|")))
	return "ws:" + review.Key + ":" + hex.EncodeToString(digest[:])
}
