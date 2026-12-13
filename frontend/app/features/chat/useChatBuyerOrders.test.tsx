// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { navigateToAppRoute } from '../../../shared/browser/navigation';
import { getBuyerOrderDeliveredCards, getBuyerOrders } from './api';
import { ChatBuyerOrdersPanel } from './components/ChatBuyerOrdersPanel';
import type { ChatBuyerDeliveredCard, ChatBuyerOrder, ChatSession } from './models';
import { useChatBuyerOrders } from './useChatBuyerOrders';

vi.mock('./api', /* buyerOrdersApiMock 为买家订单与已发卡密速查测试提供可控替身。 */ () => ({
  getBuyerOrders: vi.fn(),
  getBuyerOrderDeliveredCards: vi.fn(),
}));

vi.mock('../../../shared/browser/navigation', /* navMock 捕获速查面板的一键跨页跳转参数。 */ () => ({
  navigateToAppRoute: vi.fn(),
}));

// getBuyerOrdersMock 是买家订单列表查询替身。
const getBuyerOrdersMock = vi.mocked(getBuyerOrders);
// getDeliveredCardsMock 是订单已发卡密按需查询替身。
const getDeliveredCardsMock = vi.mocked(getBuyerOrderDeliveredCards);
// navigateMock 是应用内跨页路由跳转替身。
const navigateMock = vi.mocked(navigateToAppRoute);

// orderFixture 是买家近期订单测试夹具。
const orderFixture: ChatBuyerOrder = {
  orderId: 'ORD-20260401-01',
  itemId: 'item-1',
  itemTitle: '网易云月卡自动发',
  itemImage: '',
  buyerId: 'buyer-1',
  specName: '套餐',
  specValue: '30天',
  quantity: '1',
  amount: '15.00',
  status: 'shipped',
  orderStatus: '已发货',
  cookieId: 'acc-1',
  createdAt: '2026-04-01T10:00:00Z',
};

// deliveredCardFixture 是包含敏感明文的已发卡密记录夹具。
const deliveredCardFixture: ChatBuyerDeliveredCard = {
  id: 501,
  cardId: 9,
  cardName: '网易云30天卡',
  cardType: 'data',
  content: 'SECRET-CARD-KEY-9999',
  status: 'sold',
  runId: 77,
  costCents: 900,
  cookieId: 'acc-1',
  orderId: 'ORD-20260401-01',
  itemId: 'item-1',
  buyerId: 'buyer-1',
  buyerName: '买家甲',
  buyerNote: '老客',
  createdAt: 1700000000,
  soldAt: 1700000005,
};

// sessionFixture 是卖家视角下的当前聊天会话夹具。
const sessionFixture: ChatSession = {
  account_id: 'acc-1',
  chat_id: 'chat-1',
  peer_user_id: 'buyer-1',
  peer_name: '买家甲',
  account_role: 'seller',
  buyer_user_id: 'buyer-1',
  last_message: '收到了',
  last_message_at: 100,
  unread_count: 0,
};

