import { Loader2, MessageSquareText, UserRound, Users } from 'lucide-react';
import React from 'react';
import type { AccountDetail, ChatMessageSearchHit, ChatSessionSearchHit } from '../models';
import {
  buildMessageSnippet,
  formatMatchedFieldLabels,
  splitHighlightSegments,
  type ChatAccountSearchScope,
} from '../useChatSearch';

/** HighlightedTextProps 描述关键词高亮文本渲染组件所需的原文与检索词。 */
interface HighlightedTextProps {
  /** text 是需要按关键词拆分高亮的纯文本。 */
  text: string;
  /** keyword 是当前输入的本地搜索关键词。 */
  keyword: string;
}

/** HighlightedText 将命中搜索关键词的子串使用醒目底色标记，未命中部分保持普通文本。 */
const HighlightedText: React.FC<HighlightedTextProps> = ({ text, keyword }) => {
  // segments 保存按大小写不敏感子串拆分后的普通与高亮片段序列。
  const segments = splitHighlightSegments(text, keyword);
  return (
    <>
      {segments.map(/* segment 是当前片段；index 保证相同片段出现多次时键值稳定。 */ (segment, index) => (
        segment.matched
          ? <mark key={`${index}-${segment.text}`} className="rounded bg-amber-200/80 px-0.5 font-semibold text-slate-950">{segment.text}</mark>
          : <React.Fragment key={`${index}-${segment.text}`}>{segment.text}</React.Fragment>
      ))}
    </>
  );
};

/** ChatSearchResultsProps 描述左侧全量本地搜索结果分组视图所需的输入状态与点击回调。 */
export interface ChatSearchResultsProps {
  /** query 是当前搜索框关键词，用于消息片段截取与高亮显示。 */
  query: string;
  /** accountScope 指示当前处于“当前账号”还是“全部账号”检索模式。 */
  accountScope: ChatAccountSearchScope;
  /** accounts 提供账号昵称/备注索引，便于在“全部账号”模式下标明结果归属账号。 */
  accounts: AccountDetail[];
  /** loading 表示本地搜索防抖等待或请求正在进行中。 */
  loading: boolean;
  /** error 保存本地搜索失败提示。 */
  error: string;
  /** sessions 是本地搜索命中的会话列表。 */
  sessions: ChatSessionSearchHit[];
  /** messages 是本地搜索命中的聊天消息列表。 */
  messages: ChatMessageSearchHit[];
  /** activeAccountID 是当前右侧聊天窗口选中的账号标识。 */
  activeAccountID: string;
  /** activeChatID 是当前右侧聊天窗口选中的会话标识。 */
  activeChatID: string;
  /** formatClock 将时间戳格式化为会话列表短时间文本。 */
  formatClock: (timestamp: number) => string;
  /** messageTime 将时间戳格式化为消息详情时间文本。 */
  messageTime: (timestamp: number) => string;
  /** onSelectSession 在点击“匹配会话”项时切换账号并打开对应会话。 */
  onSelectSession: (hit: ChatSessionSearchHit) => void;
  /** onSelectMessage 在点击“匹配聊天记录”项时切换账号、会话并按锚点消息高亮定位。 */
  onSelectMessage: (hit: ChatMessageSearchHit) => void;
}

