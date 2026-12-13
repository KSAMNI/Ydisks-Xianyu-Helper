import { ChevronLeft,ChevronRight,RefreshCw,Search } from 'lucide-react';
import React,{ useEffect,useRef,useState } from 'react';
import { clearUrlSearchParams,readUrlSearchParam } from '../../../../shared/browser/navigation';
import { useAutomationAuditLog } from '../auditLog';
import type { AutomationAuditStatus } from '../auditModels';
import type { AutomationAuditPanelProps } from '../types';
import { auditActionLabel,auditEventTypeLabel,auditSourceLabel,auditStatusMeta,auditStatusOptions,auditTriggerLabel,auditTriggerOptions } from '../auditState';
import AuditRunDrawer from './AuditRunDrawer';

// SelectedAuditRun 描述待在抽屉中展示的自动化运行时间线目标。
interface SelectedAuditRun {
  // runId 是自动化运行标识。
  runId: number;
  // orderId 是该运行关联的订单号。
  orderId: string;
}

// parsePositiveRunId 将字符串形式的 run_id 规范化为正整数；非法值返回 0。
const parsePositiveRunId = (
  // raw 是原始查询参数文本。
  raw: string,
): number => {
  // parsed 是转换后的数值。
  const parsed = Number(raw);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : 0;
};

