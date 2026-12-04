package db

import "xianyu-go/internal/deliverytemplate"

// AutomationAction 是规则下的一步动作。
type AutomationAction struct {
	ID            int64
	RuleID        int64
	ActionType    string
	CardID        int64
	CardName      string
	DeliveryCount int
	// SingleGiftPerOrder 表示评价赠品动作在订单购买多件时也只发送一次，此时每件份数按每单份数解释；
	// 其他触发类型的动作即使该字段为真也不会改变按购买件数发送的语义。
	SingleGiftPerOrder bool
	MessageTemplate    string
	DelaySeconds       int
	ConfigJSON         string
	Enabled            bool
	SortOrder          int
	// DeliveryTemplateID 是模板发货动作引用的模板标识。
	DeliveryTemplateID int64
	// DeliveryTemplateName 是模板名称展示字段。
	DeliveryTemplateName string
	// TemplateMessages 是模板动作执行时使用的有序消息内容。
	TemplateMessages []string
	// TemplateMessageItems 是包含图片的完整有序消息；旧快照省略时仍读取 TemplateMessages。
	TemplateMessageItems []deliverytemplate.Message `json:"template_message_items,omitempty"`
	// TemplateKeys 是模板动作需要绑定的变量键。
	TemplateKeys []string
	// TemplateBindings 是变量键到卡密组的绑定列表。
	TemplateBindings []DeliveryTemplateBinding
	// CustomVariables 是规则传给发货模板的自定义字符串键值表。
	CustomVariables map[string]string
}

// AutomationActionInput 是创建动作的输入。
type AutomationActionInput struct {
	// ID 是更新时对应的既有动作标识；创建时必须为零。
	ID            int64
	ActionType    string
	CardID        int64
	DeliveryCount int
	// SingleGiftPerOrder 表示评价赠品动作只按订单发送一次，忽略购买件数；仅评价赠品规则允许开启。
	SingleGiftPerOrder bool
	MessageTemplate    string
	DelaySeconds       int
	ConfigJSON         string
	Enabled            bool
	SortOrder          int
	// DeliveryTemplateID 是模板发货动作引用的模板标识。
	DeliveryTemplateID int64
	// TemplateBindings 是模板变量到卡密组的写入绑定。
	TemplateBindings []DeliveryTemplateBinding
	// CustomVariables 是规则传给发货模板的自定义字符串键值表。
	CustomVariables map[string]string
}