describe('useChatBuyerOrders 与 ChatBuyerOrdersPanel', /* 覆盖订单加载、卡密默认遮罩、切会话/关面板清空明文、取消与跨页跳转。 */ () => {
  beforeEach(/* 重置接口替身与剪贴板替身。 */ () => {
    vi.clearAllMocks();
    getBuyerOrdersMock.mockResolvedValue([orderFixture]);
    getDeliveredCardsMock.mockResolvedValue([deliveredCardFixture]);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
    });
  });

  afterEach(/* 清理渲染 DOM。 */ () => cleanup());

  test('按需加载卡密默认遮罩，关闭面板或切换会话立即清空内存中的卡密明文并忽略晚到响应', /* 验证安全边界与晚到卡密响应隔离。 */ async () => {
    // hook 挂载支持动态切换面板开关和会话上下文的 Hook。
    const hook = renderHook(
      /* props 控制速查面板是否打开及当前会话上下文。 */ (props: {
        /** open 控制面板开关。 */ open: boolean;
        /** chatID 是当前会话标识。 */ chatID: string;
        /** buyerID 是当前买家标识。 */ buyerID: string;
      }) => useChatBuyerOrders({
        open: props.open,
        accountID: 'acc-1',
        buyerID: props.buyerID,
        chatID: props.chatID,
      }),
      { initialProps: { open: true, chatID: 'chat-1', buyerID: 'buyer-1' } },
    );

    await waitFor(/* 等待买家订单列表加载完成。 */ () => expect(hook.result.current.orders).toHaveLength(1));
    expect(getDeliveredCardsMock).not.toHaveBeenCalled();

    act(/* 展开第一笔订单的已发卡密。 */ () => {
      hook.result.current.toggleOrderCards(orderFixture.orderId);
    });
    await waitFor(/* 等待按需卡密加载完成。 */ () => {
      expect(hook.result.current.cardsByOrder[orderFixture.orderId]).toHaveLength(1);
    });
    expect(hook.result.current.revealedCardIDs[deliveredCardFixture.id]).toBeFalsy();

    act(/* 用户主动点击显明文。 */ () => {
      hook.result.current.toggleRevealCard(deliveredCardFixture.id);
    });
    expect(hook.result.current.revealedCardIDs[deliveredCardFixture.id]).toBe(true);

    // 切换会话必须立即清空卡密明文缓存与显隐状态。
    getBuyerOrdersMock.mockResolvedValueOnce([]);
    hook.rerender({ open: true, chatID: 'chat-2', buyerID: 'buyer-2' });
    expect(hook.result.current.cardsByOrder).toEqual({});
    expect(hook.result.current.revealedCardIDs).toEqual({});
    expect(hook.result.current.expandedOrderIDs).toEqual({});

    // 重新回到会话 1，并模拟卡密请求未返回前关闭面板，验证请求被取消且晚到明文被丢弃。
    let cardSignal: AbortSignal | undefined;
    // resolveLateCards 控制旧卡密请求的晚到完成时机。
    let resolveLateCards!: (cards: ChatBuyerDeliveredCard[]) => void;
    getBuyerOrdersMock.mockResolvedValueOnce([orderFixture]);
    getDeliveredCardsMock.mockImplementationOnce(/* 捕获卡密请求信号并返回延迟 Promise。 */ (_orderId, signal) => {
      cardSignal = signal;
      return new Promise<ChatBuyerDeliveredCard[]>(/* complete 保存卡密完成回调。 */ complete => { resolveLateCards = complete; });
    });
    hook.rerender({ open: true, chatID: 'chat-1', buyerID: 'buyer-1' });
    await waitFor(/* 等待订单重新加载完成。 */ () => expect(hook.result.current.orders).toHaveLength(1));

    act(/* 触发按需读取卡密。 */ () => {
      hook.result.current.toggleOrderCards(orderFixture.orderId);
    });
    expect(cardSignal?.aborted).toBe(false);

    // 关闭面板立即取消在途卡密请求并清空内存。
    hook.rerender({ open: false, chatID: 'chat-1', buyerID: 'buyer-1' });
    expect(cardSignal?.aborted).toBe(true);
    expect(hook.result.current.cardsByOrder).toEqual({});

    await act(/* 释放晚到卡密响应，验证不得写入已关闭面板的内存状态。 */ async () => {
      resolveLateCards([deliveredCardFixture]);
      await Promise.resolve();
    });
    expect(hook.result.current.cardsByOrder).toEqual({});
    hook.unmount();
  });

  test('订单与卡密请求失败时暴露错误并支持重试', /* 验证订单列表失败和单笔卡密失败重试路径。 */ async () => {
    getBuyerOrdersMock.mockRejectedValueOnce(new Error('订单服务暂不可用')).mockResolvedValueOnce([orderFixture]);
    getDeliveredCardsMock.mockRejectedValueOnce(new Error('读取卡密失败')).mockResolvedValueOnce([deliveredCardFixture]);

    // hook 挂载买家订单 Hook。
    const hook = renderHook(/* 渲染打开状态的买家订单 Hook。 */ () => useChatBuyerOrders({
      open: true,
      accountID: 'acc-1',
      buyerID: 'buyer-1',
      chatID: 'chat-1',
    }));

    await waitFor(/* 等待首次订单加载失败。 */ () => expect(hook.result.current.ordersError).toBe('订单服务暂不可用'));

    act(/* 手动重试加载订单列表。 */ () => { hook.result.current.reloadOrders(); });
    await waitFor(/* 等待重试后订单加载成功。 */ () => expect(hook.result.current.orders).toHaveLength(1));

    act(/* 展开卡密触发首次失败。 */ () => { hook.result.current.toggleOrderCards(orderFixture.orderId); });
    await waitFor(/* 等待卡密错误信息写入。 */ () => expect(hook.result.current.cardsErrorByOrder[orderFixture.orderId]).toBe('读取卡密失败'));

    act(/* 点击重试加载该订单已发卡密。 */ () => { hook.result.current.retryOrderCards(orderFixture.orderId); });
    await waitFor(/* 等待重试后成功读取卡密。 */ () => expect(hook.result.current.cardsByOrder[orderFixture.orderId]).toEqual([deliveredCardFixture]));
    hook.unmount();
  });

  test('速查面板默认遮罩卡密、支持显明文复制与跨页跳转查看订单及自动化日志', /* 验证面板 UI 交互与跨页深链跳转参数。 */ async () => {
    render(
      <ChatBuyerOrdersPanel
        open
        accountID="acc-1"
        selectedSession={sessionFixture}
        onClose={/* 占位关闭回调。 */ () => {}}
      />,
    );

    await waitFor(/* 等待订单标题渲染到速查面板中。 */ () => expect(screen.getByText('网易云月卡自动发')).not.toBeNull());

    fireEvent.click(screen.getByRole('button', { name: '查看订单' }));
    expect(navigateMock).toHaveBeenCalledWith('/app/orders', {
      order_id: 'ORD-20260401-01',
      search: 'ORD-20260401-01',
    });

    fireEvent.click(screen.getByRole('button', { name: '自动化日志' }));
    expect(navigateMock).toHaveBeenLastCalledWith('/app/rules', {
      tab: 'logs',
      order_id: 'ORD-20260401-01',
    });

    fireEvent.click(screen.getByRole('button', { name: '已发卡密' }));
    await waitFor(/* 等待已发卡密渲染并确认默认遮罩不暴露明文。 */ () => expect(screen.getByText('网易云30天卡')).not.toBeNull());
    expect(screen.queryByText('SECRET-CARD-KEY-9999')).toBeNull();
    expect(screen.getByText('••••••••••••')).not.toBeNull();

    fireEvent.click(screen.getByRole('button', { name: '显示明文' }));
    expect(screen.getByText('SECRET-CARD-KEY-9999')).not.toBeNull();

    fireEvent.click(screen.getByRole('button', { name: '复制' }));
    await waitFor(/* 等待复制写入系统剪贴板并切换为已复制状态。 */ () => {
      expect(navigator.clipboard.writeText).toHaveBeenCalledWith('SECRET-CARD-KEY-9999');
    });
  });
});
