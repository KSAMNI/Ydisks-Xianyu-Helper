package chat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// conversationUnreadCount 为 s 的 accountID/chatID 将 conv 平台红点与本地消息对齐；ctx 控制读取。
// peerID 是会话对端，last/summary 是平台末条消息；返回不超过平台红点的用户未读数，系统消息不计入。
func (s *Service) conversationUnreadCount(ctx context.Context, accountID, chatID, peerID string, conv, last map[string]any, summary string) int {
	// official 是平台会话红点上限，负数或零统一无未读。
	official := int(int64Value(conv["redPoint"]))
	if official <= 0 {
		return 0
	}
	// local、readErr 是本地真实用户未读数量与读取结果，失败继续兼容平台红点。
	if local, readErr := s.repository.CountUnreadUserMessages(ctx, accountID, chatID); readErr == nil && local > 0 {
		if local > official {
			return official
		}
		return local
	}
	if !historyMessageIsSystem(last, summary) {
		return official
	}
	if strings.TrimSuffix(strings.TrimSpace(peerID), "@goofish") == "1400" {
		return 0
	}
	// systemUnread 是末条系统消息占用的红点份额，字段缺失时保守扣除一条未读。
	systemUnread := int(int64Value(last["unreadCount"]))
	// readStatus 是末条消息已读状态，2 表示已读，不额外扣除。
	readStatus := int64Value(last["readStatus"])
	if systemUnread <= 0 && readStatus != 2 {
		systemUnread = 1
	}
	if systemUnread > official {
		systemUnread = official
	}
	return official - systemUnread
}

// historyMessageIsSystem 读取 last 的系统身份和编码卡片，以 summary 兼容旧消息；返回是否不应制造用户红点。
func historyMessageIsSystem(last map[string]any, summary string) bool {
	// extension 是平台末条消息的扩展身份容器。
	extension := mapValue(last["extension"])
	// senderID 是协议发送方身份，供系统账号分类使用。
	senderID := cleanNilString(extension["senderUserId"])
	// content 是仅在当前分类调用使用的解码卡片，解码失败保持空对象。
	content := map[string]any{}
	// contentMap、hasContent 是平台自定义内容容器与类型判定。
	if contentMap, hasContent := last["content"].(map[string]any); hasContent {
		// custom、hasCustom 是编码卡片容器与类型判定。
		if custom, hasCustom := contentMap["custom"].(map[string]any); hasCustom {
			// encoded 是临时 Base64 卡片，不进入日志或通知。
			if encoded := cleanNilString(custom["data"]); encoded != "" {
				// raw、decodeErr 是解码字节与结果，失败使用既有摘要兜底。
				if raw, decodeErr := base64.StdEncoding.DecodeString(encoded); decodeErr == nil {
					_ = json.Unmarshal(raw, &content)
				}
			}
		}
	}
	return isOfficialSystemMessage(content, senderID, summary)
}
