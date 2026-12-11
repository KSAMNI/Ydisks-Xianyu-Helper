package chat

import (
	"context"
	"fmt"
	"strings"

	"xianyu-go/internal/db"
)

// siblingChatRepository 只读取同用户兄弟账号的本地会话，不读取账号凭证或请求平台。
type siblingChatRepository interface {
	// ListSiblingSessionsByChatID 按 accountID 的管理用户和 chatID 限定兄弟会话，ctx 控制取消。
	ListSiblingSessionsByChatID(ctx context.Context, accountID, chatID string) ([]db.ChatSession, error)
}

// normalizePlatformUserID 将 value 的协议后缀去除；缺失平台身份返回空串，不能作为归属证据。
func normalizePlatformUserID(value string) string {
	if strings.TrimSpace(value) == "<nil>" {
		return ""
	}
	return strings.Split(strings.TrimSpace(value), "@")[0]
}

// rejectForeignSiblingChat 核验 s 中 accountID 本次认领的 chatID；accountUserID 和 peerUserID 是平台身份。
// 兄弟会话对端为本账号时属于互拍，必须放行；读取或隐藏失败返回错误，禁止错误时继续串写。
// 返回 rejected 表示已拒绝并隐藏本账号脏副本，ctx 仅控制本地读写，不新增平台请求。
func (s *Service) rejectForeignSiblingChat(ctx context.Context, accountID, accountUserID, chatID, peerUserID string) (bool, error) {
	// selfID、peerID 是本账号和本次会话对端的可比较平台身份。
	selfID, peerID := normalizePlatformUserID(accountUserID), normalizePlatformUserID(peerUserID)
	if selfID == "" || peerID == "" || strings.TrimSpace(chatID) == "" {
		return false, nil
	}
	// repository、supported 是生产仓储的同用户查询能力；旧隔离测试替身无需实现。
	repository, supported := s.repository.(siblingChatRepository)
	if !supported {
		return false, nil
	}
	// siblings、readErr 是同用户兄弟会话快照与读取错误，读取失败不允许继续落库。
	siblings, readErr := repository.ListSiblingSessionsByChatID(ctx, accountID, chatID)
	if readErr != nil {
		return false, fmt.Errorf("核对兄弟账号会话失败: %w", readErr)
	}
	// sibling 是当前兄弟账号的同标识会话，不包含账号秘密。
	for _, sibling := range siblings {
		// siblingPeer 是兄弟会话对端，空身份和系统账号不能证明第三方会话。
		siblingPeer := normalizePlatformUserID(sibling.BuyerID)
		if siblingPeer == "" || siblingPeer == "0" || siblingPeer == "1400" || siblingPeer == selfID || peerID == selfID || peerID == siblingPeer {
			continue
		}
		// hideErr 是脏副本软隐藏结果，历史消息不删除，隐藏失败向上返回。
		if hideErr := s.repository.SetSessionVisible(ctx, accountID, chatID, false); hideErr != nil {
			return true, fmt.Errorf("隐藏串号会话失败: %w", hideErr)
		}
		return true, nil
	}
	return false, nil
}
