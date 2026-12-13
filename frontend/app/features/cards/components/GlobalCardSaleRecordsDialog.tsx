import { Download, RefreshCw, RotateCcw, Search, X } from 'lucide-react';
import React, { useState } from 'react';
import { createPortal } from 'react-dom';
import { useGlobalCardSaleExport, useGlobalCardSaleRecords } from '../globalSaleRecords';
import type { Card, CardSaleStatus } from '../models';
import { SaleRecordRow } from './SaleRecordRow';

// GlobalCardSaleRecordsDialogProps 描述全站卡密溯源台账弹窗所需的可选卡密组列表和关闭回调。
export interface GlobalCardSaleRecordsDialogProps {
  // cards 是当前用户拥有的卡密组摘要，用于按卡密组维度快速筛选。
  cards?: Card[];
  // onClose 在用户关闭或跨页跳转时调用；弹窗卸载即取消在途请求并清空卡密明文。
  onClose: () => void;
}

// GlobalCardSaleRecordsDialog 提供全站卡密售出台账的全局检索、状态与卡密组筛选、分页浏览、CSV 导出及跨页溯源入口。
export const GlobalCardSaleRecordsDialog: React.FC<GlobalCardSaleRecordsDialogProps> = ({ cards = [], onClose }) => {
  // searchInput 保存尚未提交的全局检索草稿，点击搜索或回车后写入查询条件。
  const [searchInput, setSearchInput] = useState('');
  // sales 管理全局售出台账分页请求、取消与代次隔离。
  const sales = useGlobalCardSaleRecords();
  // exporter 管理全局台账 CSV 导出请求生命周期。
  const exporter = useGlobalCardSaleExport();

  // handleSubmitSearch 提交全局搜索词并回到第一页。
  const handleSubmitSearch = (
    // event 是搜索表单提交事件。
    event: React.FormEvent<HTMLFormElement>,
  ) => {
    event.preventDefault();
    sales.applySearch(searchInput);
  };

  // handleResetFilters 清空搜索草稿与全部筛选维度。
  const handleResetFilters = () => {
    setSearchInput('');
    sales.resetFilters();
  };

  // handleExport 按当前生效的全局筛选条件导出 CSV（不含分页参数）。
  const handleExport = () => {
    void exporter.runExport({
      cardId: sales.query.cardId,
      accountId: sales.query.accountId,
      status: sales.query.status,
      orderId: sales.query.orderId,
      buyerId: sales.query.buyerId,
      search: sales.query.search,
      startAt: sales.query.startAt,
      endAt: sales.query.endAt,
    });
  };

  // hasActiveFilters 表示当前是否存在任意生效筛选条件，用于决定是否展示重置按钮。
  const hasActiveFilters = Boolean(
    sales.query.search || sales.query.status || sales.query.cardId || sales.query.accountId || sales.query.orderId || sales.query.buyerId,
  );

  return createPortal(
    <div className="modal-overlay-centered">
      <div className="modal-container" style={{ maxWidth: '76rem', maxHeight: '90vh' }} role="dialog" aria-label="全局卡密溯源台账">
        <div className="modal-header">
          <div>
            <h3 className="text-2xl font-extrabold text-gray-900">全局卡密溯源台账</h3>
            <p className="mt-1 text-xs text-gray-500">按卡密明文片段、订单号、买家昵称或备注、商品或卡密组全站反查；关闭弹窗即清空当前明文。</p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭全局卡密溯源"
            className="p-2 rounded-xl hover:bg-gray-100 transition-colors"
          >
            <X className="w-5 h-5 text-gray-500" />
          </button>
        </div>

        <div className="modal-body space-y-4">
          <div className="flex flex-wrap items-center gap-2">
            <form className="flex flex-1 min-w-[260px] items-center gap-2" onSubmit={handleSubmitSearch}>
              <input
                aria-label="全局搜索卡密台账"
                value={searchInput}
                onChange={/* event 更新全局搜索草稿文本。 */ event => setSearchInput(event.target.value)}
                placeholder="搜索卡密明文片段、订单号、买家昵称/备注、商品或卡密组"
                className="ios-input flex-1 px-3 py-2 rounded-xl text-sm"
              />
              <button
                type="submit"
                aria-label="搜索台账"
                className="px-3 py-2 rounded-xl bg-gray-900 text-white hover:bg-black text-sm font-bold flex items-center gap-1.5"
              >
                <Search className="w-4 h-4" />
                搜索
              </button>
            </form>

            <select
              aria-label="全局状态筛选"
              value={sales.query.status}
              onChange={/* event 切换售出状态筛选条件。 */ event => sales.setStatus(event.target.value as CardSaleStatus | '')}
              className="ios-input px-3 py-2 rounded-xl text-sm"
            >
              <option value="">全部状态</option>
              <option value="sold">已售</option>
              <option value="reserved">待核对</option>
            </select>

            {cards.length > 0 && (
              <select
                aria-label="按卡密组筛选"
                value={sales.query.cardId ? String(sales.query.cardId) : ''}
                onChange={/* event 切换卡密组维度筛选条件。 */ event => sales.setCardId(event.target.value ? Number(event.target.value) : undefined)}
                className="ios-input px-3 py-2 rounded-xl text-sm max-w-[14rem]"
              >
                <option value="">全部卡密组</option>
                {cards.map(/* card 是可供筛选的卡密组摘要。 */ card => (
                  <option key={card.id} value={card.id}>{card.name}</option>
                ))}
              </select>
            )}

            {hasActiveFilters && (
              <button
                type="button"
                onClick={handleResetFilters}
                className="px-3 py-2 rounded-xl bg-gray-100 hover:bg-gray-200 text-gray-700 text-sm font-bold flex items-center gap-1.5"
              >
                <RotateCcw className="w-4 h-4" />
                重置
              </button>
            )}

            <button
              type="button"
              onClick={handleExport}
              disabled={exporter.exporting}
              className="ml-auto px-4 py-2 rounded-xl bg-gray-100 hover:bg-gray-200 font-bold text-sm flex items-center gap-2 disabled:opacity-50"
            >
              <Download className="w-4 h-4" />
              {exporter.exporting ? '导出中…' : '导出 CSV'}
            </button>
          </div>

          {exporter.exportError && (
            <div role="alert" className="text-red-600 text-sm">{exporter.exportError}</div>
          )}

          {sales.error && (
            <div role="alert" className="text-red-600 text-sm flex items-center gap-2">
              {sales.error}
              <button type="button" onClick={sales.reload} className="flex items-center gap-1 underline">
                <RefreshCw className="w-3 h-3" />
                重试
              </button>
            </div>
          )}

          {sales.loading && <p role="status" className="text-gray-500 text-sm">加载中…</p>}

          {sales.page && sales.page.records.length === 0 && !sales.loading && !sales.error && (
            <p className="py-10 text-center text-gray-400">暂无匹配的售出记录。</p>
          )}

          {sales.page && sales.page.records.length > 0 && (
            <div className="overflow-x-auto rounded-xl border border-gray-100">
              <table className="w-full text-left">
                <thead>
                  <tr className="text-xs text-gray-400 border-b border-gray-100 whitespace-nowrap">
                    <th className="px-3 py-2">卡密</th>
                    <th className="px-3 py-2">状态</th>
                    <th className="px-3 py-2">卡密组</th>
                    <th className="px-3 py-2">成本</th>
                    <th className="px-3 py-2">订单号</th>
                    <th className="px-3 py-2">买家</th>
                    <th className="px-3 py-2">自动化运行</th>
                    <th className="px-3 py-2">账号</th>
                    <th className="px-3 py-2">时间</th>
                  </tr>
                </thead>
                <tbody>
                  {sales.page.records.map(/* record 是当前页的一条全站售出记录。 */ record => (
                    <SaleRecordRow key={record.id} record={record} showCardName onNavigate={onClose} />
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {sales.page && (
            <div className="flex items-center justify-between text-sm text-gray-500">
              <span>共 {sales.page.total} 条</span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={/* 点击翻到上一页。 */ () => sales.setPage(sales.query.page - 1)}
                  disabled={sales.query.page <= 1}
                  className="px-3 py-1.5 rounded-lg bg-gray-100 disabled:opacity-50"
                >
                  上一页
                </button>
                <span>{sales.query.page} / {sales.page.totalPages}</span>
                <button
                  type="button"
                  onClick={/* 点击翻到下一页。 */ () => sales.setPage(sales.query.page + 1)}
                  disabled={sales.query.page >= sales.page.totalPages}
                  className="px-3 py-1.5 rounded-lg bg-gray-100 disabled:opacity-50"
                >
                  下一页
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
};
