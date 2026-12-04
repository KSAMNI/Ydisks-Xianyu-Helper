import { AlertCircle,CheckCircle2,Loader2,PlayCircle,X } from 'lucide-react';
import React from 'react';
import { useManualRuleTrigger } from '../useManualRuleTrigger';

/** triggerTypeLabels 把两类允许人工触发的规则类型映射为操作者可见的中文标签。 */
const triggerTypeLabels: Record<string, string> = {
  order_paid: '付款后自动发货',
  buyer_reviewed: '评价后发送赠品',
};

/** ManualRuleTriggerDialogProps 描述聊天内手动触发对话框的账号上下文与关闭回调。 */
export interface ManualRuleTriggerDialogProps {
  /** open 控制对话框是否挂载到页面。 */
  open: boolean;
  /** accountID 是当前会话所属账号标识，规则列表按该账号过滤。 */
  accountID: string;
  /** onClose 关闭对话框；执行中的请求由 Hook 自行取消。 */
  onClose: () => void;
}

/** ManualRuleTriggerDialog 让操作者在聊天内对指定订单手动执行一条已启用的自动化规则。 */
export const ManualRuleTriggerDialog: React.FC<ManualRuleTriggerDialogProps> = ({ open, accountID, onClose }) => {
  // trigger 保存订单号输入、规则列表、选择状态与执行结果。
  const trigger = useManualRuleTrigger({ open, accountID });

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[70] flex items-center justify-center bg-slate-950/55 p-3 backdrop-blur-[2px] sm:p-6" onMouseDown={/* 当前回调只在点击遮罩本身时关闭对话框，避免误触中断输入。 */ event => { if (event.target === event.currentTarget) onClose(); }}>
      <div role="dialog" aria-modal="true" aria-labelledby="chat-manual-rule-title" className="flex max-h-[min(680px,88vh)] w-full max-w-lg flex-col overflow-hidden rounded-[24px] bg-white shadow-2xl">
        <header className="flex shrink-0 items-start justify-between gap-4 border-b border-slate-200 bg-slate-50/70 px-5 py-4">
          <div className="flex items-center gap-2">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-sky-100 text-sky-600"><PlayCircle className="h-5 w-5" /></span>
            <div>
              <h2 id="chat-manual-rule-title" className="text-base font-black tracking-tight text-slate-900">手动触发自动化规则</h2>
              <p className="text-xs font-medium text-slate-500">人工触发绕过自动发货开关与评价时间窗，仍校验账号与订单归属</p>
            </div>
          </div>
          <button type="button" onClick={/* 当前回调关闭手动触发对话框。 */ onClose} className="rounded-xl p-2 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700" aria-label="关闭手动触发"><X className="h-5 w-5" /></button>
        </header>

        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">
          <label className="block">
            <span className="text-xs font-black text-slate-700">订单号</span>
            <input value={trigger.orderID} onChange={/* 当前回调只更新订单号输入，不发起请求。 */ event => trigger.setOrderID(event.target.value)} maxLength={64} placeholder="填写需要人工处理的订单号" className="mt-1.5 h-10 w-full rounded-xl border border-slate-200 bg-white px-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-sky-400 focus:ring-4 focus:ring-sky-100" />
            <span className="mt-1 block text-[11px] font-medium text-slate-400">后端会复核订单与规则是否属于同一账号，跨账号订单会被拒绝。</span>
          </label>

          <div className="mt-4">
            <div className="text-xs font-black text-slate-700">已启用规则</div>
            {trigger.loading ? (
              <div className="flex items-center gap-2 py-6 text-xs font-semibold text-slate-400"><Loader2 className="h-4 w-4 animate-spin text-sky-500" />正在加载规则</div>
            ) : trigger.rules.length === 0 ? (
              <div className="py-6 text-xs font-medium text-slate-400">当前账号没有可手动触发的已启用规则（仅支持付款发货与评价赠品）。</div>
            ) : (
              <ul className="mt-2 space-y-2">
                {trigger.rules.map(/* rule 是当前账号可人工触发的单条规则。 */ rule => {
                  // selected 表示当前规则是操作者选中的待确认对象。
                  const selected = trigger.selectedRuleID === rule.id;
                  return (
                    <li key={rule.id}>
                      <button type="button" onClick={/* 当前回调记录选中规则，等待二次确认执行。 */ () => trigger.selectRule(rule.id)} aria-pressed={selected} className={`flex w-full items-center justify-between gap-3 rounded-xl border px-3 py-2.5 text-left transition ${selected ? 'border-sky-400 bg-sky-50 text-sky-900' : 'border-slate-200 bg-white text-slate-700 hover:border-sky-200'}`}>
                        <span className="min-w-0">
                          <span className="block truncate text-sm font-bold">{rule.name}</span>
                          <span className="mt-0.5 block text-[11px] font-medium text-slate-500">{triggerTypeLabels[rule.trigger_type] || rule.trigger_type}</span>
                        </span>
                        {selected && <CheckCircle2 className="h-4 w-4 shrink-0 text-sky-500" />}
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>

          {trigger.notice && <div className="mt-4 flex items-start gap-2 rounded-xl border border-emerald-100 bg-emerald-50 px-3 py-2 text-xs font-semibold leading-5 text-emerald-700"><CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" /><span>{trigger.notice}</span></div>}
          {trigger.error && <div className="mt-4 flex items-start gap-2 rounded-xl border border-red-100 bg-red-50 px-3 py-2 text-xs font-medium leading-5 text-red-700"><AlertCircle className="mt-0.5 h-4 w-4 shrink-0" /><span>{trigger.error}</span></div>}
        </div>

        <footer className="flex shrink-0 items-center justify-end gap-2 border-t border-slate-200 bg-white px-5 py-3">
          <button type="button" onClick={/* 当前回调关闭对话框并放弃本次手动触发。 */ onClose} className="rounded-xl px-4 py-2 text-sm font-bold text-slate-600 transition hover:bg-slate-100">取消</button>
          <button type="button" onClick={/* 当前回调提交订单号与已选规则的二次确认执行。 */ () => void trigger.run()} disabled={!trigger.canSubmit} className="flex items-center gap-2 rounded-xl bg-sky-500 px-4 py-2 text-sm font-bold text-white shadow-md shadow-sky-100 transition hover:bg-sky-600 disabled:cursor-not-allowed disabled:bg-slate-300 disabled:shadow-none">
            {trigger.running ? <Loader2 className="h-4 w-4 animate-spin" /> : <PlayCircle className="h-4 w-4" />}{trigger.running ? '执行中' : '确认执行'}
          </button>
        </footer>
      </div>
    </div>
  );
};

export default ManualRuleTriggerDialog;
