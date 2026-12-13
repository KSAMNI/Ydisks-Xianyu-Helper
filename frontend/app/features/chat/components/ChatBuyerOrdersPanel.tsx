import {
  Check,
  ChevronDown,
  ChevronUp,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  ReceiptText,
  RefreshCw,
  ScrollText,
  X,
} from 'lucide-react';
import React from 'react';
import { navigateToAppRoute } from '../../../../shared/browser/navigation';
import type { ChatBuyerOrder, ChatSession } from '../models';
import { useChatBuyerOrders } from '../useChatBuyerOrders';

/** OrderStatusStyle 描述订单状态徽标的展示文案与颜色样式。 */
interface OrderStatusStyle {
  /** label 是面向操作者的中文订单状态标签。 */
  label: string;
  /** className 是徽标背景与文字颜色样式。 */
  className: string;
}

/** orderStatusMetaMap 将订单归一化状态码映射为中文展示文本和样式。 */
const orderStatusMetaMap: Record<string, OrderStatusStyle> = {
  pending_payment: { label: '待付款', className: 'bg-slate-100 text-slate-600' },
  pending_ship: { label: '待发货', className: 'bg-amber-50 text-amber-700' },
  shipped: { label: '已发货', className: 'bg-sky-50 text-sky-700' },
  completed: { label: '已完成', className: 'bg-emerald-50 text-emerald-700' },
  cancelled: { label: '已取消', className: 'bg-slate-100 text-slate-500' },
  closed: { label: '已关闭', className: 'bg-slate-100 text-slate-500' },
  refunding: { label: '退款中', className: 'bg-rose-50 text-rose-700' },
  refunded: { label: '已退款', className: 'bg-rose-50 text-rose-700' },
};

/** getOrderStatusStyle 将订单状态与原始文案解析为统一徽标配置。 */
const getOrderStatusStyle = (
  // order 是待展示状态徽标的买家订单 UI 模型。
  order: ChatBuyerOrder,
): OrderStatusStyle => {
  // key 是规范化为小写的订单状态码。
  const key = (order.status || '').toLowerCase();
  if (orderStatusMetaMap[key]) return orderStatusMetaMap[key];
  return { label: order.orderStatus || order.status || '未知状态', className: 'bg-slate-100 text-slate-600' };
};

/** formatOrderCreatedAt 将订单 ISO 时间文本格式化为紧凑中文日期时间。 */
const formatOrderCreatedAt = (
  // value 是后端返回的订单创建时间字符串。
  value: string,
): string => {
  if (!value) return '-';
  // parsed 保存解析后的日期对象。
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return parsed.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  });
};

/** resolveTargetBuyerID 根据当前会话角色提取待查询订单的目标买家平台标识。 */
export const resolveTargetBuyerID = (
  // session 是当前选中的聊天会话摘要。
  session: ChatSession | undefined,
): string => {
  if (!session) return '';
  if (session.account_role === 'buyer') return session.peer_user_id;
  return session.buyer_user_id || session.peer_user_id;
};

/** ChatBuyerOrdersPanelProps 描述右侧“买家订单与已发卡密”速查抽屉的上下文与关闭动作。 */
export interface ChatBuyerOrdersPanelProps {
  /** open 控制抽屉显示；关闭时 Hook 会自动清空已加载的卡密明文状态。 */
  open: boolean;
  /** accountID 是当前聊天账号标识。 */
  accountID: string;
  /** selectedSession 是当前打开的聊天会话；切换会话时 Hook 会立即清空旧会话卡密明文。 */
  selectedSession: ChatSession | undefined;
  /** onClose 收起右侧买家订单与卡密速查抽屉。 */
  onClose: () => void;
}

/**
 * ChatBuyerOrdersPanel 在聊天右侧按需展示当前买家的近期订单与已发卡密。
 * 卡密明文默认遮罩，点击后按单条显示或复制；关闭抽屉或切换会话后由 Hook 立即清空内存明文。
 */