/** ChatSearchResults 在聊天左侧栏以“匹配会话”与“匹配聊天记录”两组展示本地全量搜索结果。 */
export const ChatSearchResults: React.FC<ChatSearchResultsProps> = ({
  query,
  accountScope,
  accounts,
  loading,
  error,
  sessions,
  messages,
  activeAccountID,
  activeChatID,
  formatClock,
  messageTime,
  onSelectSession,
  onSelectMessage,
}) => {
  // accountLabelByID 将账号主键映射为用户易辨识的展示名，仅在全账号结果里展示。
  const accountLabelByID = React.useMemo(/* 构造账号标识到展示名的查找表，避免每个结果项重复线性扫描。 */ () => {
    // mapping 保存账号主键对应的昵称、备注或原始标识。
    const mapping: Record<string, string> = {};
    for (const /* account 是当前待建立索引的启用账号。 */ account of accounts) {
      mapping[account.id] = account.nickname || account.remark || account.id;
    }
    return mapping;
  }, [accounts]);

  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center gap-2 px-6 py-16 text-xs font-medium text-slate-400">
        <Loader2 className="h-5 w-5 animate-spin text-sky-500" />
        <span>正在搜索本地已同步记录…</span>
      </div>
    );
  }

  if (error) {
    return (
      <div className="m-3 rounded-xl border border-red-100 bg-red-50 px-3.5 py-3 text-xs leading-5 text-red-700">
        {error}
      </div>
    );
  }

  if (sessions.length === 0 && messages.length === 0) {
    return (
      <div className="px-6 py-16 text-center text-xs leading-6 text-slate-400">
        本地已同步记录中未找到匹配会话或消息
      </div>
    );
  }

  return (
    <div className="divide-y divide-slate-200/70">
      {sessions.length > 0 && (
        <section aria-label="匹配会话">
          <div className="sticky top-0 z-10 flex items-center gap-1.5 bg-slate-100/90 px-3.5 py-2 text-[11px] font-extrabold text-slate-500 backdrop-blur-sm">
            <Users className="h-3.5 w-3.5 text-sky-600" />
            <span>匹配会话（{sessions.length}）</span>
          </div>
          <div className="divide-y divide-slate-100">
            {sessions.map(/* hit 是当前待渲染的会话搜索命中项。 */ hit => {
              // session 保存当前命中项的会话摘要。
              const { session } = hit;
              // isActive 表示该命中会话正是当前右侧打开的会话。
              const isActive = session.account_id === activeAccountID && session.chat_id === activeChatID;
              // reasonLabels 是去重后的中文命中原因标签。
              const reasonLabels = formatMatchedFieldLabels(hit.matched_fields);
              // buyerNote 保存去除首尾空白后的买家备注。
              const buyerNote = (session.buyer_note || '').trim();
              // accountLabel 是全账号检索模式下展示的归属账号名。
              const accountLabel = accountScope === 'all' ? (accountLabelByID[session.account_id] || session.account_id) : '';
              return (
                <button
                  key={`${session.account_id}:${session.chat_id}`}
                  type="button"
                  onClick={/* 点击命中会话后切到对应账号并将该会话并入列表打开。 */ () => onSelectSession(hit)}
                  className={`flex w-full gap-3 p-3.5 text-left transition-colors ${isActive ? 'bg-white shadow-chat-active' : 'hover:bg-white/90'}`}
                >
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center overflow-hidden rounded-full bg-slate-200 text-slate-500">
                    {session.peer_avatar_url
                      ? <img src={session.peer_avatar_url} alt="" className="h-full w-full object-cover" />
                      : <UserRound className="h-4 w-4" />}
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-sm font-extrabold text-slate-900">
                        <HighlightedText text={session.peer_name || `用户 ${session.peer_user_id}`} keyword={query} />
                      </span>
                      <span className="ml-auto shrink-0 text-[10px] font-medium text-slate-400">
                        {formatClock(session.last_message_at)}
                      </span>
                    </div>
                    {(buyerNote || accountLabel || reasonLabels.length > 0) && (
                      <div className="mt-1 flex flex-wrap items-center gap-1">
                        {accountLabel && (
                          <span className="max-w-[110px] truncate rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-600">
                            {accountLabel}
                          </span>
                        )}
                        {buyerNote && (
                          <span title={`买家备注：${buyerNote}`} className="max-w-[120px] truncate rounded bg-amber-50 px-1.5 py-0.5 text-[10px] font-bold text-amber-700 ring-1 ring-inset ring-amber-200/70">
                            备注：{buyerNote}
                          </span>
                        )}
                        {reasonLabels.map(/* label 是触发本次会话命中的中文原因标签。 */ label => (
                          <span key={label} className="rounded bg-sky-50 px-1.5 py-0.5 text-[10px] font-bold text-sky-700">
                            {label}
                          </span>
                        ))}
                      </div>
                    )}
                    {session.item_title && (
                      <div className="mt-1 truncate text-[10px] font-medium text-sky-700">
                        商品 · <HighlightedText text={session.item_title} keyword={query} />
                      </div>
                    )}
                    <div className="mt-1 truncate text-xs text-slate-500">
                      <HighlightedText text={session.last_message || '暂无消息'} keyword={query} />
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        </section>
      )}

      {messages.length > 0 && (
        <section aria-label="匹配聊天记录">
          <div className="sticky top-0 z-10 flex items-center gap-1.5 bg-slate-100/90 px-3.5 py-2 text-[11px] font-extrabold text-slate-500 backdrop-blur-sm">
            <MessageSquareText className="h-3.5 w-3.5 text-sky-600" />
            <span>匹配聊天记录（{messages.length}）</span>
          </div>
          <div className="divide-y divide-slate-100">
            {messages.map(/* hit 是当前待渲染的消息搜索命中项。 */ hit => {
              // message 与 session 分别是命中的历史消息及其所属会话摘要。
              const { message, session } = hit;
              // displayName 是结果行展示的买家或发送方名称。
              const displayName = session.peer_name || message.sender_name || `用户 ${session.peer_user_id}`;
              // buyerNote 保存去除首尾空白后的买家备注。
              const buyerNote = (session.buyer_note || '').trim();
              // accountLabel 在全账号模式下展示消息归属的闲鱼账号。
              const accountLabel = accountScope === 'all' ? (accountLabelByID[session.account_id] || session.account_id) : '';
              // snippet 是围绕关键词截取后的紧凑消息正文片段。
              const snippet = buildMessageSnippet(message.content, query);
              return (
                <button
                  key={`${message.account_id}:${message.chat_id}:${message.id}`}
                  type="button"
                  onClick={/* 点击命中聊天记录后跳转目标账号与会话，并按消息主键加载前后上下文。 */ () => onSelectMessage(hit)}
                  className="block w-full p-3.5 text-left transition-colors hover:bg-white/90"
                >
                  <div className="flex items-center gap-1.5">
                    <span className="truncate text-xs font-extrabold text-slate-900">{displayName}</span>
                    {buyerNote && (
                      <span title={`买家备注：${buyerNote}`} className="max-w-[104px] shrink-0 truncate rounded bg-amber-50 px-1.5 py-0.5 text-[10px] font-bold text-amber-700 ring-1 ring-inset ring-amber-200/70">
                        {buyerNote}
                      </span>
                    )}
                    <span className="ml-auto shrink-0 text-[10px] font-medium text-slate-400">
                      {messageTime(message.sent_at)}
                    </span>
                  </div>
                  {accountLabel && (
                    <div className="mt-1">
                      <span className="inline-block max-w-[140px] truncate rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-600">
                        {accountLabel}
                      </span>
                    </div>
                  )}
                  <p className="mt-1.5 line-clamp-2 break-words text-xs leading-5 text-slate-600">
                    <HighlightedText text={snippet || message.content} keyword={query} />
                  </p>
                </button>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
};

export default ChatSearchResults;
