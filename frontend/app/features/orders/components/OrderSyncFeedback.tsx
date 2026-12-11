import { CheckCircle2, RefreshCw, XCircle } from 'lucide-react';
import type { OrderSyncStage } from '../orderActions';

/** syncStageLabels 显示真实服务端阶段及本地收尾，不用百分比推测平台进度。 */
const syncStageLabels: Record<OrderSyncStage, string> = {
  idle: '', starting: '创建同步任务', queued: '后台排队中', running: '闲鱼订单同步中',
  reloading: '更新本地列表', succeeded: '同步完成', partial_failure: '同步部分完成',
  background: '任务仍在后台运行', failed: '同步未完成',
};

/** OrderSyncFeedback 用 stage 展示任务阶段，notice/jobId 提供结果和任务标识，checking/onCheck 控制既有任务的本地核对。 */
export function OrderSyncFeedback({ stage, notice, jobId, checking, onCheck }: {
  /** 当前真实任务阶段或本地收尾阶段。 */ stage: OrderSyncStage;
  /** 结果说明，不包含平台凭证。 */ notice: string | null;
  /** 现有后台任务标识，不触发新同步。 */ jobId: string;
  /** 是否正在执行单次状态核对。 */ checking: boolean;
  /** 查询同一后台任务，不访问平台启动新任务。 */ onCheck: () => Promise<void>;
}) {
  if (stage === 'idle') return null;
  // active 是尚未收到终态的阶段，决定是否显示不定进度动画。
  const active = ['starting', 'queued', 'running', 'reloading', 'background'].includes(stage);
  return <section role="status" aria-live="polite" aria-busy={active} className={`rounded-xl border px-4 py-3 ${stage === 'failed' || stage === 'partial_failure' ? 'border-amber-200 bg-amber-50 text-amber-900' : 'border-blue-100 bg-blue-50 text-blue-900'}`}>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex items-center gap-2 font-bold text-sm">
        {active ? <RefreshCw aria-hidden="true" className="h-4 w-4 animate-spin motion-reduce:animate-none" /> : stage === 'succeeded' ? <CheckCircle2 aria-hidden="true" className="h-4 w-4" /> : <XCircle aria-hidden="true" className="h-4 w-4" />}
        <span>{syncStageLabels[stage]}</span>
      </div>
      {stage === 'background' && jobId && <button type="button" onClick={onCheck} disabled={checking} className="rounded-lg bg-white px-3 py-2 text-xs font-bold disabled:opacity-50">{checking ? '查询中…' : '查看后台状态'}</button>}
    </div>
    {notice && <p className="mt-2 whitespace-pre-line text-sm">{notice}</p>}
    {active && <progress aria-label="订单后台同步进度" className="mt-3 h-1.5 w-full overflow-hidden rounded-full accent-blue-600" />}
    {jobId && <p className="mt-2 break-all text-xs opacity-70">任务：{jobId}</p>}
  </section>;
}