// AutomationAuditPanel 展示自动化规则的全部行为日志：成功、失败、排队、跳过、待人工和已取消，并支持深链预填与运行抽屉定位。
const AutomationAuditPanel: React.FC<AutomationAuditPanelProps> = ({
  accountId,
  accountLabel,
  initialOrderId,
  initialRunId,
  deepLinkNonce = 0,
}) => {
  // initialUrlParams 仅在面板独立挂载且父级未传深链参数时兜底读取一次地址栏参数。
  const initialUrlParams = useRef<{ /** orderId 是地址栏读取到的订单号。 */ orderId: string; /** runId 是地址栏读取到的运行标识。 */ runId: number } | null>(null);
  if (initialUrlParams.current === null) {
    // urlOrderId 是地址栏中的 order_id 参数。
    const urlOrderId = initialOrderId ? '' : readUrlSearchParam('order_id');
    // urlRunId 是地址栏中的 run_id 参数。
    const urlRunId = initialRunId ? 0 : parsePositiveRunId(readUrlSearchParam('run_id'));
    initialUrlParams.current = { orderId: urlOrderId, runId: urlRunId };
  }
  // effectiveInitialOrderId 是首次挂载时生效的订单号筛选初值。
  const effectiveInitialOrderId = (initialOrderId ?? initialUrlParams.current.orderId).trim();
  // effectiveInitialRunId 是首次挂载时生效的自动打开运行标识。
  const effectiveInitialRunId = initialRunId && initialRunId > 0 ? initialRunId : initialUrlParams.current.runId;
  // log 保存规则日志当前页、筛选条件和操作。
  const log = useAutomationAuditLog(accountId, effectiveInitialOrderId);
  // searchDraft 是订单号搜索输入框的草稿，提交后才应用到查询。
  const [searchDraft, setSearchDraft] = useState(effectiveInitialOrderId);
  // selected 是当前打开时间线的运行目标；为 null 表示未打开。
  const [selected, setSelected] = useState<SelectedAuditRun | null>(
    effectiveInitialRunId > 0 ? { runId: effectiveInitialRunId, orderId: effectiveInitialOrderId } : null,
  );
  // handledNonceRef 记录最近一次由父级深链触发并处理的序号，避免重复覆盖用户手动操作。
  const handledNonceRef = useRef(deepLinkNonce);

  useEffect(
    // 独立深链清理与 popstate 监听副作用：当面板直接消费 URL 参数时清理地址栏并在历史变化时响应新参数。
    () => {
      if (initialUrlParams.current && (initialUrlParams.current.orderId || initialUrlParams.current.runId > 0)) {
        clearUrlSearchParams(['tab', 'order_id', 'run_id']);
      }
      // handlePopState 响应面板直接挂载期间的浏览器深链参数更新。
      const handlePopState = () => {
        // nextOrderId 是地址栏更新后的订单号参数。
        const nextOrderId = readUrlSearchParam('order_id');
        // nextRunId 是地址栏更新后的运行标识参数。
        const nextRunId = parsePositiveRunId(readUrlSearchParam('run_id'));
        if (!nextOrderId && nextRunId <= 0) return;
        clearUrlSearchParams(['tab', 'order_id', 'run_id']);
        if (nextOrderId) {
          setSearchDraft(nextOrderId);
          log.applySearch(nextOrderId);
        }
        if (nextRunId > 0) {
          setSelected({ runId: nextRunId, orderId: nextOrderId });
        }
      };
      window.addEventListener('popstate', handlePopState);
      return /* 清理函数移除 popstate 监听器。 */ () => window.removeEventListener('popstate', handlePopState);
    },
    [log.applySearch],
  );

  useEffect(
    // 父级深链同步副作用：当 Rules 页面再次消费深链并递增 deepLinkNonce 时同步搜索词与运行抽屉。
    () => {
      if (deepLinkNonce === handledNonceRef.current) return;
      handledNonceRef.current = deepLinkNonce;
      // nextOrderId 是新一轮深链传入的规范化订单号。
      const nextOrderId = (initialOrderId ?? '').trim();
      if (nextOrderId) {
        setSearchDraft(nextOrderId);
        log.applySearch(nextOrderId);
      }
      if (initialRunId && initialRunId > 0) {
        setSelected({ runId: initialRunId, orderId: nextOrderId });
      }
    },
    [deepLinkNonce, initialOrderId, initialRunId, log.applySearch],
  );

  // events 是当前页事件。
  const events = log.page?.events ?? [];
  // totalPages 是总页数，首次加载完成前按 1 处理。
  const totalPages = log.page?.totalPages ?? 1;
  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <select value={log.query.status} onChange={/* 当前回调切换状态筛选。 */ event => log.setStatus(event.target.value as AutomationAuditStatus | '')} className="ios-input px-4 py-2.5 rounded-2xl text-sm" aria-label="状态筛选">
          <option value="">全部状态</option>
          {auditStatusOptions.map(/* option 是一个状态选项。 */ option => <option key={option.value} value={option.value}>{option.label}</option>)}
        </select>
        <select value={log.query.triggerType} onChange={/* 当前回调切换触发类型筛选。 */ event => log.setTriggerType(event.target.value)} className="ios-input px-4 py-2.5 rounded-2xl text-sm" aria-label="触发类型筛选">
          <option value="">全部触发</option>
          {auditTriggerOptions.map(/* option 是一个触发类型选项。 */ option => <option key={option.value} value={option.value}>{option.label}</option>)}
        </select>
        <form className="flex items-center gap-2" onSubmit={/* 当前回调提交订单号搜索。 */ event => { event.preventDefault(); log.applySearch(searchDraft); }}>
          <input value={searchDraft} onChange={/* 当前回调更新搜索草稿。 */ event => setSearchDraft(event.target.value)} placeholder="按订单号搜索" className="ios-input px-4 py-2.5 rounded-2xl text-sm w-48" aria-label="订单号搜索" />
          <button type="submit" className="p-2.5 rounded-2xl bg-gray-100 hover:bg-gray-200" aria-label="搜索"><Search className="w-4 h-4" /></button>
        </form>
        <label className="inline-flex items-center gap-2 text-sm text-gray-600">
          <input type="checkbox" checked={log.autoRefresh} onChange={/* 当前回调切换自动刷新。 */ event => log.setAutoRefresh(event.target.checked)} />
          自动刷新
        </label>
        <button type="button" onClick={log.reload} className="inline-flex items-center gap-2 px-4 py-2.5 rounded-2xl bg-gray-100 hover:bg-gray-200 text-sm font-bold text-gray-700">
          <RefreshCw className={`w-4 h-4 ${log.loading ? 'animate-spin' : ''}`} />
          刷新日志
        </button>
      </div>

      {log.error ? <p className="text-sm text-red-600">{log.error}</p> : null}

      <div className="overflow-x-auto rounded-2xl border border-gray-100 bg-white">
        <table className="w-full text-left text-sm">
          <thead className="bg-gray-50 text-xs text-gray-500">
            <tr>
              <th className="px-4 py-3">时间</th>
              <th className="px-4 py-3">账号</th>
              <th className="px-4 py-3">订单</th>
              <th className="px-4 py-3">触发</th>
              <th className="px-4 py-3">行为</th>
              <th className="px-4 py-3">状态</th>
              <th className="px-4 py-3">内容 / 原因</th>
            </tr>
          </thead>
          <tbody>
            {events.map(/* event 是当前页的一条事件。 */ event => {
              // meta 是该事件状态的徽标信息。
              const meta = auditStatusMeta(event.status);
              return (
                <tr key={event.id} className={`border-t border-gray-50 ${event.runId > 0 ? 'cursor-pointer hover:bg-gray-50' : ''}`} onClick={/* 当前回调在事件关联运行时打开时间线。 */ () => { if (event.runId > 0) setSelected({ runId: event.runId, orderId: event.orderId }); }}>
                  <td className="px-4 py-3 whitespace-nowrap text-gray-500">{new Date(event.createdAtMs).toLocaleString()}</td>
                  <td className="px-4 py-3">{accountLabel(event.cookieId)}</td>
                  <td className="px-4 py-3 font-mono text-xs">{event.orderId || '-'}</td>
                  <td className="px-4 py-3">{auditTriggerLabel(event.triggerType)}<span className="block text-xs text-gray-400">{auditSourceLabel(event.source)}</span></td>
                  <td className="px-4 py-3">{auditEventTypeLabel(event.eventType)}{event.actionType ? ` · ${auditActionLabel(event.actionType)}` : ''}</td>
                  <td className="px-4 py-3"><span className={`px-2.5 py-1 rounded-full text-xs font-bold ${meta.badgeClass}`}>{meta.label}</span></td>
                  <td className="px-4 py-3 max-w-xs">
                    {event.summary ? <p className="text-gray-800">{event.summary}</p> : null}
                    {event.reason ? <p className={event.status === 'success' ? 'text-gray-500' : 'text-red-600'}>{event.reason}</p> : null}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {events.length === 0 && !log.loading ? <div className="text-center py-16 text-gray-400">暂无规则日志</div> : null}
      </div>

      <div className="flex items-center justify-between text-sm text-gray-500">
        <span>共 {log.page?.total ?? 0} 条</span>
        <div className="flex items-center gap-2">
          <button type="button" disabled={log.query.page <= 1} onClick={/* 当前回调跳转上一页。 */ () => log.setPage(log.query.page - 1)} className="p-2 rounded-xl bg-gray-100 disabled:opacity-40" aria-label="上一页"><ChevronLeft className="w-4 h-4" /></button>
          <span>第 {log.query.page} 页 / 共 {totalPages} 页</span>
          <button type="button" disabled={log.query.page >= totalPages} onClick={/* 当前回调跳转下一页。 */ () => log.setPage(log.query.page + 1)} className="p-2 rounded-xl bg-gray-100 disabled:opacity-40" aria-label="下一页"><ChevronRight className="w-4 h-4" /></button>
        </div>
      </div>

      {selected ? <AuditRunDrawer key={selected.runId} runId={selected.runId} orderId={selected.orderId} onClose={/* 当前回调关闭时间线弹层。 */ () => setSelected(null)} /> : null}
    </section>
  );
};

export default AutomationAuditPanel;
