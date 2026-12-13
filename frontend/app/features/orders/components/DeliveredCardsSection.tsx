import { Copy, ExternalLink, ScrollText } from 'lucide-react';
import React,{ useState } from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import { navigateToAppRoute } from '../../../../shared/browser/navigation';
import { useOrderDeliveredCards } from '../deliveredCards';

// DeliveredCardsSectionProps 描述已发卡密区块需要的订单号与可选跳转关闭回调。
export interface DeliveredCardsSectionProps {
  // orderId 是被查看的订单号；组件以它作为 key 挂载，切换订单会重新加载。
  orderId: string;
  // onNavigate 在用户点击跨页溯源入口前触发，便于关闭当前订单详情弹窗。
  onNavigate?: () => void;
}

// DeliveredCardsSection 在订单详情中展示该订单自动发货时发出的卡密，明文显示、支持复制，并提供卡密组与发货时间线溯源跳转。
export const DeliveredCardsSection: React.FC<DeliveredCardsSectionProps> = ({ orderId, onNavigate }) => {
  // delivered 是该订单已发卡密的加载状态。
  const delivered = useOrderDeliveredCards(orderId);
  // copiedId 是刚复制成功的记录标识，用于短暂显示“已复制”；属于瞬时 UI 状态。
  const [copiedId, setCopiedId] = useState<number | null>(null);

  // copyContent 把卡密写入剪贴板；剪贴板不可用时静默忽略，内容仍可手动选中复制。
  const copyContent = async (id: number, content: string) => {
    try {
      await navigator.clipboard.writeText(content);
      setCopiedId(id);
    } catch {
      setCopiedId(null);
    }
  };

  // openCardGroup 跳转到卡密库存页并自动打开对应卡密组的已售页签。
  const openCardGroup = (
    // cardId 是目标卡密组主键。
    cardId: number,
  ) => {
    if (cardId <= 0) return;
    onNavigate?.();
    navigateToAppRoute('/app/cards', { card_id: cardId, tab: 'sold' });
  };

  // openRunTimeline 跳转到规则日志页并定位到本次自动发货运行时间线。
  const openRunTimeline = (
    // targetOrderId 是运行关联订单号。
    targetOrderId: string,
    // runId 是自动化运行标识。
    runId: number,
  ) => {
    if (runId <= 0) return;
    onNavigate?.();
    navigateToAppRoute('/app/rules', { tab: 'logs', order_id: targetOrderId, run_id: runId });
  };

  return (
    <div className="space-y-4">
      <h4 className="text-lg font-bold text-gray-800">已发卡密</h4>
      {delivered.loading && <p role="status" className="text-sm text-gray-500">加载中…</p>}
      {delivered.error && (
        <div role="alert" className="text-sm text-red-600">
          {delivered.error} <button type="button" className="underline" onClick={delivered.reload}>重试</button>
        </div>
      )}
      {delivered.cards && delivered.cards.length === 0 && !delivered.loading && (
        <p className="text-sm text-gray-400">暂无自动发货卡密记录（升级前的订单、人工发货或非卡密发货不会产生记录）。</p>
      )}
      {delivered.cards && delivered.cards.length > 0 && (
        <ul className="space-y-2">
          {delivered.cards.map(/* card 是该订单发出的一条卡密。 */ card => (
            <li key={card.id} className="flex items-start justify-between gap-3 rounded-xl bg-gray-50 p-3">
              <div className="min-w-0 space-y-1">
                <div className="break-all font-mono text-sm font-bold text-gray-900">{card.content}</div>
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-gray-500">
                  {card.cardId > 0 ? (
                    <button
                      type="button"
                      onClick={/* 跳转到该卡密组的已售台账。 */ () => openCardGroup(card.cardId)}
                      className="inline-flex items-center gap-1 font-semibold text-blue-600 hover:text-blue-800 hover:underline"
                      title="跳转到卡密库存查看该卡密组已售记录"
                    >
                      {card.cardName}
                      <ExternalLink className="h-3 w-3" />
                    </button>
                  ) : (
                    <span>{card.cardName}</span>
                  )}
                  {card.costCents > 0 && (
                    <span className="rounded-md bg-white px-1.5 py-0.5 font-mono text-[11px] text-gray-700 border border-gray-200">
                      成本 ¥{(card.costCents / 100).toFixed(2)}
                    </span>
                  )}
                  <span>· {formatLocalDateTime(card.deliveredAtMs)}</span>
                  {card.status === 'reserved' && <span className="rounded-md bg-amber-50 px-2 py-0.5 font-bold text-amber-600">待核对</span>}
                  {card.runId > 0 && (
                    <button
                      type="button"
                      onClick={/* 跳转到自动化日志查看本次发货运行时间线。 */ () => openRunTimeline(card.orderId || orderId, card.runId)}
                      className="inline-flex items-center gap-1 rounded-md bg-blue-50 px-2 py-0.5 font-bold text-blue-700 hover:bg-blue-100 transition-colors"
                    >
                      <ScrollText className="h-3 w-3" />
                      查看发货时间线
                    </button>
                  )}
                </div>
              </div>
              <button type="button" onClick={/* 点击复制该条卡密。 */ () => void copyContent(card.id, card.content)} aria-label={`复制卡密 ${card.content}`}
                className="shrink-0 rounded-lg p-1.5 text-gray-400 hover:bg-gray-100 hover:text-black">
                {copiedId === card.id ? <span className="text-xs font-bold text-green-600">已复制</span> : <Copy className="h-4 w-4" />}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
};
