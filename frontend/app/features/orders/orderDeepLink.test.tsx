// @vitest-environment jsdom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { getOrderDetail, orderFromDetailDTO, type Order, type OrderDTOResponse } from './api';
import { useOrderDeepLink } from './orderDeepLink';
vi.mock('./api', /* ordersApiMockFactory 加载真实转换函数以验证模型映射，仅替换单订单详情请求。 */ async (/* importOriginal 加载原始 orders api 模块。 */ importOriginal) => {
  // actual 是原始 orders api 模块。
  const actual = await importOriginal<typeof import('./api')>();
  return {
    ...actual,
    getOrderDetail: vi.fn(),
  };
});

// detailMock 是单订单详情接口的可控替身。
const detailMock = vi.mocked(getOrderDetail);

// orderInList 是已存在于当前订单列表分页的测试订单。
const orderInList: Order = {
  id: 'order-1',
  order_id: 'order-1',
  cookie_id: 'acc-1',
  item_id: 'item-1',
  item_title: '测试商品',
  buyer_id: 'buyer-1',
  quantity: 1,
  amount: '10.00',
  status: 'pending_ship',
};

// detailDTOOf 构造单笔订单详情 DTO 测试夹具。
const detailDTOOf = (
  // orderId 是目标订单号。
  orderId: string,
): OrderDTOResponse => ({
  order_id: orderId,
  item_id: 'item-9',
  item_title: '远端详情商品',
  item_image: '',
  buyer_id: 'buyer-9',
  spec_name: '',
  spec_value: '',
  quantity: '2',
  amount: '99.00',
  order_status: 'shipped',
  status: 'shipped',
  cookie_id: 'acc-9',
  is_bargain: 0,
  system_shipped: true,
  receiver_name: '',
  receiver_phone: '',
  receiver_address: '',
  receiver_city: '',
  created_at: '2026-08-15T10:00:00Z',
  updated_at: '2026-08-15T10:00:00Z',
});

