package engine

import (
	"strings"

	"xianyu-go/internal/reviewcard"
	"xianyu-go/internal/xianyu/protocol"
)

// extractNoticeChatMessage 用平台通知字段构造一条聊天消息；text 是调用方选定的展示正文。
// 系统卡片与普通聊天共用该构造过程，保证会话、发送者、商品和幂等键的解析口径一致。
func extractNoticeChatMessage(m1, m10, decrypted map[string]any, accountID, cookieStr, text string) *ChatMessage {
	// chatID 用于本次流程后续判断的聊天ID
	chatID := toString(m1["2"])
	// chat_id 形如 "47983389096@goofish"，去掉后缀。
	if i := strings.Index(chatID, "@"); i >= 0 {
		chatID = chatID[:i]
	}
	// senderUserID 保存经兼容字段归一后的发送者身份。
	senderUserID := extractChatSenderUserIDFromMaps(m1, m10)
	if isSelfUserID(senderUserID, protocol.TransCookies(cookieStr)["unb"]) {
		// 官方客户端会通过同一 WebSocket 回显本账号发出的消息；它仅表示投递观察，
		// 并非买家新输入，绝不能进入自动回复链。
		return nil
	}
	// senderName 保存发送者展示名称，字段缺失时由提醒标题补齐。
	senderName, _ := m10["senderNick"].(string)
	if strings.TrimSpace(senderName) == "" {
		senderName, _ = m10["reminderTitle"].(string)
	}
	// reminderURL 用于本次流程后续判断的reminderURL
	reminderURL, _ := m10["reminderUrl"].(string)
	// itemID 用于本次流程后续判断的商品ID
	itemID := extractItemID(reminderURL)
	return &ChatMessage{
		AccountID:    accountID,
		CookieStr:    cookieStr,
		ChatID:       chatID,
		SenderUserID: senderUserID,
		SenderName:   senderName,
		Text:         text,
		MessageID:    extractMessageID(decrypted),
		ItemID:       itemID,
		Raw:          decrypted,
	}
}

// extractReviewCardMessage 把平台评价卡片构造成一条系统聊天消息，并带上“谁完成了评价”的分类。
// decrypted 是已解密平台帧；review 是同一报文的评价分类结果；无法构造可展示消息时返回 nil。
func extractReviewCardMessage(decrypted map[string]any, accountID, cookieStr string, review reviewcard.Stage) *ChatMessage {
	// m1 保存平台聊天信封主体；ok 表示帧是否具备顶层结构。
	m1, ok := decrypted["1"].(map[string]any)
	if !ok {
		return nil
	}
	// m10 保存消息展示扩展；新版信封把通知字段放在 4，因此缺失时再取一次。
	m10, _ := m1["10"].(map[string]any)
	if m10 == nil {
		m10, _ = decrypted["4"].(map[string]any)
	}
	if m10 == nil {
		return nil
	}
	// text 是卡片展示正文；业务键齐全但缺少提醒文案时按标题或详情兜底。
	text, _ := m10["reminderContent"].(string)
	if strings.TrimSpace(text) == "" {
		text, _ = m10["reminderTitle"].(string)
	}
	if strings.TrimSpace(text) == "" {
		text, _ = m10["detailNotice"].(string)
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	// message 是构造出的系统卡片消息；分类字段随后写入，供前端显示评价方向。
	message := extractNoticeChatMessage(m1, m10, decrypted, accountID, cookieStr, text)
	if message == nil {
		return nil
	}
	message.ReviewActor = string(review.Actor)
	message.ReviewStage = review.Key
	return message
}
