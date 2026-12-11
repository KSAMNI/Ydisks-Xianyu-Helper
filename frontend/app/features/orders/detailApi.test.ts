import { afterEach, expect, test, vi } from 'vitest';
import { approveOwnership, getOwnershipApproval, manualShipOrder, revokeOwnershipApproval, sendReviewGift } from './api';

afterEach(/* 清除四项契约操作的全局网络替身。 */ () => vi.unstubAllGlobals());

test('审批读取、授权、撤销和赠品按生成契约请求', /* 验证真实 adapter 的路径与方法，不手写 transport。 */ async () => {
  // approval 是非敏感本地授权响应，时间单位为 Unix 秒。
  const approval = { order_id: 'order-one', target_cookie_id: 'seller', approved_at: 42 };
  // network 按调用顺序返回四项契约响应。
  const network = vi.fn().mockResolvedValueOnce(Response.json({ approval })).mockResolvedValueOnce(Response.json(approval)).mockResolvedValueOnce(Response.json({ success: true })).mockResolvedValueOnce(Response.json({ started: 1, queued: false }));
  vi.stubGlobal('fetch', network);
  expect(await getOwnershipApproval('order-one')).toEqual(approval);
  expect(await approveOwnership('order-one', 'seller')).toEqual(approval);
  expect(await revokeOwnershipApproval('order-one')).toEqual({ success: true });
  expect(await sendReviewGift('order-one')).toEqual({ started: 1, queued: false });
  // requests 是共享契约运行时构造的标准 Request 集合。
  const requests = network.mock.calls.map(/* call 是一次网络调用参数。 */ call => call[0] as Request);
  expect(requests.map(/* request 是待验证 HTTP 方法。 */ request => request.method)).toEqual(['GET', 'PUT', 'DELETE', 'POST']);
  expect(requests[0].url).toContain('/api/v1/orders/order-one/ownership-approval');
  expect(await requests[1].json()).toEqual({ target_cookie_id: 'seller' });
  expect(requests[3].url).toContain('/api/v1/orders/order-one/review-gift');
});

test('审批为空、统一错误和发货确认字段不会被吞掉', /* 验证合法空值与保护性状态。 */ async () => {
  // network 模拟无审批、禁止操作及待二次确认发货。
  const network = vi.fn().mockResolvedValueOnce(Response.json({ approval: null })).mockResolvedValueOnce(Response.json({ code: 'forbidden', message: '无权操作' }, { status: 403 })).mockResolvedValueOnce(Response.json({ partial_failure: true, message: '需确认', success_count: 0, failed_count: 1, results: [{ order_id: 'one', status: 'needs_confirmation', message: '已有台账' }] }));
  vi.stubGlobal('fetch', network);
  expect(await getOwnershipApproval('one')).toBeNull();
  await expect(sendReviewGift('one')).rejects.toThrow();
  // result 是 adapter 保留的未执行状态，不能归一为失败后自动重试。
  const result = await manualShipOrder(['one'], 'full_delivery', true);
  expect(result.results[0].status).toBe('needs_confirmation');
  // request 是明确确认后的完整发货请求。
  const request = network.mock.calls[2][0] as Request;
  expect(await request.json()).toEqual({ order_ids: ['one'], ship_mode: 'full_delivery', confirm_prior_delivery: true });
});
