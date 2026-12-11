// @vitest-environment jsdom
import { act,renderHook } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import type { Order,OrderRefreshResponse } from './api';
import { useOrderActions } from './orderActions';
import { OrderRefreshStillRunningError } from './refreshErrors';

// orderActionMocks 保存订单动作 Hook 测试使用的 API 替身。
const orderActionMocks = vi.hoisted(/* orderActionMockFactory 创建订单动作 API 替身。 */ () => ({
  deleteOrder: vi.fn(),
  manualShipOrder: vi.fn(),
  syncOrders: vi.fn(),
  syncSingleOrder: vi.fn(),
  updateOrder: vi.fn(),
}));

vi.mock('./api', /* orderApiMockFactory 提供订单动作 API 替身，并保留真实的错误文案归一实现。 */ async importOriginal => {
  // original 保存订单 API 模块的原始导出，用于复用不参与替身的纯函数。
  const original = await importOriginal<typeof import('./api')>();
  return {
    deleteOrder: orderActionMocks.deleteOrder,
    manualShipOrder: orderActionMocks.manualShipOrder,
    orderSyncErrorMessage: original.orderSyncErrorMessage,
    syncOrders: orderActionMocks.syncOrders,
    syncSingleOrder: orderActionMocks.syncSingleOrder,
    updateOrder: orderActionMocks.updateOrder,
  };
});

// orderFixture 表示订单动作 Hook 使用的最小订单。
const orderFixture: Order = {
  id: 'row-1',
  order_id: 'order-1',
  cookie_id: 'account-1',
  item_id: 'item-1',
  item_title: '测试商品',
  buyer_id: 'buyer-1',
  quantity: 1,
  amount: '10.00',
  status: 'pending_ship',
};

// createActionHook 创建订单动作 Hook 并注入页面依赖替身。
const createActionHook = () => {
  // loadOrders 是订单动作完成后的列表刷新替身。
  const loadOrders = vi.fn().mockResolvedValue(undefined);
  // setPage 是订单删除后分页调整替身。
  const setPage = vi.fn();
  // hook 是订单动作 Hook 的渲染结果。
  const hook = renderHook(/* hookFactory 创建订单动作 Hook。 */ () => useOrderActions({
    orders: [orderFixture],
    page: 2,
    accountFilter: 'account-1',
    filter: 'pending_ship',
    setPage,
    loadOrders,
  }));
  return { hook, loadOrders, setPage };
};

