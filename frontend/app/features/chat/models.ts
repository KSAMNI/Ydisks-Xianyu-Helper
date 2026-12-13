// models 保存本 feature adapter 输出的 UI 模型；这些模型不直接代表 HTTP DTO。
/** 由当前 feature adapter 归一后的 AccountDetail UI 模型；不直接暴露 HTTP DTO。 */
export interface AccountDetail {
  /** 闲鱼账号稳定标识。 */
  id: string;
  /** 账号是否已配置平台凭证；摘要接口只返回状态，不返回 Cookie 明文。 */
  cookie_configured?: boolean;
  /** 账号是否允许运行。 */
  enabled: boolean;
  /** 是否自动确认订单。 */
  auto_confirm: boolean;
  /** 用户为账号设置的备注。 */
  remark?: string;
  /** 自动回复暂停时长，单位为分钟。 */
  pause_duration?: number;
  /** 暂停结束时间的 Unix 秒。 */
  paused_until?: number;
  /** 当前是否处于暂停状态。 */
  paused?: boolean;
  // 登录信息
  /** 用于密码登录的闲鱼用户名。 */
  username?: string;
  /** 是否已保存密码登录秘密；摘要接口只返回状态，不返回密码明文。 */
  login_password_configured?: boolean;
  /** 是否在密码登录时显示浏览器。 */
  show_browser?: boolean;
  // Frontend helpers
  /** 平台账号昵称。 */
  nickname?: string;
  /** 平台账号头像地址。 */
  avatar_url?: string;
  /** 资料刷新失败时的说明。 */
  profile_error?: string;
  /** 当前账号运行状态。 */
  runtime_state?: 'starting' | 'connecting' | 'online' | 'reconnecting' | 'auth_expired' | 'verification_required' | 'runtime_conflict' | 'error' | 'stopped' | 'disabled';
  /** 当前运行状态的用户可见说明。 */
  runtime_message?: string;
  /** 当前运行实例是否已连接。 */
  runtime_connected?: boolean;
  /** 运行状态快照的更新时间。 */
  runtime_updated_at?: string;
  // AI设置
  /** 是否启用账号 AI 回复。 */
  ai_enabled?: boolean;
  /** 允许的最大折扣比例。 */
  max_discount_percent?: number;
  /** 允许的最大折扣金额。 */
  max_discount_amount?: number;
  /** 允许的最大砍价轮次。 */
  max_bargain_rounds?: number;
  /** 账号自定义提示词。 */
  custom_prompts?: string;
	// 账号级计划任务
	/** 是否启用自动评价。 */
	auto_rate_enabled?: boolean;
	/** 自动评价使用的文案。 */
	rate_content?: string;
	/** 是否启用每日擦亮。 */
	auto_polish_enabled?: boolean;
	/** 每日擦亮执行时间。 */
	polish_time?: string;
	/** 最近一次自动评价扫描时间。 */
	last_rate_scan_at?: number;
	/** 最近一次擦亮日期。 */
	last_polish_date?: string;
	/** 最近一次擦亮时间。 */
	last_polish_at?: number;
}

/** 由当前 feature adapter 归一后的 ChatSession UI 模型；不直接暴露 HTTP DTO。 */
export interface ChatSession {
	/** 账号稳定标识。 */
	account_id: string;
	/** 会话稳定标识。 */
	chat_id: string;
	/** 当前账号之外的会话对端平台标识。 */
	peer_user_id: string;
	/** 会话对端昵称。 */
	peer_name: string;
	/** 会话对端头像地址。 */
	peer_avatar_url?: string;
	/** 当前账号在角色商品中的身份；旧会话尚未识别时为 unknown。 */
	account_role?: 'seller' | 'buyer' | 'unknown';
	/** 已确认的买家平台标识。 */
	buyer_user_id?: string;
	/** 已确认的卖家平台标识。 */
	seller_user_id?: string;
	/** 角色结论绑定的商品标识。 */
	role_item_id?: string;
	/** 角色结论的非敏感证据来源。 */
	role_source?: string;
	/** 会话关联商品标识。 */
	item_id?: string;
	/** 会话关联商品标题。 */
	item_title?: string;
	/** 会话关联商品主图的公开地址。 */
	item_image_url?: string;
	/** 最近一条消息内容。 */
	last_message: string;
	/** 最近一条消息的 Unix 秒时间戳。 */
	last_message_at: number;
	/** 未读消息数量。 */
	unread_count: number;
	/** 卖家为该买家记录的本地备注摘要；未填写或非卖家视角时省略。 */
	buyer_note?: string;
}

