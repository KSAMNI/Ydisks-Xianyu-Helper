// @vitest-environment jsdom
import { act,cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import React from 'react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import { navigateToAppRoute } from '../../../../shared/browser/navigation';
import type { Order } from '../api';
// orderListMocks 保存订单页面测试使用的 Hook、API 和子组件替身。
const orderListMocks = vi.hoisted(/* orderListMockFactory 创建订单页面共享替身。 */ () => ({
  orders: [] as Order[],
  setFilter: vi.fn(),
  setAccountFilter: vi.fn(),
  setSearchText: vi.fn(),
  setPage: vi.fn(),
  loadOrders: vi.fn(),
  refreshOrders: vi.fn(),
  syncOrders: vi.fn(),
  syncSingleOrder: vi.fn(),
  manualShipOrder: vi.fn(),
  updateOrder: vi.fn(),
  deleteOrder: vi.fn(),
  getOrderDetail: vi.fn(),
  getOrderDeliveredCards: vi.fn(),
  getOwnershipApproval: vi.fn(),
  approveOwnership: vi.fn(),
  revokeOwnershipApproval: vi.fn(),
  sendReviewGift: vi.fn(),
}));
vi.mock('../../../../shared/browser/navigation', /* navMockFactory 保留真实的 URL 读写与清理工具，仅拦截跨页跳转。 */ async (/* importOriginal 用于加载原始 navigation 模块。 */ importOriginal) => {
  // actual 是真实的 navigation 工具模块。
  const actual = await importOriginal<typeof import('../../../../shared/browser/navigation')>();
  return {
    ...actual,
    navigateToAppRoute: vi.fn(),
  };
});

vi.mock('../hooks', /* ordersHooksMockFactory 提供订单查询与导入 Hook 替身。 */ () => ({
  useOrderQuery: /* useOrderQueryMock 返回订单页面固定查询状态。 */ () => ({
    orders: orderListMocks.orders,
    accounts: [{ id: 'account-1', enabled: true, auto_confirm: false, nickname: 'Alpha', remark: '主账号' }],
    filter: 'all',
    setFilter: orderListMocks.setFilter,
    accountFilter: '',
    setAccountFilter: orderListMocks.setAccountFilter,
    searchText: '',
    setSearchText: orderListMocks.setSearchText,
    page: 2,
    setPage: orderListMocks.setPage,
    totalPages: 3,
    loading: false,
    loadOrders: orderListMocks.loadOrders,
    refreshOrders: orderListMocks.refreshOrders,
    listNotice: null,
    accountName: /* accountNameMock 返回订单筛选账号名称。 */ () => '主账号 · account',
    accountNickname: /* accountNicknameMock 返回订单行账号名称。 */ () => '主账号',
    getItemNameById: /* itemNameMock 返回订单商品名称。 */ (_cookieId: string, _itemId: string, orderItemTitle?: string) => orderItemTitle || '测试商品',
  }),
}));

vi.mock('../api', /* ordersApiMockFactory 提供订单页面动作 API 替身。 */ () => ({
  syncOrders: orderListMocks.syncOrders,
  syncSingleOrder: orderListMocks.syncSingleOrder,
  manualShipOrder: orderListMocks.manualShipOrder,
  updateOrder: orderListMocks.updateOrder,
  deleteOrder: orderListMocks.deleteOrder,
  getOrderDetail: orderListMocks.getOrderDetail,
  orderFromDetailDTO: /* dto 是测试单订单详情对象，直接映射为 Order。 */ (dto: Record<string, unknown>) => ({ ...dto, id: dto.order_id, quantity: Number(dto.quantity || 1) }),
  getOrderDeliveredCards: orderListMocks.getOrderDeliveredCards,
  getOrderRefreshJob: vi.fn(),
  orderSyncErrorMessage: /* error 是本地动作失败，fallback 是无异常说明时的兜底。 */ (error: unknown, fallback: string) => error instanceof Error ? error.message : fallback,
  getOwnershipApproval: orderListMocks.getOwnershipApproval,
  approveOwnership: orderListMocks.approveOwnership,
  revokeOwnershipApproval: orderListMocks.revokeOwnershipApproval,
  sendReviewGift: orderListMocks.sendReviewGift,
}));
vi.mock('../components/OrderFilterBar', /* filterBarMockFactory 提供订单筛选栏替身。 */ () => {
  // OrderFilterBarMock 暴露筛选栏的状态切换和输入事件。
  const OrderFilterBarMock: React.FC<any> = (props /* props 表示筛选栏状态和事件回调。 */) => (
    <div data-testid="order-filter-bar">
      <button onClick={/* filterAction 切换待发货筛选。 */ () => props.onFilterChange('pending_ship')}>待发货筛选</button>
      <select aria-label="按账号筛选订单" value={props.accountFilter} onChange={/* accountAction 切换账号筛选。 */ event => props.onAccountFilterChange(event.target.value)}>
        <option value="">全部账号</option>
        <option value="account-1">主账号</option>
      </select>
      <input placeholder="搜索订单号、商品、买家、已发卡密或买家备注" value={props.searchText} onChange={/* searchAction 修改订单搜索词。 */ event => props.onSearchChange(event.target.value)} />
    </div>
  );
  return { OrderFilterBar: OrderFilterBarMock };
});

vi.mock('../components/OrderImportModal', /* importModalMockFactory 提供订单导入弹窗替身。 */ () => ({
  OrderImportModal: /* OrderImportModalMock 表示订单导入弹窗替身。 */ (props: any) => props.showImportModal ? <div data-testid="import-modal">订单导入弹窗</div> : null,
}));

import OrderList from './OrderList';

// orderFixture 表示订单页面测试中的待发货订单。
const orderFixture: Order = {
  id: 'row-1',
  order_id: 'order-1',
  cookie_id: 'account-1',
  item_id: 'item-1',
  item_title: '测试商品',
  item_image: '',
  item_price: '10.00',
  buyer_id: 'buyer-1',
  chat_id: 'chat-1',
  spec_name: '颜色',
  spec_value: '红',
  amount: '20.00',
  quantity: 2,
  status: 'pending_ship',
  receiver_name: '收货人',
  receiver_phone: '13800000000',
  receiver_address: '测试地址',
  created_at: '2026-08-15T10:00:00Z',
};

describe('OrderList 页面组合行为', /* 当前回调验证订单筛选、编辑、发货、同步、删除和分页流程。 */ () => {
  beforeEach(/* 当前回调重置订单页面 API、Hook 状态、地址栏和浏览器提示替身。 */ () => {
    vi.clearAllMocks();
    window.history.replaceState({}, '', '/app/orders');
    orderListMocks.orders = [orderFixture];
    orderListMocks.loadOrders.mockResolvedValue(undefined);
    orderListMocks.getOrderDetail.mockResolvedValue({ success: true, data: undefined });
    orderListMocks.getOwnershipApproval.mockResolvedValue(null);
    orderListMocks.approveOwnership.mockResolvedValue({ order_id: 'order-1', target_cookie_id: 'account-1', approved_at: 1 });
    orderListMocks.revokeOwnershipApproval.mockResolvedValue({ success: true });
    orderListMocks.sendReviewGift.mockResolvedValue({ started: 1, queued: false });
    orderListMocks.syncOrders.mockResolvedValue({ success: true, message: '同步完成' });
    orderListMocks.syncSingleOrder.mockResolvedValue({ success: true, message: '订单已同步' });
    orderListMocks.manualShipOrder.mockResolvedValue({ results: [{ success: true, message: '发货成功' }] });
    orderListMocks.updateOrder.mockResolvedValue({ success: true });
    orderListMocks.deleteOrder.mockResolvedValue({ success: true });
    orderListMocks.getOrderDeliveredCards.mockResolvedValue([]);
    vi.spyOn(window, 'alert').mockImplementation(/* alertImplementation 屏蔽订单页面提示。 */ () => undefined);
    vi.spyOn(window, 'confirm').mockReturnValue(true);
  });

  afterEach(/* 当前回调清理订单页面 DOM 和浏览器提示替身。 */ () => {
    cleanup();
    vi.restoreAllMocks();
  });

  test('筛选栏和同步保留，人工插入订单入口已移除', /* 当前回调验证订单页面顶部操作组合边界。 */ async () => {
    render(<OrderList />);
    fireEvent.click(screen.getByText('待发货筛选'));
    expect(orderListMocks.setFilter).toHaveBeenCalledWith('pending_ship');
    expect(orderListMocks.setPage).toHaveBeenCalledWith(1);
    expect(orderListMocks.setSearchText).toHaveBeenCalledWith('');

    fireEvent.change(screen.getByLabelText('按账号筛选订单'), { target: { value: 'account-1' } });
    expect(orderListMocks.setAccountFilter).toHaveBeenCalledWith('account-1');
    fireEvent.change(screen.getByPlaceholderText('搜索订单号、商品、买家、已发卡密或买家备注'), { target: { value: 'order-1' } });
    expect(orderListMocks.setSearchText).toHaveBeenCalledWith('order-1');
    fireEvent.click(screen.getByText('从闲鱼同步'));
    await waitFor(/* syncAssertion 等待订单同步 API 完成并确认状态监听已接入。 */ () => expect(orderListMocks.syncOrders).toHaveBeenCalledWith(undefined, 'all', expect.objectContaining({ onStatus: expect.any(Function) })));
    expect(orderListMocks.loadOrders).toHaveBeenCalled();
    expect(window.alert).toHaveBeenCalledWith('同步完成');

    expect(screen.queryByText('插入订单')).toBeNull();
  });

  test('订单详情和编辑保存保持字段映射', /* 当前回调验证订单详情展示和编辑提交边界。 */ async () => {
    render(<OrderList />);
    fireEvent.click(screen.getByTitle('查看详情'));
    expect(screen.getByText('订单详情')).toBeTruthy();
    // 打开详情时按订单号读取自动发货的卡密，并在没有记录时给出升级前订单的说明。
    await waitFor(/* 等待已发卡密区块加载完成。 */ () => expect(screen.getByText(/暂无自动发货卡密记录/)).toBeTruthy());
    expect(orderListMocks.getOrderDeliveredCards.mock.calls[0][0]).toBe('order-1');
    fireEvent.click(screen.getByText('关闭'));
    expect(screen.queryByText('订单详情')).toBeNull();

    fireEvent.click(screen.getByTitle('编辑订单'));
    fireEvent.change(screen.getByDisplayValue('buyer-1'), { target: { value: 'buyer-2' } });
    fireEvent.change(screen.getByDisplayValue('20.00'), { target: { value: '30.00' } });
    fireEvent.click(screen.getByText('保存更改'));
    await waitFor(/* updateAssertion 等待订单编辑 API 完成。 */ () => expect(orderListMocks.updateOrder).toHaveBeenCalled());
    expect(orderListMocks.updateOrder).toHaveBeenCalledWith('order-1', expect.objectContaining({ order_status: 'pending_ship', buyer_id: 'buyer-2', amount: '30.00' }));
    expect(orderListMocks.loadOrders).toHaveBeenCalled();
  });

  test('订单列表与详情弹窗展示平台规格，规格为空时隐藏该行', /* 验证单笔同步写入的规格对用户可见且不留空标签。 */ () => {
    render(<OrderList />);
    expect(screen.getAllByText(/颜色 \/ 红/).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByTitle('查看详情'));
    expect(screen.getByText('规格')).toBeTruthy();

    cleanup();
    // emptySpecOrder 是没有平台规格的同一订单，用于验证规格行不会显示空标签。
    const emptySpecOrder: Order = { ...orderFixture, spec_name: '', spec_value: '' };
    orderListMocks.orders = [emptySpecOrder];
    render(<OrderList />);
    expect(screen.queryByText(/^规格/)).toBeNull();
  });

  test('发货、单笔同步和删除操作分别调用对应 API', /* 当前回调验证订单行动作和结果收束。 */ async () => {
    render(<OrderList />);
    fireEvent.click(screen.getByText('立即发货'));
    expect(screen.getByText('请选择发货方式：')).toBeTruthy();
    fireEvent.click(screen.getByText('仅修改闲鱼发货状态'));
    await waitFor(/* shipAssertion 等待订单发货 API 完成。 */ () => expect(orderListMocks.manualShipOrder).toHaveBeenCalledWith(['order-1'], 'status_only'));
    expect(screen.getByText('✓ 发货成功')).toBeTruthy();
    expect(orderListMocks.loadOrders).toHaveBeenCalled();

    fireEvent.click(screen.getByTitle('同步订单'));
    await waitFor(/* singleSyncAssertion 等待单笔订单同步 API 完成。 */ () => expect(orderListMocks.syncSingleOrder).toHaveBeenCalledWith('order-1', { force: false }));
    expect(orderListMocks.loadOrders).toHaveBeenCalledTimes(2);

    fireEvent.click(screen.getByTitle('强制获取详情（跳过账号刷新间隔）'));
    await waitFor(/* forceFetchAssertion 等待强制获取详情 API 完成。 */ () => expect(orderListMocks.syncSingleOrder).toHaveBeenCalledWith('order-1', { force: true }));
    expect(orderListMocks.loadOrders).toHaveBeenCalledTimes(3);

    fireEvent.click(screen.getByTitle('删除订单'));
    await waitFor(/* deleteAssertion 等待订单删除 API 完成。 */ () => expect(orderListMocks.deleteOrder).toHaveBeenCalledWith('order-1'));
    // 单笔同步与强制获取各刷新一次列表；删除当前页唯一订单时改为回退页码而不重新加载。
    expect(orderListMocks.loadOrders).toHaveBeenCalledTimes(3);
    expect(orderListMocks.setPage).toHaveBeenCalledWith(expect.any(Function));
  });

  test('分页按钮使用函数式更新并遵守边界状态', /* 当前回调验证订单分页控件的可操作边界。 */ () => {
    render(<OrderList />);
    fireEvent.click(screen.getByRole('button', { name: '上一页' }));
    fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    expect(orderListMocks.setPage).toHaveBeenCalledWith(expect.any(Function));
    // pageUpdaters 保存页面翻页使用的函数式更新回调。
    const pageUpdaters = orderListMocks.setPage.mock.calls.filter(/* pageUpdaterCall 筛选分页函数式更新调用。 */ call => typeof call[0] === 'function');
    expect(pageUpdaters).toHaveLength(2);
    expect(pageUpdaters[0][0](2)).toBe(1);
    expect(pageUpdaters[1][0](2)).toBe(3);
  });
});

test('本地刷新按钮明确区分平台同步且不会创建后台任务', /* 验证刷新入口只调用本地列表动作。 */ () => {
  vi.clearAllMocks();
  window.history.replaceState({}, '', '/app/orders');
  render(<OrderList />);
  fireEvent.click(screen.getByRole('button', { name: '刷新当前列表' }));
  expect(orderListMocks.refreshOrders).toHaveBeenCalledTimes(1);
  expect(orderListMocks.syncOrders).not.toHaveBeenCalled();
  cleanup();
});

test('订单详情弹窗提供自动化日志与联系买家无刷新跳转，并消费 URL 深链参数', /* 验证订单详情四向跳转与深链定位。 */ async () => {
  vi.clearAllMocks();
  // navigateMock 引用被拦截的跨页跳转函数。
  const navigateMock = vi.mocked(navigateToAppRoute);
  orderListMocks.orders = [orderFixture];
  orderListMocks.getOrderDeliveredCards.mockResolvedValue([]);
  orderListMocks.getOwnershipApproval.mockResolvedValue(null);
  window.history.replaceState({}, '', '/app/orders?order_id=order-1&search=order-1');

  render(<OrderList />);
  await waitFor(/* 等待深链自动打开订单详情弹窗。 */ () => expect(screen.getByText('订单详情')).toBeTruthy());
  expect(orderListMocks.setSearchText).toHaveBeenCalledWith('order-1');
  expect(window.location.search).toBe('');

  fireEvent.click(screen.getByRole('button', { name: '自动化日志' }));
  expect(navigateMock).toHaveBeenLastCalledWith('/app/rules', { tab: 'logs', order_id: 'order-1' });

  fireEvent.click(screen.getByTitle('查看详情'));
  await waitFor(/* 等待再次打开订单详情弹窗。 */ () => expect(screen.getByRole('button', { name: '联系买家' })).toBeTruthy());
  fireEvent.click(screen.getByRole('button', { name: '联系买家' }));
  expect(navigateMock).toHaveBeenLastCalledWith('/app/chat', {
    account_id: 'account-1',
    buyer_id: 'buyer-1',
    chat_id: 'chat-1',
  });

  // 模拟 popstate 深链指向当前页未包含的订单，验证单订单详情回退。
  orderListMocks.getOrderDetail.mockResolvedValueOnce({
    success: true,
    data: { ...orderFixture, order_id: 'order-remote', buyer_id: 'buyer-remote', quantity: '1', order_status: 'shipped', status: 'shipped' },
  });
  act(/* 通过 popstate 触发远端订单深链。 */ () => {
    window.history.pushState({}, '', '/app/orders?order_id=order-remote');
    window.dispatchEvent(new PopStateEvent('popstate'));
  });
  await waitFor(/* 等待单订单详情拉取并展示远端订单号。 */ () => expect(screen.getByText('order-remote')).toBeTruthy());
  expect(window.location.search).toBe('');
  cleanup();
});
