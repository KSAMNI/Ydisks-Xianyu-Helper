package db

import (
	"strconv"
	"strings"
)

// buyerNameSystemFragments 保存平台订单状态与系统提示语的文本片段。
// 这些文本来自消息展示层的提醒标题，不是真实买家昵称，写入 chat_sessions.buyer_name 会污染列表与模板变量。
var buyerNameSystemFragments = []string{
	"买家已拍下", "待付款", "待发货", "我已小刀", "待刀成", "确认收货", "完成评价",
	"交易关闭", "交易成功", "退款", "发来一条新消息", "等待您发货", "邀您填写售后问卷",
	"卖家已发货", "买家已付款", "超时未付款", "系统消息", "交易消息", "卡片消息",
}

// invalidBuyerNames 保存必须整值拒绝的固定系统卡片标题，避免它们被当作真实买家昵称写入。
var invalidBuyerNames = map[string]struct{}{
	"我完成了评价": {}, "对方完成了评价": {}, "快给ta一个评价吧～": {}, "买家已确认收货": {},
	"我": {}, "对方": {},
}

// IsSystemReminderName 判断展示文本是否为平台系统提示语或卡片标题，这类文本不能作为真实买家昵称。
func IsSystemReminderName(value string) bool {
	// name 是去除首尾空白后的待判定展示文本。
	name := strings.TrimSpace(value)
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, "[") || strings.HasPrefix(name, "【") {
		return true
	}
	// invalid 表示当前展示文本命中固定系统标题，命中时禁止写入昵称。
	if _, invalid := invalidBuyerNames[name]; invalid {
		return true
	}
	// fragment 是当前用于识别系统提示语的特征片段。
	for _, fragment := range buyerNameSystemFragments {
		if strings.Contains(name, fragment) {
			return true
		}
	}
	return false
}

// IsMaskedBuyerName 判断昵称是否已被平台脱敏；脱敏昵称可以展示，但优先级低于真实完整昵称。
func IsMaskedBuyerName(value string) bool {
	return strings.Contains(value, "***")
}

// BuyerNamePriority 返回昵称可信等级：2 表示真实昵称，1 表示脱敏昵称，0 表示空串或系统提示语。
// 写入保护只允许更高等级覆盖更低等级，避免系统提示语与空串污染已保存的真实昵称。
func BuyerNamePriority(value string) int {
	// name 是去除首尾空白后的待判定昵称。
	name := strings.TrimSpace(value)
	if name == "" || IsSystemReminderName(name) {
		return 0
	}
	if IsMaskedBuyerName(name) {
		return 1
	}
	return 2
}

// NormalizeBuyerName 返回可写入会话昵称列的取值：系统提示语和空串归一为空串，脱敏与真实昵称原样保留。
func NormalizeBuyerName(value string) string {
	if BuyerNamePriority(value) == 0 {
		return ""
	}
	return strings.TrimSpace(value)
}

// ShouldReplaceBuyerName 判断新昵称是否可以覆盖已保存昵称，供写入前的语义判定与测试复用。
// 真实昵称可以覆盖空串、系统提示语、脱敏昵称和旧真实昵称；脱敏昵称只覆盖空串与系统提示语；空串与提示语从不覆盖。
func ShouldReplaceBuyerName(existing, incoming string) bool {
	// existingPriority、incomingPriority 分别是已存昵称和新昵称的可信等级。
	existingPriority, incomingPriority := BuyerNamePriority(existing), BuyerNamePriority(incoming)
	return incomingPriority > existingPriority || incomingPriority == 2
}

// buyerNameAssignment 生成三方言通用的会话昵称赋值片段，调用方在 SET 子句中拼接并绑定归一后的昵称。
// 片段内联可信等级整数字面量，避免为等级判断额外绑定参数；已存昵称的等级由通用 CASE 表达式在数据库内计算。
func buyerNameAssignment(incoming string) string {
	// rank 是本次写入昵称的可信等级，仅取 0、1、2 三个值。
	rank := strconv.Itoa(BuyerNamePriority(incoming))
	// invalidConditions 与纯函数共用提示片段，使历史污染昵称也能被脱敏昵称修复；片段为源码常量，不接受用户输入。
	invalidConditions := []string{"TRIM(COALESCE(buyer_name,''))=''", "TRIM(buyer_name) LIKE '[%'", "TRIM(buyer_name) LIKE '【%'"}
	// fragment 是需要从历史昵称中识别的系统文案，单引号按 SQL 字面量规则转义。
	for _, fragment := range buyerNameSystemFragments {
		invalidConditions = append(invalidConditions, "buyer_name LIKE '%"+strings.ReplaceAll(fragment, "'", "''")+"%'")
	}
	// name 是需要整值拒绝的历史系统昵称；排序不影响 OR 表达式的业务结果。
	for name := range invalidBuyerNames {
		invalidConditions = append(invalidConditions, "TRIM(buyer_name)='"+strings.ReplaceAll(name, "'", "''")+"'")
	}
	return `buyer_name=CASE WHEN ` + rank + `>CASE WHEN ` + strings.Join(invalidConditions, " OR ") + ` THEN 0 WHEN buyer_name LIKE '%***%' THEN 1 ELSE 2 END OR ` + rank + `=2 THEN ? ELSE buyer_name END`
}

// chatSessionSelectColumns 是会话摘要查询共用的非敏感列清单，最后一列是本地买家备注正文。
// 三处会话查询必须使用同一列顺序，避免扫描字段与会话模型错位；显式起别名 buyer_note 确保派生表列在三方言下均具名。
const chatSessionSelectColumns = `cs.cookie_id,cs.chat_id,cs.buyer_id,cs.buyer_name,cs.buyer_avatar_url,
		cs.item_id,cs.item_title,cs.item_image_url,cs.last_message,cs.last_message_at,cs.unread_count,
		cs.account_role,cs.buyer_user_id,cs.seller_user_id,cs.role_item_id,cs.role_source,COALESCE(n.content,'') AS buyer_note`

// chatSessionBuyerNoteJoin 按账号与买家标识左连本地备注表；对端标识为空时不匹配任何备注。
const chatSessionBuyerNoteJoin = `LEFT JOIN chat_buyer_notes n ON n.cookie_id=cs.cookie_id AND n.buyer_id=cs.buyer_id AND cs.buyer_id<>''`

// rowScanner 抽象 *sql.Row 与 *sql.Rows 的共同扫描能力，供会话列映射复用。
type rowScanner interface {
	// Scan 按列顺序把当前行写入目标地址。
	Scan(dest ...any) error
}

// scanChatSession 把通用会话列映射到会话模型；最后一列是买家备注，缺失时保持空串。
func scanChatSession(scanner rowScanner, session *ChatSession) error {
	return scanner.Scan(&session.CookieID, &session.ChatID, &session.BuyerID, &session.BuyerName, &session.BuyerAvatar,
		&session.ItemID, &session.ItemTitle, &session.ItemImageURL, &session.LastMessage, &session.LastMessageAt, &session.UnreadCount,
		&session.AccountRole, &session.BuyerUserID, &session.SellerUserID, &session.RoleItemID, &session.RoleSource, &session.BuyerNote)
}