/** 由当前 feature adapter 归一后的 ChatMessage UI 模型；不直接暴露 HTTP DTO。 */
export interface ChatMessage {
	/** 消息数据库主键。 */
	id: number;
	/** 消息所属账号标识。 */
	account_id: string;
	/** 消息所属会话标识。 */
	chat_id: string;
	/** 平台消息去重键。 */
	message_key: string;
	/** 消息方向。 */
	direction: 'incoming' | 'outgoing';
	/** 发送者平台标识。 */
	sender_id: string;
	/** 发送者名称。 */
	sender_name: string;
	/** 消息类型；item 表示规范 JSON 商品卡片，system 表示平台通知或交易卡片。 */
	message_type: 'text' | 'image' | 'video' | 'audio' | 'item' | 'system';
	/** 消息正文或媒体地址。 */
	content: string;
	/** 语音消息的秒级时长；非语音或平台未提供时省略。 */
	media_duration?: number;
	/** 消息发送状态。 */
	status: 'received' | 'sending' | 'sent' | 'failed' | 'uncertain';
	/** 平台已读状态；旧消息可能没有该字段。 */
	read_status?: number;
	/** 平台确认已读的 Unix 秒时间戳；未确认时省略。 */
	read_at?: number;
	/** 消息发送时间的 Unix 秒。 */
	sent_at: number;
	/** 评价系统卡片中完成评价的一方：buyer、seller、both；非评价卡片省略。 */
	review_actor?: string;
	/** 评价系统卡片命中的平台业务键，例如 BUYER_RATE_SELLER；非评价卡片省略。 */
	review_stage?: string;
}

/** 由 chat feature adapter 归一化的个人会话商品快照。 */
export interface ChatItem {
	/** 闲鱼商品稳定标识。 */
	item_id: string;
	/** 商品标题。 */
	title: string;
	/** 商品主图的 HTTP(S) 地址。 */
	image_url: string;
	/** 不含货币符号的平台价格文本。 */
	price: string;
	/** 只用于选择列表的可选商品摘要。 */
	description?: string;
}

/** 聊天商品分页的 feature UI 模型。 */
export interface ChatItemPage {
	/** 当前页商品。 */
	items: ChatItem[];
	/** 从 1 开始的当前页码。 */
	page: number;
	/** 是否还有下一页。 */
	has_more: boolean;
}

/** 由当前 feature adapter 归一后的账号级快捷回复 UI 模型；不直接暴露 HTTP DTO。 */
export interface ChatQuickReply {
  /** 快捷回复稳定标识，用于 React 列表和删除请求。 */
  id: number;
  /** 快捷回复所属的闲鱼账号标识。 */
  account_id: string;
  /** 用户点击发送时提交到当前会话的文本模板。 */
  content: string;
  /** 快捷回复创建的 Unix 秒时间戳。 */
  created_at: number;
}

/** 由当前 feature adapter 归一后的买家备注 UI 模型；备注按账号与买家 ID 隔离。 */
export interface ChatBuyerNote {
  /** 备注所属的闲鱼账号标识。 */
  account_id: string;
  /** 备注所属的稳定平台买家标识。 */
  buyer_id: string;
  /** 完整备注正文；空字符串表示尚未填写。 */
  content: string;
  /** 最近保存的 Unix 秒时间戳；空备注保持零值。 */
  updated_at: number;
}

/** 简单资源创建接口的数值主键响应。 */
/** 由当前 feature adapter 归一后的 MutationIDResponse UI 模型；不直接暴露 HTTP DTO。 */
export interface MutationIDResponse {
  /** 资源创建是否完成。 */
  success: boolean;
  /** 新资源数值主键。 */
  id: number;
}

/** 简单变更接口的统一成功响应。 */
/** 由当前 feature adapter 归一后的 OperationResponse UI 模型；不直接暴露 HTTP DTO。 */
export interface OperationResponse {
  /** 操作是否完成。 */
  success: boolean;
  /** 可选的操作说明。 */
  message?: string;
  /** 操作完成后是否需要重新登录。 */
  requires_relogin?: boolean;
}

/** 聊天内手动触发对话框展示的已启用自动化规则。 */
export interface ManualTriggerRule {
  /** 规则稳定标识，提交给人工触发接口。 */
  id: number;
  /** 规则名称，用于操作者在对话框中选择。 */
  name: string;
  /** 触发类型；只有 order_paid 与 buyer_reviewed 会进入人工触发列表。 */
  trigger_type: 'order_paid' | 'buyer_reviewed';
}