// deferred 创建可手动结算的 Promise 以构造并发深链与卸载取消场景。
const deferred = <T,>() => {
  // resolve 是测试触发成功结算的函数。
  let resolve!: (value: T) => void;
  // reject 是测试触发失败结算的函数。
  let reject!: (reason: unknown) => void;
  // promise 是挂起的请求对象。
  const promise = new Promise<T>(/* executor 保存结算回调。 */ (res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
};

describe('useOrderDeepLink', /* 验证订单页深链消费、列表命中、单订单详情回退、失败与取消隔离。 */ () => {
  beforeEach(/* 重置替身与地址栏路径。 */ () => {
    vi.clearAllMocks();
    window.history.replaceState({}, '', '/app/orders');
  });

  afterEach(/* 每个用例结束后卸载 Hook，避免残留 popstate 监听器干扰后续用例。 */ () => cleanup());

  test('当前页已包含目标订单时直接打开详情、带入搜索词并清理地址栏', /* 验证列表命中免请求路径。 */ async () => {
    window.history.replaceState({}, '', '/app/orders?order_id=order-1&search=order-1&other=ok');
    // setSearchText、setPage、onOpenOrder 是订单页面状态与打开弹窗回调替身。
    const setSearchText = vi.fn();
    // setPage 记录页码重置调用。
    const setPage = vi.fn();
    // onOpenOrder 记录打开详情弹窗调用。
    const onOpenOrder = vi.fn();

    renderHook(/* hookFactory 挂载订单深链 Hook。 */ () =>
      useOrderDeepLink({ orders: [orderInList], loading: false, setSearchText, setPage, onOpenOrder }),
    );

    await waitFor(/* 等待命中订单并打开详情。 */ () => expect(onOpenOrder).toHaveBeenCalledWith(orderInList));
    expect(setSearchText).toHaveBeenCalledWith('order-1');
    expect(setPage).toHaveBeenCalledWith(1);
    expect(detailMock).not.toHaveBeenCalled();
    expect(window.location.search).toBe('?other=ok');
  });

  test('当前页未包含目标订单时调用单订单详情接口并打开弹窗', /* 验证跨页订单详情回退与失败静默收口。 */ async () => {
    window.history.replaceState({}, '', '/app/orders?order_id=order-404');
    // dto 是接口返回的远端订单详情。
    const dto = detailDTOOf('order-404');
    detailMock.mockResolvedValueOnce({ success: true, data: dto });
    // setSearchText 是搜索框写入替身。
    const setSearchText = vi.fn();
    // setPage 是页码重置替身。
    const setPage = vi.fn();
    // onOpenOrder 是打开详情替身。
    const onOpenOrder = vi.fn();

    renderHook(/* hookFactory 挂载未命中场景的深链 Hook。 */ () =>
      useOrderDeepLink({ orders: [orderInList], loading: false, setSearchText, setPage, onOpenOrder }),
    );

    await waitFor(/* 等待单订单详情打开弹窗。 */ () => expect(onOpenOrder).toHaveBeenCalledWith(orderFromDetailDTO(dto)));
    expect(detailMock).toHaveBeenCalledWith('order-404', expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(window.location.search).toBe('');

    // 触发失败场景：通过 popstate 指向不存在订单，失败不得抛出未捕获异常。
    detailMock.mockRejectedValueOnce(new Error('订单不存在'));
    act(/* 通过 popstate 派发失败深链。 */ () => {
      window.history.pushState({}, '', '/app/orders?order_id=order-missing');
      window.dispatchEvent(new PopStateEvent('popstate'));
    });
    await waitFor(/* 等待失败请求发出。 */ () => expect(detailMock).toHaveBeenCalledWith('order-missing', expect.any(Object)));
    expect(onOpenOrder).toHaveBeenCalledTimes(1);
  });

  test('连续 popstate 或卸载时取消旧单订单详情请求并忽略晚到响应', /* 验证取消信号与代次隔离。 */ async () => {
    // first 是首个挂起的单订单详情请求。
    const first = deferred<{ /** success 表示成功。 */ success: boolean; /** data 表示详情对象。 */ data?: OrderDTOResponse }>();
    // second 是后一次深链的详情请求。
    const second = deferred<{ /** success 表示成功。 */ success: boolean; /** data 表示详情对象。 */ data?: OrderDTOResponse }>();
    detailMock.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
    window.history.replaceState({}, '', '/app/orders?order_id=order-old');
    // onOpenOrder 记录实际打开的订单。
    const onOpenOrder = vi.fn();

    // unmount 用于卸载 Hook 验证取消。
    const { unmount } = renderHook(/* hookFactory 挂载竞态深链 Hook。 */ () =>
      useOrderDeepLink({ orders: [], loading: false, setSearchText: vi.fn(), setPage: vi.fn(), onOpenOrder }),
    );
    await waitFor(/* 等待首次详情请求发出。 */ () => expect(detailMock).toHaveBeenCalledTimes(1));
    // firstSignal 是旧请求的取消信号。
    const firstSignal = detailMock.mock.calls[0][1]?.signal as AbortSignal;

    act(/* 通过 popstate 切到新的目标订单。 */ () => {
      window.history.pushState({}, '', '/app/orders?order_id=order-new');
      window.dispatchEvent(new PopStateEvent('popstate'));
    });
    await waitFor(/* 等待第二次详情请求发出。 */ () => expect(detailMock).toHaveBeenCalledTimes(2));
    expect(firstSignal.aborted).toBe(true);

    await act(/* 新请求先返回。 */ async () => { second.resolve({ success: true, data: detailDTOOf('order-new') }); });
    await waitFor(/* 等待打开新订单。 */ () => expect(onOpenOrder).toHaveBeenCalledWith(expect.objectContaining({ order_id: 'order-new' })));

    await act(/* 旧请求晚到必须被忽略。 */ async () => { first.resolve({ success: true, data: detailDTOOf('order-old') }); });
    expect(onOpenOrder).toHaveBeenCalledTimes(1);

    // pendingOnUnmount 是卸载时仍在途的详情请求。
    const pendingOnUnmount = deferred<{ /** success 表示成功。 */ success: boolean; /** data?: OrderDTOResponse */ data?: OrderDTOResponse }>();
    detailMock.mockReturnValueOnce(pendingOnUnmount.promise);
    act(/* 派发第三次深链并立即卸载。 */ () => {
      window.history.pushState({}, '', '/app/orders?order_id=order-unmount');
      window.dispatchEvent(new PopStateEvent('popstate'));
    });
    await waitFor(/* 等待第三次请求发出。 */ () => expect(detailMock).toHaveBeenCalledTimes(3));
    // thirdSignal 是卸载前在途请求的取消信号。
    const thirdSignal = detailMock.mock.calls[2][1]?.signal as AbortSignal;
    unmount();
    expect(thirdSignal.aborted).toBe(true);
    await act(/* 卸载后晚到响应必须被忽略。 */ async () => { pendingOnUnmount.resolve({ success: true, data: detailDTOOf('order-unmount') }); });
    expect(onOpenOrder).toHaveBeenCalledTimes(1);
  });
});
