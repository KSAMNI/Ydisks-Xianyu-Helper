import { useState } from 'react';
import type { AccountDetail } from '../api';
import { useOrderDetailActions } from '../detailActions';

/** OrderDetailActionsSection 按 orderId 生命周期展示人工动作；accounts/accountName 提供非敏感候选账号与名称。 */
export function OrderDetailActionsSection({ orderId, accounts, accountName }: {
  /** 当前详情对应的平台订单号。 */ orderId: string;
  /** 当前用户拥有的非敏感账号摘要。 */ accounts: AccountDetail[];
  /** 将候选账号标识转换为可读名称。 */ accountName: (cookieId: string) => string;
}) {
  // target/setTarget 保存人工选定的真实卖家草稿，弹窗按订单 key 重新挂载时清空。
  const [target, setTarget] = useState('');
  // actions 拥有当前订单的读取、审批、撤销与赠品提交生命周期。
  const actions = useOrderDetailActions(orderId);
  return <section className="space-y-3 rounded-xl border border-amber-200 bg-amber-50 p-4">
    <h4 className="text-lg font-bold text-gray-800">人工处理</h4>
    <p className="text-xs text-gray-600">补发沿用自动评价幂等保护，不记录平台评价。若发送结果未知，请先核对运行记录，不要重复提交。</p>
    <button className="rounded-lg bg-black px-4 py-2 text-sm font-bold text-white disabled:opacity-50" disabled={actions.busy} onClick={actions.gift}>补发评价赠品</button>
    <div className="space-y-2 border-t border-amber-200 pt-3">
      <p className="text-sm font-bold">真实卖家归属审批</p>
      <p className="text-xs text-gray-600">仅记录人工授权，随后同步订单核验平台卖家身份；不会直接改挂、重发卡密或解除停单。</p>
      {actions.loading ? <p className="text-sm">正在读取授权…</p> : <p className="text-sm">{actions.approval ? `已授权：${accountName(actions.approval.target_cookie_id)}` : '尚无授权'}</p>}
      <div className="flex flex-wrap gap-2">
        <select aria-label="真实卖家账号" value={target} disabled={actions.busy || actions.loading} onChange={/* event 提供人工选定账号，不自动提交。 */ event => setTarget(event.target.value)} className="ios-input rounded-lg px-3 py-2 text-sm">
          <option value="">请选择真实卖家账号</option>
          {accounts.map(/* account 是当前用户拥有的候选卖家摘要。 */ account => <option key={account.id} value={account.id}>{accountName(account.id)}</option>)}
        </select>
        <button disabled={!target || actions.busy || actions.loading} onClick={/* 明确点击后由 Hook 再次确认授权语义。 */ () => actions.approve(target)} className="rounded-lg bg-white px-3 py-2 text-sm font-bold disabled:opacity-50">确认授权</button>
        <button disabled={!actions.approval || actions.busy || actions.loading} onClick={actions.revoke} className="rounded-lg bg-white px-3 py-2 text-sm font-bold disabled:opacity-50">撤销授权</button>
      </div>
    </div>
    {actions.busy && <p className="text-sm">正在提交，请勿重复操作…</p>}
    {actions.notice && <p role="status" className="whitespace-pre-line text-sm text-amber-900">{actions.notice}</p>}
  </section>;
}
