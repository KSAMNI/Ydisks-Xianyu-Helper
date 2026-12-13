import {
  AccountDetail,
  ChatBuyerDeliveredCard,
  ChatBuyerNote,
  ChatBuyerOrder,
  ChatItem,
  ChatItemPage,
  ChatMessage,
  ChatQuickReply,
  ChatSearchResult,
  ChatSearchScope,
  ChatSession,
  ManualRuleRunResult,
  ManualTriggerRule,
  OperationResponse,
} from './models';
import { contractClient, contractMultipartBody, runContractRequest } from '../../../shared/api-contract/client';
import { collectionFrom } from '../../../shared/http/contract';
import { type RequestControlOptions } from '../../../shared/http/client';
import { ApiError } from '../../../shared/http/client';
import { getBlob } from '../../../shared/http/client';
import { imageLibraryContentURL } from '../../../shared/imageLibrary';
export type * from './models';
import type { ChatReadReceipt } from './types';

/** 聊天账号选择器读取非敏感账号摘要。 */
export const getAccountDetails = async (options?: RequestControlOptions): Promise<AccountDetail[]> => {
  // response 是账号摘要 transport DTO 集合，转换后只向聊天 UI 暴露非敏感字段。
  const response = await runContractRequest(/* signal 是本次聊天账号摘要请求的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/accounts/details', { signal }), options);
  return response.map(/* item 是当前待转换的账号摘要 DTO。 */ item => ({
    id: item.id,
    enabled: item.enabled,
    auto_confirm: item.auto_confirm,
    remark: item.remark,
    pause_duration: item.pause_duration,
    paused_until: item.paused_until,
    paused: item.paused,
    username: item.username,
    show_browser: item.show_browser,
    nickname: item.nickname,
    avatar_url: item.avatar_url,
    profile_error: item.profile_error,
  }));
};

/** 聊天运行提示读取账号连接状态索引。 */
export const getAccountRuntimeStatuses = async (options?: RequestControlOptions): Promise<Record<string, { /** 当前连接状态。 */ state: NonNullable<AccountDetail['runtime_state']>; /** 状态说明。 */ message?: string; /** 是否已连接。 */ connected: boolean; /** 连续失败次数。 */ failures: number; /** 最近更新时间。 */ updated_at: string }>> =>
  runContractRequest(/* signal 是本次聊天运行状态请求的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/accounts/runtime-status', { signal }), options);
export interface ChatSessionPage { /** sessions 表示聊天会话列表。 */ sessions: ChatSession[]; /** has_more 表示任一分页来源仍有更多数据。 */ has_more: boolean; /** next_cursor 表示下一平台页游标。 */ next_cursor?: number; /** next_stored_cursor 表示下一本地缓存页游标。 */ next_stored_cursor?: string; /** platform_has_more 表示平台联系人是否仍有下一页；旧响应缺失时回退 has_more。 */ platform_has_more?: boolean; /** stored_has_more 表示本地缓存联系人是否仍有下一页；旧响应缺失时回退 has_more。 */ stored_has_more?: boolean }