export const ChatBuyerOrdersPanel: React.FC<ChatBuyerOrdersPanelProps> = ({
  open,
  accountID,
  selectedSession,
  onClose,
}) => {
  // buyerID 是当前会话对应的目标买家平台标识。
  const buyerID = resolveTargetBuyerID(selectedSession);
  // buyerOrdersState 统一管理买家近期订单、按需卡密加载、遮罩显隐与敏感内存清理。
  const buyerOrdersState = useChatBuyerOrders({
    open: open && Boolean(selectedSession),
    accountID,
    buyerID,
    chatID: selectedSession?.chat_id || '',
  });

  if (!open || !selectedSession) return null;

  // buyerDisplayName 是抽屉头部展示的买家昵称或平台标识。
  const buyerDisplayName = selectedSession.peer_name || buyerID || '当前买家';

  return (
    <aside
      aria-label="买家订单与卡密"
      className="absolute inset-y-0 right-0 z-20 flex w-[368px] max-w-[92%] flex-col border-l border-slate-200 bg-white shadow-2xl"
    >
      <div className="flex items-center justify-between border-b border-slate-100 px-4 py-3">
        <div className="min-w-0">
          <div className="flex items-center gap-1.5 text-sm font-black text-slate-900">
            <ReceiptText className="h-4 w-4 text-sky-600" />
            <span>买家订单与卡密</span>
          </div>
          <div className="mt-0.5 truncate text-[11px] font-medium text-slate-400">
            {buyerDisplayName} · ID {buyerID || '-'}
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            onClick={/* 刷新当前买家的近期订单并清空已展开卡密明文。 */ buyerOrdersState.reloadOrders}
            disabled={buyerOrdersState.ordersLoading}
            className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 disabled:opacity-40"
            title="刷新买家订单"
            aria-label="刷新买家订单"
          >
            <RefreshCw className={`h-4 w-4 ${buyerOrdersState.ordersLoading ? 'animate-spin' : ''}`} />
          </button>
          <button
            type="button"
            onClick={/* 关闭抽屉并由 Hook 自动清空内存中的卡密明文。 */ onClose}
            className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
            aria-label="关闭买家订单面板"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-3.5">
        {buyerOrdersState.ordersLoading && (
          <div className="flex flex-col items-center justify-center gap-2 py-14 text-xs text-slate-400">
            <Loader2 className="h-5 w-5 animate-spin text-sky-500" />
            <span>正在加载该买家近期订单…</span>
          </div>
        )}

        {!buyerOrdersState.ordersLoading && buyerOrdersState.ordersError && (
          <div className="rounded-xl border border-red-100 bg-red-50 p-3 text-xs leading-5 text-red-700">
            <div>{buyerOrdersState.ordersError}</div>
            <button
              type="button"
              onClick={/* 订单列表加载失败后手动重试。 */ buyerOrdersState.reloadOrders}
              className="mt-2 font-bold underline"
            >
              重新加载
            </button>
          </div>
        )}

        {!buyerOrdersState.ordersLoading && !buyerOrdersState.ordersError && buyerOrdersState.orders.length === 0 && (
          <div className="px-4 py-14 text-center text-xs leading-6 text-slate-400">
            当前账号下未找到该买家的本地同步订单
          </div>
        )}

        {!buyerOrdersState.ordersLoading && buyerOrdersState.orders.map(/* order 是当前待展示的买家近期订单。 */ order => {
          // statusMeta 保存当前订单的中文状态文本与徽标样式。
          const statusMeta = getOrderStatusStyle(order);
          // cardsExpanded 表示该订单的“已发卡密”区块是否展开。
          const cardsExpanded = Boolean(buyerOrdersState.expandedOrderIDs[order.orderId]);
          // cardsLoading 表示该订单的已发卡密请求是否进行中。
          const cardsLoading = Boolean(buyerOrdersState.cardsLoadingByOrder[order.orderId]);
          // cardsError 保存该订单已发卡密读取失败原因。
          const cardsError = buyerOrdersState.cardsErrorByOrder[order.orderId] || '';
          // cards 保存该订单按需加载的已发卡密记录列表。
          const cards = buyerOrdersState.cardsByOrder[order.orderId] || [];
          // specSummary 拼装多规格订单的规格展示文案。
          const specSummary = order.specName || order.specValue
            ? [order.specName, order.specValue].filter(Boolean).join('：')
            : '';

          return (
            <article
              key={order.orderId}
              className="rounded-xl border border-slate-200 bg-slate-50/60 p-3 transition hover:border-slate-300"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0 flex-1">
                  <div className="line-clamp-2 text-xs font-extrabold leading-5 text-slate-900">
                    {order.itemTitle || `商品 ${order.itemId || '-'}`}
                  </div>
                  {specSummary && (
                    <div className="mt-0.5 truncate text-[11px] text-slate-500">规格：{specSummary}</div>
                  )}
                </div>
                <span className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-bold ${statusMeta.className}`}>
                  {statusMeta.label}
                </span>
              </div>

              <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-slate-500">
                <span className="font-extrabold text-slate-900">¥{order.amount || '0'}</span>
                <span>数量 {order.quantity || '1'}</span>
                <span className="ml-auto text-[10px] text-slate-400">{formatOrderCreatedAt(order.createdAt)}</span>
              </div>
              <div className="mt-1 truncate font-mono text-[10px] text-slate-400">订单号：{order.orderId}</div>

              <div className="mt-2.5 flex flex-wrap items-center gap-1.5 border-t border-slate-200/70 pt-2.5">
                <button
                  type="button"
                  onClick={/* 展开或收起该订单的已发卡密，首次展开时按需读取。 */ () => buyerOrdersState.toggleOrderCards(order.orderId)}
                  aria-expanded={cardsExpanded}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2 py-1 text-[11px] font-bold text-slate-700 transition hover:border-sky-200 hover:text-sky-700"
                >
                  <KeyRound className="h-3 w-3 text-sky-600" />
                  <span>已发卡密</span>
                  {cardsExpanded ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
                </button>
                <button
                  type="button"
                  onClick={/* 跳转到订单管理页并自动按订单号筛选定位。 */ () => navigateToAppRoute('/app/orders', { order_id: order.orderId, search: order.orderId })}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2 py-1 text-[11px] font-bold text-slate-600 transition hover:border-sky-200 hover:text-sky-700"
                >
                  <ExternalLink className="h-3 w-3" />
                  <span>查看订单</span>
                </button>
                <button
                  type="button"
                  onClick={/* 跳转到自动化规则页的运行日志页签并按订单号筛选。 */ () => navigateToAppRoute('/app/rules', { tab: 'logs', order_id: order.orderId })}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2 py-1 text-[11px] font-bold text-slate-600 transition hover:border-sky-200 hover:text-sky-700"
                >
                  <ScrollText className="h-3 w-3" />
                  <span>自动化日志</span>
                </button>
              </div>

              {cardsExpanded && (
                <div className="mt-2.5 space-y-2 rounded-lg border border-slate-200/80 bg-white p-2.5">
                  {cardsLoading && (
                    <div className="flex items-center gap-1.5 py-2 text-[11px] text-slate-400">
                      <Loader2 className="h-3.5 w-3.5 animate-spin text-sky-500" />
                      <span>正在读取已发卡密…</span>
                    </div>
                  )}
                  {!cardsLoading && cardsError && (
                    <div className="text-[11px] text-red-600">
                      <span>{cardsError}</span>
                      <button
                        type="button"
                        onClick={/* 卡密读取失败后重试该订单的已发卡密查询。 */ () => buyerOrdersState.retryOrderCards(order.orderId)}
                        className="ml-2 font-bold underline"
                      >
                        重试
                      </button>
                    </div>
                  )}
                  {!cardsLoading && !cardsError && cards.length === 0 && (
                    <div className="py-1 text-[11px] text-slate-400">该订单暂无已发卡密记录</div>
                  )}
                  {!cardsLoading && !cardsError && cards.map(/* card 是当前订单已发出的单条卡密记录。 */ card => {
                    // revealed 标记该条卡密是否已由用户主动点击解除遮罩。
                    const revealed = Boolean(buyerOrdersState.revealedCardIDs[card.id]);
                    // copied 标记该条卡密是否刚刚完成复制。
                    const copied = buyerOrdersState.copiedCardID === card.id;
                    return (
                      <div key={card.id} className="rounded-lg border border-slate-100 bg-slate-50/80 p-2">
                        <div className="flex items-center justify-between gap-2">
                          <span className="truncate text-[11px] font-bold text-slate-800">{card.cardName || `卡密 #${card.cardId}`}</span>
                          <span className={`shrink-0 rounded px-1.5 py-0.5 text-[10px] font-bold ${card.status === 'sold' ? 'bg-emerald-50 text-emerald-700' : 'bg-amber-50 text-amber-700'}`}>
                            {card.status === 'sold' ? '已售出' : '待核对'}
                          </span>
                        </div>
                        <div className="mt-1.5 break-all rounded bg-white px-2 py-1.5 font-mono text-[11px] leading-5 text-slate-700 ring-1 ring-inset ring-slate-200/70">
                          {revealed ? card.content : '••••••••••••'}
                        </div>
                        <div className="mt-1.5 flex items-center justify-end gap-1.5">
                          <button
                            type="button"
                            onClick={/* 切换当前卡密的明文显示或重新遮罩。 */ () => buyerOrdersState.toggleRevealCard(card.id)}
                            className="inline-flex items-center gap-1 rounded px-2 py-1 text-[10px] font-bold text-slate-600 transition hover:bg-slate-200/60 hover:text-slate-900"
                          >
                            {revealed ? <EyeOff className="h-3 w-3" /> : <Eye className="h-3 w-3" />}
                            <span>{revealed ? '隐藏明文' : '显示明文'}</span>
                          </button>
                          <button
                            type="button"
                            onClick={/* 复制该条卡密明文到系统剪贴板。 */ () => void buyerOrdersState.copyCardContent(card)}
                            className="inline-flex items-center gap-1 rounded px-2 py-1 text-[10px] font-bold text-sky-700 transition hover:bg-sky-50"
                          >
                            {copied ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                            <span>{copied ? '已复制' : '复制'}</span>
                          </button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </article>
          );
        })}
      </div>
    </aside>
  );
};

export default ChatBuyerOrdersPanel;