describe('useOrderActions 订单动作协调器', /* 当前回调验证订单动作成功、失败、取消和弹窗清理边界。 */ () => {
  beforeEach(/* 当前回调重置订单 API 和浏览器提示替身。 */ () => {
    vi.resetAllMocks();
    orderActionMocks.syncOrders.mockResolvedValue({ message: '同步完成' });
    orderActionMocks.manualShipOrder.mockResolvedValue({ results: [{ success: true, message: '发货成功' }] });
    orderActionMocks.syncSingleOrder.mockResolvedValue({ success: true, message: '同步完成' });
    orderActionMocks.updateOrder.mockResolvedValue({ success: true });
    orderActionMocks.deleteOrder.mockResolvedValue({ success: true });
    vi.spyOn(window, 'alert').mockImplementation(/* alertImplementation 屏蔽订单动作提示。 */ () => undefined);
    vi.spyOn(window, 'confirm').mockReturnValue(true);
  });

  afterEach(/* 当前回调恢复浏览器提示替身。 */ () => {
    vi.restoreAllMocks();
  });

  test('同步失败和单笔同步失败均返回稳定提示', /* 当前回调验证订单同步异常分支。 */ async () => {
    orderActionMocks.syncOrders.mockRejectedValueOnce(new Error('批量同步失败'));
    // actionContext 保存订单动作 Hook 和刷新依赖。
    const { hook } = createActionHook();
    await act(/* syncAction 执行失败的订单批量同步。 */ async () => hook.result.current.handleSync());
    expect(window.alert).toHaveBeenCalledWith('批量同步失败');

    orderActionMocks.syncSingleOrder.mockResolvedValueOnce({ success: false, message: '单笔同步失败', throttle_wait_ms: 0, forced: false, order: { quantity: '1', spec_name: '', spec_value: '', order_status: 'pending_ship', amount: '1.00' } });
    await act(/* singleSyncAction 执行失败的单笔同步。 */ async () => hook.result.current.handleSyncSingle('order-1'));
    expect(hook.result.current.syncNotice).toBe('单笔同步失败');
    expect(hook.result.current.syncingOrderId).toBeNull();
  });

  test('同步仍在后台运行时刷新已入库订单并提示而不是报失败', /* 当前回调验证前端等待预算耗尽但任务继续运行的分支。 */ async () => {
    orderActionMocks.syncOrders.mockRejectedValueOnce(new OrderRefreshStillRunningError('job-running'));
    // hook、loadOrders 保存订单动作协调器及其列表刷新替身。
    const { hook, loadOrders } = createActionHook();
    await act(/* syncAction 执行等待预算耗尽的批量同步。 */ async () => hook.result.current.handleSync());
    expect(loadOrders).toHaveBeenCalledTimes(1);
    expect(window.alert).toHaveBeenCalledWith(expect.stringContaining('仍在后台进行'));
    expect(window.alert).not.toHaveBeenCalledWith(expect.stringContaining('同步失败'));
  });

  test('后台同步尚未结束时重复点击不会创建新任务', /* 验证同一事件循环与等待期均保持单任务。 */ async () => {
    // rejectFirst 保存正在运行任务的预算耗尽入口。
    let rejectFirst!: (reason: Error) => void;
    orderActionMocks.syncOrders.mockImplementationOnce(/* 单任务在测试释放前持续运行。 */ () => new Promise<OrderRefreshResponse>(/* reject 保存终态入口。 */ (_resolve, reject) => { rejectFirst = reject; }));
    // hook、loadOrders 保存任务状态和本地刷新依赖。
    const { hook, loadOrders } = createActionHook();
    // firstTask 是唯一已提交任务。
    let firstTask!: Promise<void>;
    act(/* 发起任务。 */ () => { firstTask = hook.result.current.handleSync(); });
    await act(/* 重复点击不提交。 */ async () => hook.result.current.handleSync());
    expect(orderActionMocks.syncOrders).toHaveBeenCalledTimes(1);
    await act(/* 前端预算耗尽仍保留后台事实。 */ async () => { rejectFirst(new OrderRefreshStillRunningError('job-old')); await firstTask; });
    expect(loadOrders).toHaveBeenCalledTimes(1);
    expect(hook.result.current.syncStage).toBe('background');
    await act(/* 后台未终结时不能重新创建任务。 */ async () => hook.result.current.handleSync());
    expect(orderActionMocks.syncOrders).toHaveBeenCalledTimes(1);
  });

  test('同步成功后允许下一次操作并只刷新各自一次', /* 验证串行任务在终态释放提交锁。 */ async () => {
    orderActionMocks.syncOrders.mockResolvedValueOnce({ message: '第一次同步完成' }).mockResolvedValueOnce({ message: '最新同步完成' });
    // hook、loadOrders 保存串行操作依赖。
    const { hook, loadOrders } = createActionHook();
    await act(/* 第一轮收束。 */ async () => hook.result.current.handleSync());
    expect(hook.result.current.syncStage).toBe('succeeded');
    await act(/* 第二轮由用户再次发起。 */ async () => hook.result.current.handleSync());
    expect(loadOrders).toHaveBeenCalledTimes(2);
    expect(orderActionMocks.syncOrders).toHaveBeenCalledTimes(2);
    expect(hook.result.current.syncNotice).toBe('最新同步完成');
  });

  test.each([true, false])('失败计数非零时不展示旧成功文案，partial_failure=%s', /* partialFailure 是后端批次标记，失败计数需独立生效。 */ async (partialFailure) => {
    orderActionMocks.syncOrders.mockResolvedValueOnce({
      partial_failure: partialFailure, message: '旧后端同步成功',
      summary: { failed: 2, restored: 3, reassigned: 1 },
      results: [
        { success: false, cookie_id: 'account-a', error: '列表读取失败', message: '请重试账号' },
        { success: false, cookie_id: 'account-b', order_id: 'order-b', error: '归属冲突', message: '核对卖家' },
      ],
    });
    // hook 是接受结构化失败结果的订单动作协调器。
    const { hook } = createActionHook();
    await act(/* 等待同步及刷新完成后检查用户实际收到的提示。 */ async () => hook.result.current.handleSync());
    expect(window.alert).toHaveBeenCalledWith(expect.stringContaining('未完成'));
    // expected 是每条失败提示和恢复统计都必须保留的业务信息。
    for (const /* expected 是逐项失败和恢复统计中的必需提示内容。 */ expected of ['account-a', '列表读取失败', '请重试账号', 'account-b', 'order-b', '归属冲突', '核对卖家', '恢复 3', '修正 1']) {
      expect(window.alert).toHaveBeenCalledWith(expect.stringContaining(expected));
    }
    expect(window.alert).not.toHaveBeenCalledWith(expect.stringContaining('旧后端同步成功'));
  });

  test.each(['account', 'status', 'unmount'])('切换筛选或卸载后忽略旧同步结果：%s', /* change 决定触发哪一种同步结果失效边界。 */ async (change) => {
    // resolveSync 用于在筛选变更或卸载之后放行旧请求。
    let resolveSync!: (value: OrderRefreshResponse) => void;
    orderActionMocks.syncOrders.mockImplementationOnce(/* 模拟尚未返回的批量同步。 */ () => new Promise<OrderRefreshResponse>(/* resolve 保存旧同步请求的完成器。 */ resolve => { resolveSync = resolve; }));
    // loadOrders、setPage 分别记录列表刷新与分页操作。
    const loadOrders = vi.fn().mockResolvedValue(undefined), setPage = vi.fn();
    // hook 的筛选属性可在请求过程中切换。
    const hook = renderHook(/* props 保存当前账号与状态筛选条件。 */ (props) => useOrderActions({ orders: [], page: 1, setPage, loadOrders, ...props }), {
      initialProps: { accountFilter: 'account-a', filter: 'pending_ship' },
    });
    // pending 是离开旧筛选上下文前发起的同步操作。
    const pending = hook.result.current.handleSync();
    if (change === 'unmount') hook.unmount();
    else hook.rerender({ accountFilter: change === 'account' ? 'account-b' : 'account-a', filter: change === 'status' ? 'completed' : 'pending_ship' });
    resolveSync({ partial_failure: true, message: '旧同步失败', summary: { restored: 0, reassigned: 0, discovered: 0, list_updated: 0, soft_deleted: 0, detail_total: 0, total: 0, updated: 0, no_change: 0, failed: 1 }, results: [] });
    await act(/* 放行旧响应，验证不会刷新旧列表或弹出旧结果。 */ async () => { await pending; });
    expect(loadOrders).not.toHaveBeenCalled();
    expect(window.alert).not.toHaveBeenCalled();
  });

  test.each(['sync-error', 'list-success', 'list-error'])('切换筛选后，旧异常与列表加载完成均不能弹提示：%s', /* phase 决定旧同步在哪一个异步边界暂停。 */ async (phase) => {
    // complete、fail 分别控制旧请求完成或异常。
    let complete!: () => void, fail!: (error: Error) => void;
    // pendingResponse 在切换账号并切回后才结束，验证同值筛选仍属于新代次。
    const pendingResponse = new Promise<void>(/* resolve、reject 保存旧异步请求完成器。 */ (resolve, reject) => { complete = resolve; fail = reject; });
    // loadOrders、setPage 分别记录列表刷新和分页副作用。
    const loadOrders = vi.fn().mockResolvedValue(undefined), setPage = vi.fn();
    if (phase === 'sync-error') orderActionMocks.syncOrders.mockReturnValueOnce(pendingResponse);
    else loadOrders.mockReturnValueOnce(pendingResponse);
    // hook 使用动态账号筛选以模拟离开再返回同一账号。
    const hook = renderHook(/* accountFilter 是本次渲染的账号标识。 */ ({ accountFilter }) => useOrderActions({ orders: [], page: 1, setPage, loadOrders, accountFilter, filter: 'all' }), { initialProps: { accountFilter: 'account-a' } });
    // pending 是需要跨筛选上下文隔离的旧任务。
    const pending = hook.result.current.handleSync();
    if (phase !== 'sync-error') await act(/* 等待同步成功后进入尚未完成的列表读取。 */ async () => { await Promise.resolve(); });
    hook.rerender({ accountFilter: 'account-b' });
    hook.rerender({ accountFilter: 'account-a' });
    if (phase === 'list-success') complete();
    else fail(new Error('旧请求异常'));
    await act(/* 旧请求完成或失败后均不得再提示。 */ async () => { await pending; });
    expect(window.alert).not.toHaveBeenCalled();
    await act(/* 新上下文中的同步仍能正常完成并提示。 */ async () => hook.result.current.handleSync());
    expect(window.alert).toHaveBeenCalledExactlyOnceWith('同步完成');
  });

  test('发货结果失败和异常均保留错误结果', /* 当前回调验证订单发货异常分支。 */ async () => {
    // actionContext 保存发货动作 Hook 和刷新依赖。
    const { hook } = createActionHook();
    act(/* openShipAction 打开发货弹窗。 */ () => hook.result.current.handleShip('order-1'));
    orderActionMocks.manualShipOrder.mockResolvedValueOnce({ results: [{ success: false, message: '卡券不足' }] });
    await act(/* failedShipAction 执行返回失败结果的发货。 */ async () => hook.result.current.executeShip('full_delivery'));
    expect(hook.result.current.shipResult).toEqual({ success: false, message: '卡券不足' });

    orderActionMocks.manualShipOrder.mockRejectedValueOnce(new Error('发货网络失败'));
    await act(/* errorShipAction 执行抛出异常的发货。 */ async () => hook.result.current.executeShip('status_only'));
    expect(hook.result.current.shipResult).toEqual({ success: false, message: '发货网络失败' });
  });

  test('编辑草稿使用函数式补丁并在保存失败时保留弹窗', /* 当前回调验证订单编辑草稿和失败收束。 */ async () => {
    // actionContext 保存订单编辑动作 Hook 和刷新依赖。
    const { hook } = createActionHook();
    act(/* openEditAction 打开订单编辑弹窗。 */ () => hook.result.current.handleEdit(orderFixture));
    act(/* patchAction 更新订单编辑草稿。 */ () => hook.result.current.updateEditingOrder({ buyer_id: 'buyer-2' }));
    expect(hook.result.current.editingOrder?.buyer_id).toBe('buyer-2');

    orderActionMocks.updateOrder.mockRejectedValueOnce(new Error('编辑失败'));
    await act(/* saveEditAction 执行失败的订单编辑保存。 */ async () => hook.result.current.handleSaveEdit());
    expect(window.alert).toHaveBeenCalledWith('更新失败，请重试');
    expect(hook.result.current.showEditModal).toBe(true);
  });

  test('删除确认取消不调用 API，删除异常会刷新列表', /* 当前回调验证订单删除取消和异常分支。 */ async () => {
    // actionContext 保存订单删除动作 Hook、刷新函数和分页 Setter。
    const { hook, loadOrders, setPage } = createActionHook();
    vi.mocked(window.confirm).mockReturnValueOnce(false);
    await act(/* cancelDeleteAction 取消订单删除确认。 */ async () => hook.result.current.handleDelete('order-1'));
    expect(orderActionMocks.deleteOrder).not.toHaveBeenCalled();

    orderActionMocks.deleteOrder.mockRejectedValueOnce(new Error('删除失败'));
    await act(/* errorDeleteAction 执行抛出异常的订单删除。 */ async () => hook.result.current.handleDelete('order-1'));
    expect(window.alert).toHaveBeenCalledWith('删除失败');
    expect(loadOrders).toHaveBeenCalledTimes(1);
    expect(setPage).not.toHaveBeenCalled();
  });

  test('关闭三个弹窗会清理对应状态', /* 当前回调验证订单弹窗状态收束。 */ () => {
    // actionContext 保存订单弹窗动作 Hook 和刷新依赖。
    const { hook } = createActionHook();
    act(/* detailAction 打开订单详情弹窗。 */ () => hook.result.current.handleViewDetail(orderFixture));
    act(/* editAction 打开订单编辑弹窗。 */ () => hook.result.current.handleEdit(orderFixture));
    act(/* shipAction 打开发货弹窗。 */ () => hook.result.current.handleShip('order-1'));
    act(/* closeAction 关闭订单详情、编辑和发货弹窗。 */ () => {
      hook.result.current.closeDetailModal();
      hook.result.current.closeEditModal();
      hook.result.current.closeShipModal();
    });
    expect(hook.result.current.showDetailModal).toBe(false);
    expect(hook.result.current.showEditModal).toBe(false);
    expect(hook.result.current.showShipModal).toBe(false);
    expect(hook.result.current.shipResult).toBeNull();
  });
  test('单笔同步提示限流等待，强制获取需确认并跳过本地间隔', /* 当前回调验证限流可见化与强制获取的确认边界。 */ async () => {
    // actionContext 保存订单动作 Hook 和刷新依赖。
    const { hook } = createActionHook();
    orderActionMocks.syncSingleOrder.mockResolvedValueOnce({ success: true, message: '订单刷新完成', throttle_wait_ms: 4200, forced: false, order: { quantity: '1', spec_name: '', spec_value: '', order_status: 'pending_ship', amount: '1.00' } });
    await act(/* limitedSyncAction 执行需要等待账号限流的普通同步。 */ async () => hook.result.current.handleSyncSingle('order-1'));
    expect(orderActionMocks.syncSingleOrder).toHaveBeenCalledWith('order-1', { force: false });
    expect(hook.result.current.syncNotice).toContain('4.2 秒');

    // confirmMock 先拒绝强制获取，再允许一次，用于验证取消不会发起请求。
    const confirmMock = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
    await act(/* cancelledForceAction 在用户取消确认时不得发起请求。 */ async () => hook.result.current.handleForceFetchDetail('order-2'));
    expect(orderActionMocks.syncSingleOrder).toHaveBeenCalledTimes(1);

    orderActionMocks.syncSingleOrder.mockResolvedValueOnce({ success: true, message: '订单刷新完成', throttle_wait_ms: 0, forced: true, order: { quantity: '1', spec_name: '', spec_value: '', order_status: 'pending_ship', amount: '1.00' } });
    await act(/* forcedAction 执行用户确认后的强制获取。 */ async () => hook.result.current.handleForceFetchDetail('order-2'));
    expect(orderActionMocks.syncSingleOrder).toHaveBeenLastCalledWith('order-2', { force: true });
    expect(hook.result.current.syncNotice).toContain('已强制获取最新订单详情');
    confirmMock.mockRestore();
  });
});

test.each([false, true])('既有交付必须二次确认，确认=%s', /* confirmed 控制用户是否授权可能重复交付。 */ async confirmed => {
  vi.resetAllMocks();
  vi.spyOn(window, 'confirm').mockReturnValue(confirmed);
  orderActionMocks.manualShipOrder.mockResolvedValueOnce({ results: [{ status: 'needs_confirmation', message: '已有台账' }] }).mockResolvedValueOnce({ results: [{ success: true, message: '已处理' }] });
  // hook 是当前订单发货弹窗。
  const { hook } = createActionHook();
  act(/* 打开当前订单。 */ () => hook.result.current.handleShip('order-1'));
  await act(/* 提交完整流程，服务端先返回未执行。 */ async () => hook.result.current.executeShip('full_delivery'));
  expect(orderActionMocks.manualShipOrder).toHaveBeenCalledTimes(confirmed ? 2 : 1);
  if (confirmed) expect(orderActionMocks.manualShipOrder).toHaveBeenLastCalledWith(['order-1'], 'full_delivery', true);
  else expect(hook.result.current.shipResult?.message).toContain('已取消');
  vi.restoreAllMocks();
});