// getChatSessionPage 分页读取聊天会话。
export const getChatSessionPage = async (accountId: string, cursor?: number, options?: RequestControlOptions, refresh = false, storedCursor?: string): Promise<ChatSessionPage> => {
	// result 接口响应结果，用于当前 API 处理流程。
	const response = await runContractRequest(
    /* signal 是本次聊天会话分页请求的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/chat/sessions', {
      params: { query: { account_id: accountId, cursor, stored_cursor: storedCursor, refresh: refresh ? 1 : undefined } },
      signal,
    }),
		{ timeoutMs: refresh ? 60_000 : options?.timeoutMs, signal: options?.signal },
	);
	return response;
};

// getChatSessions 读取聊天会话列表。
export const getChatSessions = async (accountId: string, options?: RequestControlOptions): Promise<ChatSession[]> =>
	(await getChatSessionPage(accountId, undefined, options)).sessions;

/** 在本机隐藏指定会话并物理清空其展示消息。 */
export const deleteChatSession = async (accountId: string, chatId: string, options?: RequestControlOptions): Promise<OperationResponse> =>
  runContractRequest(/* signal 是本次会话删除请求的超时与取消控制信号。 */ signal => contractClient.DELETE('/api/v1/chat/sessions', {
    params: { query: { account_id: accountId, chat_id: chatId } },
    signal,
  }), options);

/** 判断未知值是否满足聊天消息展示模型的全部必填字段。 */
const isChatMessage = (value: unknown): value is ChatMessage => {
  if (!value || typeof value !== 'object') return false;
  // candidate 保存待验证的未知错误详情字段。
  const candidate = value as Record<string, unknown>;
  return typeof candidate.id === 'number' && typeof candidate.account_id === 'string' && typeof candidate.chat_id === 'string'
    && typeof candidate.message_key === 'string' && (candidate.direction === 'incoming' || candidate.direction === 'outgoing')
    && typeof candidate.sender_id === 'string' && typeof candidate.sender_name === 'string'
    && ['text', 'image', 'video', 'audio', 'item', 'system'].includes(String(candidate.message_type))
    && typeof candidate.content === 'string' && ['received', 'sending', 'sent', 'failed', 'uncertain'].includes(String(candidate.status))
    && typeof candidate.sent_at === 'number';
};

/** 从结果待确认错误中提取不可自动重试的外发消息。 */
export const uncertainOutgoingMessageFromError = (error: unknown): ChatMessage | undefined => {
	if (!(error instanceof ApiError) || !['chat_send_uncertain', 'chat_image_send_uncertain', 'chat_item_card_send_uncertain'].includes(error.code)) return undefined;
	// outgoingMessage 保存后端错误详情中的待确认消息 DTO。
	const outgoingMessage = error.details?.outgoing_message;
	if (!isChatMessage(outgoingMessage)) return undefined;
	return { ...outgoingMessage, status: 'uncertain' };
};

/** 从“远端已发送但状态收口失败”错误中提取不可重试的外发消息。 */
export const confirmedOutgoingMessageFromError = (error: unknown): ChatMessage | undefined => {
	if (!(error instanceof ApiError) || error.code !== 'chat_send_status_save_failed') return undefined;
  // outgoingMessage 保存后端统一错误详情中的 snake_case 消息 DTO。
  const outgoingMessage = error.details?.outgoing_message;
  if (!isChatMessage(outgoingMessage)) return undefined;
  return { ...outgoingMessage, status: 'sent' };
};

export interface ChatMessagePage {
	/** messages 表示聊天消息列表。 */ messages: ChatMessage[];
	/** has_more 表示是否存在更早的历史消息。 */ has_more: boolean;
	/** next_cursor 表示更早消息的下一页游标。 */ next_cursor?: number;
	/** session 表示后端随消息页一并返回的最新会话摘要。 */ session?: ChatSession;
	/** has_more_after 表示当前锚点窗口之后是否还有更新的消息，用于展示“回到最新消息”。 */ has_more_after?: boolean;
	/** anchor_message_id 表示锚点窗口定位的目标消息主键。 */ anchor_message_id?: number;
}

// getChatMessagePage 分页或按消息锚点读取聊天消息窗口。
export const getChatMessagePage = async (
	// accountId 是目标会话归属的闲鱼账号标识。
	accountId: string,
	// chatId 是目标聊天会话标识。
	chatId: string,
	// cursor 是更早平台历史消息的分页游标。
	cursor?: number,
	// beforeId 是更早本地消息的键集游标。
	beforeId?: number,
	// options 提供本次消息读取的超时与取消控制信号。
	options?: RequestControlOptions,
	// aroundMessageId 是本地锚点切片定位的目标消息主键；提供时只读取本地前后上下文。
	aroundMessageId?: number,
): Promise<ChatMessagePage> => {
	// query 构造消息接口的查询参数，仅在显式提供锚点主键时携带 around_message_id。
	const query = aroundMessageId !== undefined
		? { account_id: accountId, chat_id: chatId, cursor, before_id: beforeId, around_message_id: aroundMessageId }
		: { account_id: accountId, chat_id: chatId, cursor, before_id: beforeId };
	// response 保存契约客户端返回的消息分页或锚点窗口载荷。
	const response = await runContractRequest(/* signal 是本次聊天消息分页请求的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/chat/messages', {
		params: { query },
		signal,
	}), options);
	return response;
};

// getChatMessages 读取聊天消息列表，支持按游标或消息锚点获取上下文。
export const getChatMessages = async (
	// accountId 是目标会话归属的闲鱼账号标识。
	accountId: string,
	// chatId 是目标聊天会话标识。
	chatId: string,
	// beforeId 是向上加载更早本地消息时的游标主键。
	beforeId?: number,
	// options 提供本次消息读取的超时与取消控制信号。
	options?: RequestControlOptions,
	// aroundMessageId 是按消息锚点读取前后上下文时指定的消息主键。
	aroundMessageId?: number,
): Promise<ChatMessage[]> =>
	(await getChatMessagePage(accountId, chatId, undefined, beforeId, options, aroundMessageId)).messages;
/** 查询当前账号可复用的人工快捷回复。 */
export const getChatQuickReplies = async (accountId: string, options?: RequestControlOptions): Promise<ChatQuickReply[]> => {
  // response 保存契约客户端返回的快捷回复列表 DTO，随后转换为 feature UI 模型。
  const response = await runContractRequest(/* signal 是本次账号快捷回复查询的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/chat/quick-replies', {
    params: { query: { account_id: accountId } },
    signal,
  }), options);
  return response.quick_replies.map(/* reply 是当前待转换的快捷回复 DTO。 */ reply => ({
    id: reply.id,
    account_id: reply.account_id,
    content: reply.content,
    created_at: reply.created_at,
  }));
};

/** 为当前账号新增人工快捷回复。 */
export const createChatQuickReply = async (accountId: string, content: string, options?: RequestControlOptions): Promise<ChatQuickReply> => {
  // response 保存创建接口返回的快捷回复 DTO，转换后不向组件暴露生成类型。
  const response = await runContractRequest(/* signal 是本次新增快捷回复请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/chat/quick-replies', {
    body: { account_id: accountId, content },
    signal,
  }), options);
  return { id: response.id, account_id: response.account_id, content: response.content, created_at: response.created_at };
};

/** 删除当前账号下指定的人工快捷回复。 */
export const deleteChatQuickReply = async (accountId: string, quickReplyId: number, options?: RequestControlOptions): Promise<OperationResponse> =>
  runContractRequest(/* signal 是本次删除快捷回复请求的超时与取消控制信号。 */ signal => contractClient.DELETE('/api/v1/chat/quick-replies/{quick_reply_id}', {
    params: { path: { quick_reply_id: quickReplyId }, query: { account_id: accountId } },
    signal,
  }), options);

/** 查询当前账号下指定买家的完整备注；未填写时仍返回空内容。 */
export const getChatBuyerNote = async (accountId: string, buyerId: string, options?: RequestControlOptions): Promise<ChatBuyerNote> => {
  // response 保存契约客户端返回的买家备注 DTO，转换后由聊天 feature 管理。
  const response = await runContractRequest(/* signal 是本次买家备注查询的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/chat/buyer-notes/{buyer_id}', {
    params: { path: { buyer_id: buyerId }, query: { account_id: accountId } },
    signal,
  }), options);
  return { account_id: response.account_id, buyer_id: response.buyer_id, content: response.content, updated_at: response.updated_at };
};

/** 保存当前账号下指定买家的完整备注；空内容会清除已有备注。 */
export const saveChatBuyerNote = async (accountId: string, buyerId: string, content: string, options?: RequestControlOptions): Promise<ChatBuyerNote> => {
  // response 保存保存接口返回的最终买家备注 DTO。
  const response = await runContractRequest(/* signal 是本次买家备注保存请求的超时与取消控制信号。 */ signal => contractClient.PUT('/api/v1/chat/buyer-notes/{buyer_id}', {
    params: { path: { buyer_id: buyerId } },
    body: { account_id: accountId, content },
    signal,
  }), options);
  return { account_id: response.account_id, buyer_id: response.buyer_id, content: response.content, updated_at: response.updated_at };
};

// sendChatMessage 发送聊天文本消息。
export const sendChatMessage = async (input: {
  /** account_id 表示账号标识。 */ account_id: string; /** chat_id 表示聊天标识。 */ chat_id: string; /** peer_user_id 表示会话对端标识。 */ peer_user_id: string; /** peer_name 表示会话对端名称。 */ peer_name?: string;
  /** item_id 表示商品标识。 */ item_id?: string; /** item_title 表示商品标题。 */ item_title?: string; /** text 表示文本。 */ text: string;
}, options?: RequestControlOptions): Promise<{/** message 表示消息数据。 */ message: ChatMessage}> =>
  runContractRequest(/* signal 是本次聊天文本发送请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/chat/messages', { body: input, signal }), options);

// sendChatImage 发送聊天图片消息。
export const sendChatImage = async (input: {
  /** account_id 表示账号标识。 */ account_id: string; /** chat_id 表示聊天标识。 */ chat_id: string; /** peer_user_id 表示会话对端标识。 */ peer_user_id: string; /** peer_name 表示会话对端名称。 */ peer_name?: string;
  /** peer_avatar_url 表示会话对端头像地址。 */ peer_avatar_url?: string; /** item_id 表示商品标识。 */ item_id?: string; /** item_title 表示商品标题。 */ item_title?: string; /** image 表示图片数据。 */ image: File;
}, options?: RequestControlOptions): Promise<{/** message 表示消息数据。 */ message: ChatMessage}> => {
	// form 保存聊天图片的原生 multipart 请求体，浏览器负责生成正确的 boundary。
	const form = new FormData();
	form.set('account_id', input.account_id);
	form.set('chat_id', input.chat_id);
	form.set('peer_user_id', input.peer_user_id);
	form.set('image', input.image);
	// optionalFields 保存可空展示字段；仅提交非空值，防止 FormData 将 undefined 字符串化后污染聊天元数据。
	const optionalFields = [
		['peer_name', input.peer_name],
		['peer_avatar_url', input.peer_avatar_url],
		['item_id', input.item_id],
		['item_title', input.item_title],
	] as const;
	for (const /* fieldName 和 fieldValue 分别表示可选表单字段名称及其当前用户可见元数据。 */ [fieldName, fieldValue] of optionalFields) {
		if (fieldValue) form.set(fieldName, fieldValue);
	}
	return runContractRequest(/* signal 是本次聊天图片发送请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/chat/images', {
		// body 保持原生 FormData；共享契约层仅提供运行时类型适配，不定义业务传输 DTO。
		body: contractMultipartBody(form),
    signal,
  }), { timeoutMs: 120_000, ...options });
};

/** 查询当前个人会话中对方或当前账号的在售商品。 */
export const getChatItems = async (accountId: string, chatId: string, role: 'peer' | 'self', query: string, page: number, options?: RequestControlOptions): Promise<ChatItemPage> => {
	// response 是 OpenAPI 契约客户端返回的商品分页 DTO。
	const response = await runContractRequest(/* signal 是本次商品查询的超时与取消信号。 */ signal => contractClient.GET('/api/v1/chat/items', {
		params: { query: { account_id: accountId, chat_id: chatId, role, query: query || undefined, page } },
		signal,
	}), options);
	return {
		items: response.items.map(/* item 是当前待转换的商品 transport DTO。 */ item => ({ item_id: item.item_id, title: item.title, image_url: item.image_url, price: item.price, description: item.description })),
		page: response.page,
		has_more: response.has_more,
	};
};

/** 将列表中选定的商品快照发送到当前个人会话。 */
export const sendChatItemCard = async (accountId: string, chatId: string, item: ChatItem, options?: RequestControlOptions): Promise<{ /** message 是本地状态机返回的出站商品消息。 */ message: ChatMessage }> =>
	runContractRequest(/* signal 是本次商品卡片发送的超时与取消信号。 */ signal => contractClient.POST('/api/v1/chat/item-cards', {
		body: { account_id: accountId, chat_id: chatId, item: { item_id: item.item_id, title: item.title, image_url: item.image_url, price: item.price } },
		signal,
	}), options);

/** 向平台确认指定会话中的入站消息已读。 */
export const markChatRead = async (accountId: string, chatId: string, messageIDs: ChatReadReceipt[], options?: RequestControlOptions): Promise<OperationResponse> =>
	runContractRequest(/* signal 是本次聊天已读上报请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/chat/read', {
    body: { account_id: accountId, chat_id: chatId, message_ids: messageIDs.map(/* receipt 是当前待序列化的平台已读回执。 */ receipt => ({ messageId: receipt.messageId, sessionId: receipt.sessionId, cid: receipt.cid, conversationType: receipt.conversationType })) },
    signal,
  }), options);

/** chatImageMaxBytes 与后端聊天单图上限保持一致，避免把必然被拒绝的资源中心图片送进发送流程。 */
const chatImageMaxBytes = 10 * 1024 * 1024;

/** chatImageExtensionByMimeType 把服务端返回的图片 MIME 类型映射为上传文件名后缀。 */
const chatImageExtensionByMimeType: Record<string, string> = { 'image/png': 'png', 'image/jpeg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp' };

/** ChatLibraryImageAsset 描述聊天窗口引用一张资源中心图片所需的最小字段。 */
export type ChatLibraryImageAsset = {
  /** id 是资源中心图片主键，用于拼接受登录保护的内容地址。 */
  id: number;
  /** name 是用户可见的图片名，用作上传文件名的前缀。 */
  name: string;
};

/**
 * loadChatLibraryImage 读取资源中心图片内容并转换为聊天发送流程可直接预览、上传的 File。
 * 读取沿用登录态、统一超时与错误 envelope；图片类型和 10 MiB 体积上限在这里先做一次本地校验。
 */
export const loadChatLibraryImage = async (asset: ChatLibraryImageAsset, options?: RequestControlOptions): Promise<File> => {
  // blob 是受登录保护的图片二进制内容，其类型来自服务端 Content-Type。
  const blob = await getBlob(imageLibraryContentURL(asset.id), { timeoutMs: 60_000, ...options });
  if (!blob.type.startsWith('image/')) throw new Error('资源中心图片内容不是图片');
  if (blob.size === 0) throw new Error('资源中心图片内容为空');
  if (blob.size > chatImageMaxBytes) throw new Error('资源中心图片超过 10 MiB，无法发送');
  // extension 是上传文件名后缀；未知图片类型按 png 兜底，真实 MIME 类型仍由 blob 提供。
  const extension = chatImageExtensionByMimeType[blob.type] || 'png';
  return new File([blob], `${asset.name || `image-${asset.id}`}.${extension}`, { type: blob.type });
};

/** ChatKeywordReplyTemplate 是快捷回复抽屉可一键导入的自动关键词回复文本模板。 */
export type ChatKeywordReplyTemplate = {
  /** id 是关键词规则稳定标识，用作列表键值。 */
  id: string;
  /** keyword 是触发该回复的首个表达式，仅用于向用户说明来源。 */
  keyword: string;
  /** content 是可写入账号快捷回复的文本正文；图片型关键词回复不参与导入。 */
  content: string;
};

/**
 * getChatKeywordReplies 读取当前账号的自动关键词回复，只保留可导入为文本快捷回复的模板。
 * 图片型回复和空正文会被跳过，相同正文按首次出现去重，避免抽屉里出现重复话术。
 */
export const getChatKeywordReplies = async (accountId: string, options?: RequestControlOptions): Promise<ChatKeywordReplyTemplate[]> => {
  // response 保存契约客户端返回的关键词规则集合，历史包裹响应按空集合降级。
  const response = await runContractRequest(/* signal 是本次关键词回复读取的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/reply-rules/{cid}/typed', {
    params: { path: { cid: accountId } },
    signal,
  }), options);
  if (!Array.isArray(response)) return [];
  // templates 保存按正文去重后的可导入模板。
  const templates: ChatKeywordReplyTemplate[] = [];
  for (const /* row 是当前待归一化的关键词规则 DTO。 */ row of response) {
    // content 是当前规则去除首尾空白后的回复正文。
    const content = typeof row.reply === 'string' ? row.reply.trim() : '';
    if (row.type === 'image' || !content) continue;
    if (templates.some(/* existing 是已收集的同正文模板。 */ existing => existing.content === content)) continue;
    templates.push({ id: String(row.id), keyword: (row.expressions && row.expressions[0]) || row.keyword || '', content });
  }
  return templates;
};

/**
 * getManualTriggerRules 读取当前账号已启用的可人工触发规则。
 * 只保留 order_paid 与 buyer_reviewed 两类触发类型，顺序与后端返回一致。
 */
export const getManualTriggerRules = async (accountId: string, options?: RequestControlOptions): Promise<ManualTriggerRule[]> => {
  // response 是自动化规则分页响应；历史响应可能直接返回数组，由 collectionFrom 统一兼容。
  const response = await runContractRequest(/* signal 是本次人工触发规则查询请求的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/automation-rules', {
    params: { query: { cookie_id: accountId, enabled: true, page: 1, page_size: 100 } },
    signal,
  }), options) as unknown;
  // rows 是兼容 data、rules、items 包裹后的规则候选集合。
  const rows = collectionFrom<Record<string, unknown>>(response, ['data', 'rules', 'items']);
  // rules 保存归一化后的人工触发候选规则，顺序与后端返回一致。
  const rules: ManualTriggerRule[] = [];
  for (const /* row 是当前待归一化的规则传输对象。 */ row of rows) {
    // triggerType 是规则触发类型，只有付款发货与评价赠品开放人工入口。
    const triggerType = typeof row.trigger_type === 'string' ? row.trigger_type : '';
    if (triggerType !== 'order_paid' && triggerType !== 'buyer_reviewed') continue;
    if (row.enabled !== true) continue;
    // ruleID 是规则数值主键，非正数表示响应缺少可靠标识，必须丢弃。
    const ruleID = Number(row.id);
    if (!Number.isFinite(ruleID) || ruleID <= 0) continue;
    // ruleName 是规则展示名，缺失时用主键兜底以便操作者仍能区分规则。
    const ruleName = typeof row.name === 'string' && row.name.trim() ? row.name.trim() : `规则 ${ruleID}`;
    rules.push({ id: ruleID, name: ruleName, trigger_type: triggerType });
  }
  return rules;
};

/**
 * runAutomationRuleManually 在聊天内对指定订单人工执行一条已启用规则。
 * 后端仍会复核规则归属、订单归属、账号状态与重复运行，前端只负责提交操作者选择。
 */
export const runAutomationRuleManually = async (
  input: { /** ruleId 是操作者选择的规则主键。 */ ruleId: number; /** orderId 是操作者填写的订单号。 */ orderId: string },
  options?: RequestControlOptions,
): Promise<ManualRuleRunResult> => {
  // response 是人工触发接口返回的具名响应 DTO。
  const response = await runContractRequest(/* signal 是本次人工触发请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/automation-runs/manual', {
    body: { rule_id: input.ruleId, order_id: input.orderId },
    signal,
  }), options);
  return { success: response.success, sent: response.sent, message: response.message };
};

/**
 * searchChat 在本地已同步的会话摘要、买家备注、订单关联和历史消息中执行零平台请求搜索。
 * 未指定 accountId 时跨当前登录用户拥有的全部账号检索。
 */
export const searchChat = async (
  // params 是本地全量聊天搜索的关键词、账号范围与条数上限参数。
  params: {
    /** q 是待匹配的本地搜索关键词。 */
    q: string;
    /** accountId 限定搜索单个账号；省略或空串时跨全部账号检索。 */
    accountId?: string;
    /** scope 限定搜索会话摘要、聊天记录或全部。 */
    scope?: ChatSearchScope;
    /** limit 限制会话与消息各自返回的最大条数。 */
    limit?: number;
  },
  // options 提供本次本地搜索的超时与取消控制信号。
  options?: RequestControlOptions,
): Promise<ChatSearchResult> => {
  // response 保存契约客户端返回的本地聊天搜索结果 DTO。
  const response = await runContractRequest(/* signal 是本次本地全量聊天搜索请求的取消与超时信号。 */ signal => contractClient.GET('/api/v1/chat/search', {
    params: {
      query: {
        q: params.q,
        account_id: params.accountId || undefined,
        scope: params.scope,
        limit: params.limit,
      },
    },
    signal,
  }), options);
  // sessionHits 将后端会话命中数组归一化为稳定的 UI 模型列表。
  const sessionHits = Array.isArray(response.sessions)
    ? response.sessions.map(/* hit 是当前待归一化的会话搜索命中项。 */ hit => ({
      session: hit.session,
      matched_fields: Array.isArray(hit.matched_fields) ? hit.matched_fields : [],
    }))
    : [];
  // messageHits 将后端消息命中数组归一化为稳定的 UI 模型列表。
  const messageHits = Array.isArray(response.messages)
    ? response.messages.map(/* hit 是当前待归一化的消息搜索命中项。 */ hit => ({
      message: hit.message,
      session: hit.session,
    }))
    : [];
  return { sessions: sessionHits, messages: messageHits };
};

/**
 * searchConversationMessages 在单个本地会话的历史消息中搜索关键词，返回命中消息列表供锚点跳转。
 */
export const searchConversationMessages = async (
  // params 是会话内搜索所需的账号、会话标识、关键词与结果上限。
  params: {
    /** accountId 是目标会话归属的闲鱼账号标识。 */
    accountId: string;
    /** chatId 是待检索的目标会话标识。 */
    chatId: string;
    /** q 是会话内待匹配的关键词。 */
    q: string;
    /** limit 限制单次返回的最大命中消息数。 */
    limit?: number;
  },
  // options 提供本次会话内搜索的超时与取消控制信号。
  options?: RequestControlOptions,
): Promise<ChatMessage[]> => {
  // response 保存契约客户端返回的会话内消息命中集合。
  const response = await runContractRequest(/* signal 是本次会内消息搜索请求的取消与超时信号。 */ signal => contractClient.GET('/api/v1/chat/messages/search', {
    params: {
      query: {
        account_id: params.accountId,
        chat_id: params.chatId,
        q: params.q,
        limit: params.limit,
      },
    },
    signal,
  }), options);
  return Array.isArray(response.messages) ? response.messages : [];
};

/**
 * getBuyerOrders 读取指定账号与买家在本地已同步的近期订单，用于聊天侧订单速查面板。
 */
export const getBuyerOrders = async (
  // accountId 是当前聊天会话归属的闲鱼账号标识。
  accountId: string,
  // buyerId 是当前会话买家的稳定平台标识。
  buyerId: string,
  // signal 允许面板关闭或会话切换时取消未完成的订单列表请求。
  signal?: AbortSignal,
): Promise<ChatBuyerOrder[]> => {
  // response 保存契约客户端返回的订单分页 DTO。
  const response = await runContractRequest(/* requestSignal 是本次买家订单查询请求的超时与取消信号。 */ requestSignal => contractClient.GET('/api/v1/orders', {
    params: {
      query: {
        cookie_id: accountId || undefined,
        buyer_id: buyerId,
        page: 1,
        page_size: 20,
      },
    },
    signal: requestSignal,
  }), { signal });
  // rows 保存后端订单分页响应中的原始订单 DTO 数组。
  const rows = Array.isArray(response.data) ? response.data : [];
  return rows.map(/* order 是当前待转换为聊天侧订单 UI 模型的传输对象。 */ order => ({
    orderId: order.order_id,
    itemId: order.item_id,
    itemTitle: order.item_title,
    itemImage: order.item_image,
    buyerId: order.buyer_id,
    specName: order.spec_name || '',
    specValue: order.spec_value || '',
    quantity: order.quantity,
    amount: order.amount,
    status: order.status,
    orderStatus: order.order_status,
    cookieId: order.cookie_id,
    createdAt: order.created_at,
  }));
};

/**
 * getBuyerOrderDeliveredCards 按需读取指定订单已发出的卡密记录；返回数据含卡密明文，调用方必须在关闭面板或切换会话时清空内存状态。
 */
export const getBuyerOrderDeliveredCards = async (
  // orderId 是需要查看已发卡密的平台订单号。
  orderId: string,
  // signal 允许收起订单、关闭面板或切换会话时取消未完成的卡密读取请求。
  signal?: AbortSignal,
): Promise<ChatBuyerDeliveredCard[]> => {
  // response 保存契约客户端返回的订单已发卡密响应 DTO。
  const response = await runContractRequest(/* requestSignal 是本次订单已发卡密查询请求的超时与取消信号。 */ requestSignal => contractClient.GET('/api/v1/orders/{order_id}/delivered-cards', {
    params: { path: { order_id: orderId } },
    signal: requestSignal,
  }), { signal });
  // rows 保存后端返回的卡密售出记录 DTO 数组。
  const rows = Array.isArray(response.data) ? response.data : [];
  return rows.map(/* record 是当前待转换的单条已发卡密记录传输对象。 */ record => ({
    id: record.id,
    cardId: record.card_id,
    cardName: record.card_name,
    cardType: record.card_type,
    content: record.content,
    status: record.status,
    runId: record.run_id,
    costCents: record.cost_cents,
    cookieId: record.cookie_id,
    orderId: record.order_id,
    itemId: record.item_id,
    buyerId: record.buyer_id,
    buyerName: record.buyer_name || '',
    buyerNote: record.buyer_note || '',
    createdAt: record.created_at,
    soldAt: record.sold_at,
  }));
};