/** 人工触发自动化规则的 feature UI 结果模型。 */
export interface ManualRuleRunResult {
  /** 后端是否完成本次人工触发执行流程。 */
  success: boolean;
  /** 本次人工触发实际发送的卡密或消息条数。 */
  sent: number;
  /** 后端返回的结果说明；成功时用于“已发送 N 条”提示。 */
  message: string;
}

/** ChatSearchScope 限定本地全量搜索的检索范围。 */
export type ChatSearchScope = 'all' | 'sessions' | 'messages';

/** ChatSessionSearchHit 表示本地聊天搜索命中的单条会话及其命中字段来源。 */
export interface ChatSessionSearchHit {
  /** 命中的会话摘要模型，已附带最新买家备注。 */
  session: ChatSession;
  /** 触发命中的字段名称集合，例如 buyer_name、buyer_note、item_title、order、last_message。 */
  matched_fields: string[];
}

/** ChatMessageSearchHit 表示本地聊天搜索命中的单条消息及其所属会话摘要。 */
export interface ChatMessageSearchHit {
  /** 命中的聊天消息模型，提供主键供锚点定位。 */
  message: ChatMessage;
  /** 该消息所属的会话摘要，用于跨账号跳转和结果展示。 */
  session: ChatSession;
}

/** ChatSearchResult 是本地全量聊天搜索返回的分组结果模型。 */
export interface ChatSearchResult {
  /** 按最近消息时间倒序排列的会话命中列表。 */
  sessions: ChatSessionSearchHit[];
  /** 按消息发送时间倒序排列的消息命中列表。 */
  messages: ChatMessageSearchHit[];
}

/** ChatBuyerOrder 是聊天右侧买家速查面板展示的近期订单 UI 模型。 */
export interface ChatBuyerOrder {
  /** 平台订单号，用于展示和跨页溯源定位。 */
  orderId: string;
  /** 订单关联的闲鱼商品标识。 */
  itemId: string;
  /** 订单关联的商品标题快照。 */
  itemTitle: string;
  /** 订单关联的商品主图地址。 */
  itemImage: string;
  /** 下单买家的稳定平台标识。 */
  buyerId: string;
  /** 多规格商品的规格名；单规格订单为空串。 */
  specName: string;
  /** 多规格商品的规格值；单规格订单为空串。 */
  specValue: string;
  /** 下单数量文本。 */
  quantity: string;
  /** 订单成交金额文本。 */
  amount: string;
  /** 归一化后的订单业务状态码，例如 pending_ship、shipped、completed。 */
  status: string;
  /** 平台原始订单状态文案或代码。 */
  orderStatus: string;
  /** 订单归属的闲鱼账号标识。 */
  cookieId: string;
  /** 订单创建时间的 ISO 字符串。 */
  createdAt: string;
}

/** ChatBuyerDeliveredCard 是聊天买家速查面板按需加载的单条已发卡密记录；含明文内容，仅限面板打开且当前会话期间驻留内存。 */
export interface ChatBuyerDeliveredCard {
  /** 卡密售出台账记录主键。 */
  id: number;
  /** 所属卡密组主键。 */
  cardId: number;
  /** 卡密组名称快照。 */
  cardName: string;
  /** 卡密类型，例如 text、data、api、image。 */
  cardType: string;
  /** 实际发出给买家的卡密明文内容；界面默认遮罩，切会话或关面板后必须立即从状态清除。 */
  content: string;
  /** 卡密发卡确认状态：sold 为已确认售出，reserved 为已扣库存待核对。 */
  status: 'reserved' | 'sold';
  /** 触发本次发卡的自动化运行主键；历史无关联记录时省略。 */
  runId?: number;
  /** 发出时刻记录的单份成本（单位：分）。 */
  costCents?: number;
  /** 发卡订单归属的闲鱼账号标识。 */
  cookieId: string;
  /** 发卡对应的订单号。 */
  orderId: string;
  /** 发卡对应的商品标识。 */
  itemId: string;
  /** 接收卡密的买家平台标识。 */
  buyerId: string;
  /** 发卡时记录的买家昵称快照。 */
  buyerName: string;
  /** 发卡时关联的买家备注快照。 */
  buyerNote: string;
  /** 扣减库存时刻的 Unix 秒时间戳。 */
  createdAt: number;
  /** 确认售出时刻的 Unix 秒时间戳；未确认时为 0。 */
  soldAt: number;
}
