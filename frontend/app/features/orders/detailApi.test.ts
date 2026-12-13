import { afterEach, expect, test, vi } from 'vitest';
import { approveOwnership, getOrderDeliveredCards, getOrderDetail, getOwnershipApproval, manualShipOrder, orderFromDetailDTO, revokeOwnershipApproval, sendReviewGift } from './api';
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

test('getOrderDeliveredCards 完整保留 cardId、orderId、runId、costCents、buyerName 与 buyerNote', /* 验证订单已发卡密适配不再丢弃溯源字段。 */ async () => {
  // network 返回带全部溯源字段的订单已发卡密响应。
  const network = vi.fn().mockResolvedValueOnce(
    Response.json({
      success: true,
      data: [
        {
          id: 9,
          card_id: 23,
          card_name: '黄金会员卡',
          card_type: 'data',
          content: 'GOLD-999',
          status: 'sold',
          cookie_id: 'acc-1',
          order_id: 'order-trace-1',
          item_id: 'item-1',
          buyer_id: 'buyer-1',
          run_id: 88,
          cost_cents: 2560,
          buyer_name: '买家王',
          buyer_note: '加急发货',
          created_at: 100,
          sold_at: 200,
        },
      ],
    }),
  );
  vi.stubGlobal('fetch', network);
  // cards 是归一化后的已发卡密 UI 模型数组。
  const cards = await getOrderDeliveredCards('order-trace-1');
  expect(cards).toEqual([
    {
      id: 9,
      cardId: 23,
      orderId: 'order-trace-1',
      runId: 88,
      costCents: 2560,
      buyerName: '买家王',
      buyerNote: '加急发货',
      content: 'GOLD-999',
      status: 'sold',
      cardName: '黄金会员卡',
      deliveredAtMs: 200_000,
    },
  ]);
});

test('getOrderDetail 支持透传取消信号并经 orderFromDetailDTO 归一为 Order', /* 验证深链按单号拉取订单详情并转换模型。 */ async () => {
  // controller 提供单笔订单详情请求的取消信号。
  const controller = new AbortController();
  // network 返回单笔订单详情响应。
  const network = vi.fn().mockResolvedValueOnce(
    Response.json({
      success: true,
      data: {
        order_id: 'order-dl-1',
        item_id: 'item-2',
        item_title: '月卡商品',
        item_image: '',
        buyer_id: 'buyer-2',
        quantity: '3',
        amount: '30.00',
        order_status: 'paid',
        status: 'paid',
        cookie_id: 'acc-2',
        created_at: '2026-08-15T10:00:00Z',
      },
    }),
  );
  vi.stubGlobal('fetch', network);
  // detail 是接口返回的单订单详情封装。
  const detail = await getOrderDetail('order-dl-1', { signal: controller.signal });
  expect(detail.data?.order_id).toBe('order-dl-1');
  // normalized 是供订单详情弹窗展示的 Order 模型。
  const normalized = orderFromDetailDTO(detail.data!);
  expect(normalized).toMatchObject({
    id: 'order-dl-1',
    order_id: 'order-dl-1',
    cookie_id: 'acc-2',
    buyer_id: 'buyer-2',
    quantity: 3,
    status: 'pending_ship',
  });
});
