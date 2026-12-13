import React from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import { navigateToAppRoute } from '../../../../shared/browser/navigation';
import type { CardSaleRecord, CardSaleStatus } from '../models';

// statusLabels 是卡密售出记录状态的中文展示文案。
const statusLabels: Record<CardSaleStatus, string> = { sold: '已售', reserved: '待核对' };

// formatSaleTime 复用全站本地时间格式；无效时间戳显示短横线。
export const formatSaleTime = (
  // ms 是毫秒级 Unix 时间戳。
  ms: number,
): string => (ms > 0 ? formatLocalDateTime(ms) : '-');

// formatCostCents 将整数分成本格式化为人民币元文本；未设置成本时返回短横线。
export const formatCostCents = (
  // costCents 是卡密发出时的单份成本分值。
  costCents: number,
): string => (costCents > 0 ? `¥${(costCents / 100).toFixed(2)}` : '-');

// SaleRecordRowProps 描述售出记录表格行的输入参数。
export interface SaleRecordRowProps {
  // record 是当前行待展示的卡密售出记录 UI 模型。
  record: CardSaleRecord;
  // showCardName 为真时额外展示所属卡密组名称列（全局台账视角）。
  showCardName?: boolean;
  // onNavigate 是跨页跳转前的可选回调，便于调用方关闭当前弹窗并清理明文。
  onNavigate?: () => void;
}

// SaleRecordRow 渲染单条卡密售出记录表格行，提供订单、买家聊天与自动化运行时间线无刷新溯源跳转。
export const SaleRecordRow: React.FC<SaleRecordRowProps> = ({ record, showCardName = false, onNavigate }) => {
  // canOpenOrder 表示当前记录具备可定位的平台订单号。
  const canOpenOrder = Boolean(record.orderId);
  // canOpenChat 表示当前记录同时具备所属账号与买家标识，可跳转到买家会话。
  const canOpenChat = Boolean(record.cookieId && record.buyerId);
  // canOpenRun 表示当前记录关联了自动化运行实例，可跳转到对应运行时间线。
  const canOpenRun = record.runId > 0;
  // buyerPrimaryText 是买家列的主展示名称，优先使用买家昵称并回退买家标识。
  const buyerPrimaryText = record.buyerName || record.buyerId || '-';

  // handleOpenOrder 跳转到订单中心并定位到该记录对应订单详情。
  const handleOpenOrder = () => {
    if (!canOpenOrder) return;
    onNavigate?.();
    navigateToAppRoute('/app/orders', { order_id: record.orderId, search: record.orderId });
  };

  // handleOpenChat 跳转到聊天中心并定位到该账号与买家的会话。
  const handleOpenChat = () => {
    if (!canOpenChat) return;
    onNavigate?.();
    navigateToAppRoute('/app/chat', { account_id: record.cookieId, buyer_id: record.buyerId });
  };

  // handleOpenRun 跳转到规则日志页并自动打开对应的自动化运行时间线抽屉。
  const handleOpenRun = () => {
    if (!canOpenRun) return;
    onNavigate?.();
    navigateToAppRoute('/app/rules', { tab: 'logs', order_id: record.orderId, run_id: record.runId });
  };

  return (
    <tr className="border-b border-gray-50 align-top">
      <td className="px-3 py-2 font-mono text-xs break-all">{record.content}</td>
      <td className="px-3 py-2 whitespace-nowrap">
        <span className={`rounded-md px-2 py-0.5 text-[11px] font-bold ${record.status === 'sold' ? 'bg-green-50 text-green-600' : 'bg-amber-50 text-amber-600'}`}>
          {statusLabels[record.status]}
        </span>
      </td>
      {showCardName && (
        <td className="px-3 py-2 text-xs font-medium text-gray-700">{record.cardName || '-'}</td>
      )}
      <td className="px-3 py-2 text-xs whitespace-nowrap font-mono text-gray-700">
        {formatCostCents(record.costCents)}
      </td>
      <td className="px-3 py-2 font-mono text-xs whitespace-nowrap">
        {canOpenOrder ? (
          <button
            type="button"
            onClick={handleOpenOrder}
            className="text-blue-600 hover:text-blue-800 hover:underline font-semibold text-left"
            title="跳转到订单中心查看订单详情"
          >
            {record.orderId}
          </button>
        ) : '-'}
      </td>
      <td className="px-3 py-2 text-xs">
        <div className="space-y-1">
          {canOpenChat ? (
            <button
              type="button"
              onClick={handleOpenChat}
              className="text-blue-600 hover:text-blue-800 hover:underline font-medium text-left block"
              title="跳转到聊天中心联系买家"
            >
              {buyerPrimaryText}
            </button>
          ) : (
            <span className="text-gray-700 block">{buyerPrimaryText}</span>
          )}
          {record.buyerNote && (
            <span className="inline-block rounded-md bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-700">
              {record.buyerNote}
            </span>
          )}
          {record.buyerName && record.buyerId && (
            <span className="block font-mono text-[11px] text-gray-400">{record.buyerId}</span>
          )}
        </div>
      </td>
      <td className="px-3 py-2 font-mono text-xs whitespace-nowrap">
        {canOpenRun ? (
          <button
            type="button"
            onClick={handleOpenRun}
            className="rounded-md bg-blue-50 px-2 py-0.5 text-[11px] font-bold text-blue-700 hover:bg-blue-100 transition-colors"
            title="跳转到自动化日志查看运行时间线"
          >
            #{record.runId}
          </button>
        ) : '-'}
      </td>
      <td className="px-3 py-2 text-xs">{record.cookieId || '-'}</td>
      <td className="px-3 py-2 text-xs whitespace-nowrap">{formatSaleTime(record.soldAtMs)}</td>
    </tr>
  );
};
