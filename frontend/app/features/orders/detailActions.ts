import { useEffect, useRef, useState } from 'react';
import { approveOwnership, getOwnershipApproval, orderSyncErrorMessage, revokeOwnershipApproval, sendReviewGift, type OwnershipApproval } from './api';

/** useOrderDetailActions 管理 orderId 的本地审批与赠品提交，换单和卸载只使展示失效，不自动重发。 */
export function useOrderDetailActions(orderId: string) {
  // approval/setApproval 是当前订单的本地授权快照及其更新器。
  const [approval, setApproval] = useState<OwnershipApproval | null>(null);
  // loading/setLoading 控制首次授权读取，失败时禁止覆盖未知审批。
  const [loading, setLoading] = useState(true);
  // busy/setBusy 控制单次人工动作展示，不并发提交同一弹窗的动作。
  const [busy, setBusy] = useState(false);
  // notice/setNotice 保存本次订单动作提示，不携带凭证。
  const [notice, setNotice] = useState('');
  // generation 区分订单生命周期，防止旧响应写到新订单。
  const generation = useRef(0);
  // actionBusy 同步阻止同一事件循环内的重复点击。
  const actionBusy = useRef(false);
  // ready 只在授权读取成功后允许审批变更，读取失败不能当作无审批。
  const ready = useRef(false);
  useEffect(/* 每个订单拥有独立读取和取消信号。 */ () => {
    // current 是该订单读取代次。
    const current = ++generation.current;
    // controller 只取消本地审批读取，不取消已提交人工动作。
    const controller = new AbortController();
    ready.current = false;
    actionBusy.current = false;
    setApproval(null);
    setNotice('');
    setBusy(false);
    setLoading(true);
    void getOwnershipApproval(orderId, { signal: controller.signal }).then(/* value 是当前订单的审批快照。 */ value => {
      if (current !== generation.current) return;
      ready.current = true;
      setApproval(value);
    }).catch(/* error 是本地审批读取失败，取消或旧结果不显示。 */ error => {
      if (current === generation.current && !controller.signal.aborted) setNotice(orderSyncErrorMessage(error, '审批读取失败，请关闭后重新打开'));
    }).finally(/* 只有当前读取能结束忙碌状态。 */ () => {
      if (current === generation.current) setLoading(false);
    });
    return /* 关闭或换单清除读取并使在途动作展示失效。 */ () => { generation.current += 1; controller.abort(); };
  }, [orderId]);

  /** execute 运行 action 一次，返回结果由各动作处理；不确定失败只提示人工核对。 */
  async function execute(action: () => Promise<void>) {
    if (actionBusy.current) return;
    // current 是人工提交的展示归属代次。
    const current = generation.current;
    actionBusy.current = true;
    setBusy(true);
    setNotice('');
    try { await action(); }
    catch (/* error 可能发生在服务端已接收后，禁止自动重试。 */ error) {
      if (current === generation.current) setNotice(orderSyncErrorMessage(error, '操作结果未确认，请核对运行记录，不要重复提交'));
    } finally {
      if (current === generation.current) { actionBusy.current = false; setBusy(false); }
    }
  }

  /** approve 仅为 targetCookieId 记录人工授权，必须由用户核对真实卖家后明确确认。 */
  async function approve(targetCookieId: string) {
    if (!ready.current || !targetCookieId || !confirm('确认此账号是真实卖家？此操作仅授权后续平台核验；请随后同步订单，不会直接改挂或重复发货。')) return;
    // current 是授权响应允许更新的订单代次。
    const current = generation.current;
    await execute(/* 授权提交一次，不做平台批量查询。 */ async () => {
      // value 是服务端已持久化的授权。
      const value = await approveOwnership(orderId, targetCookieId);
      if (current !== generation.current) return;
      setApproval(value);
      setNotice('已记录授权，请同步订单以核验真实卖家；历史发货记录和停单保护保持不变。');
    });
  }

  /** revoke 撤销当前未执行审批，不撤销已经完成的改挂。 */
  async function revoke() {
    if (!ready.current || !approval || !confirm('撤销该订单的归属核验授权？已完成的归属修复不会回退。')) return;
    // current 是撤销响应允许更新的订单代次。
    const current = generation.current;
    await execute(/* 本地撤销提交只执行一次。 */ async () => {
      await revokeOwnershipApproval(orderId);
      if (current !== generation.current) return;
      setApproval(null);
      setNotice('授权已撤销');
    });
  }

  /** gift 人工启动评价赠品，共享自动幂等键，不伪造买家评价也不自动重试未知发送。 */
  async function gift() {
    if (!confirm('确认补发评价赠品？将绕过评价时间窗，但仍遵守规则数量、订单停用和未知发送保护；不会记录为平台买家评价。')) return;
    // current 是赠品提交的展示归属代次。
    const current = generation.current;
    await execute(/* 单次赠品提交由服务端共享幂等键保护。 */ async () => {
      // outcome 区分新运行、排队和已有运行，不能将已提交描述为已送达。
      const outcome = await sendReviewGift(orderId);
      if (current !== generation.current) return;
      setNotice(outcome.queued ? '赠品任务已排队，请查看运行记录' : outcome.started ? '赠品运行已启动，请查看运行记录确认结果' : '该订单已有赠品运行，未重复启动；请查看运行记录');
    });
  }
  return { approval, loading, busy, notice, approve, revoke, gift };
}
