// @vitest-environment jsdom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { searchChat } from './api';
import type { AccountDetail, ChatSearchResult, ChatSession } from './models';
import { useChatDeepLink } from './useChatDeepLink';

vi.mock('./api', /* deepLinkApiMock 为聊天深链 buyer_id 补查提供可控替身。 */ () => ({
  searchChat: vi.fn(),
}));

// searchChatMock 是本地会话补查接口的可控替身。
const searchChatMock = vi.mocked(searchChat);

// accountsFixture 是双账号启用列表夹具。
const accountsFixture: AccountDetail[] = [
  { id: 'acc-1', enabled: true, auto_confirm: false, nickname: '账号一' },
  { id: 'acc-2', enabled: true, auto_confirm: false, nickname: '账号二' },
];

// localSessionFixture 是首屏已加载的本地会话夹具。
const localSessionFixture: ChatSession = {
  account_id: 'acc-1',
  chat_id: 'chat-local',
  peer_user_id: 'buyer-local',
  buyer_user_id: 'buyer-local',
  peer_name: '本地买家',
  last_message: '你好',
  last_message_at: 100,
  unread_count: 0,
};

// remoteSessionFixture 是未在首页、需通过 searchChat 定位的历史会话夹具。
const remoteSessionFixture: ChatSession = {
  account_id: 'acc-2',
  chat_id: 'chat-old',
  peer_user_id: 'buyer-old',
  buyer_user_id: 'buyer-old',
  peer_name: '历史买家',
  last_message: '之前的订单',
  last_message_at: 10,
  unread_count: 0,
};

describe('useChatDeepLink', /* 覆盖挂载与 popstate 下的 chat_id、本地 buyer_id、远端搜索 buyer_id 与参数清理。 */ () => {
  beforeEach(/* 重置地址栏路径与接口替身。 */ () => {
    vi.clearAllMocks();
    window.history.replaceState({}, '', '/app/chat');
  });

  afterEach(/* 卸载每条用例挂载的 Hook 实例，避免残留 popstate 监听影响后续用例。 */ () => cleanup());

  test('挂载时携带 account_id 与 chat_id 直接选中目标会话并清理查询参数', /* 验证 chat_id 直达深链消费与地址清理。 */ () => {
    window.history.replaceState({}, '', '/app/chat?account_id=acc-2&chat_id=chat-99&keep=1');
    // openConversation 记录深链触发的会话打开动作。
    const openConversation = vi.fn();
    // setActiveAccountID 记录账号切换动作。
    const setActiveAccountID = vi.fn();

    renderHook(/* 渲染深链消费 Hook。 */ () => useChatDeepLink({
      loading: false,
      accounts: accountsFixture,
      activeAccountID: 'acc-1',
      sessionsByAccount: { 'acc-1': [localSessionFixture], 'acc-2': [] },
      setActiveAccountID,
      openConversation,
    }));

    expect(openConversation).toHaveBeenCalledWith('acc-2', 'chat-99', { session: undefined });
    expect(searchChatMock).not.toHaveBeenCalled();
    expect(window.location.search).toBe('?keep=1');
  });

  test('仅携带 buyer_id 时优先在本地会话列表零请求匹配', /* 验证本地命中时不发起额外 searchChat 请求。 */ () => {
    window.history.replaceState({}, '', '/app/chat?buyer_id=buyer-local');
    // openConversation 记录深链打开动作。
    const openConversation = vi.fn();

    renderHook(/* 渲染深链消费 Hook。 */ () => useChatDeepLink({
      loading: false,
      accounts: accountsFixture,
      activeAccountID: 'acc-1',
      sessionsByAccount: { 'acc-1': [localSessionFixture], 'acc-2': [] },
      setActiveAccountID: vi.fn(),
      openConversation,
    }));

    expect(openConversation).toHaveBeenCalledWith('acc-1', 'chat-local', { session: localSessionFixture });
    expect(searchChatMock).not.toHaveBeenCalled();
    expect(window.location.search).toBe('');
  });

  test('本地未命中 buyer_id 时调用 searchChat(scope=sessions) 定位并支持 popstate 取消旧请求', /* 验证异步补查、popstate 再次定位与旧请求取消隔离。 */ async () => {
    window.history.replaceState({}, '', '/app/chat?account_id=acc-2&buyer_id=buyer-old');
    // capturedSignals 记录异步补查收到的 AbortSignal。
    const capturedSignals: AbortSignal[] = [];
    // resolveFirst 控制第一次异步 buyer_id 检索的完成时机。
    let resolveFirst!: (result: ChatSearchResult) => void;
    searchChatMock
      .mockImplementationOnce(/* 挂起第一次补查请求，用于验证新 popstate 到来时的取消隔离。 */ (_params, options) => {
        if (options?.signal) capturedSignals.push(options.signal);
        return new Promise<ChatSearchResult>(/* complete 保存首次补查决议回调。 */ complete => { resolveFirst = complete; });
      })
      .mockResolvedValueOnce({
        sessions: [{ session: remoteSessionFixture, matched_fields: ['buyer_id'] }],
        messages: [],
      });

    // openConversation 记录最终打开的目标会话。
    const openConversation = vi.fn();
    // hook 挂载深链消费 Hook，供后续派发 popstate 与卸载验证。
    const hook = renderHook(/* 渲染深链消费 Hook。 */ () => useChatDeepLink({
      loading: false,
      accounts: accountsFixture,
      activeAccountID: 'acc-1',
      sessionsByAccount: { 'acc-1': [localSessionFixture], 'acc-2': [] },
      setActiveAccountID: vi.fn(),
      openConversation,
    }));

    expect(searchChatMock).toHaveBeenCalledTimes(1);
    expect(searchChatMock).toHaveBeenLastCalledWith(
      { q: 'buyer-old', accountId: 'acc-2', scope: 'sessions', limit: 20 },
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
    expect(capturedSignals[0]?.aborted).toBe(false);

    // 模拟在第一次补查完成前又触发了一次新的 popstate 导航。
    act(/* 派发新的 popstate 导航，应取消旧请求并重新查询。 */ () => {
      window.history.pushState({}, '', '/app/chat?account_id=acc-2&buyer_id=buyer-old');
      window.dispatchEvent(new PopStateEvent('popstate'));
    });
    expect(capturedSignals[0]?.aborted).toBe(true);

    await waitFor(/* 等待第二次补查定位到历史会话并清理地址栏参数。 */ () => {
      expect(openConversation).toHaveBeenCalledWith('acc-2', 'chat-old', { session: remoteSessionFixture });
    });
    expect(window.location.search).toBe('');

    // 让已取消的第一次补查晚到完成，验证不会二次误触发 openConversation。
    await act(/* 释放旧请求晚到响应并确认其被忽略。 */ async () => {
      resolveFirst({
        sessions: [{ session: { ...remoteSessionFixture, chat_id: 'chat-stale' }, matched_fields: ['buyer_id'] }],
        messages: [],
      });
      await Promise.resolve();
    });
    expect(openConversation).toHaveBeenCalledTimes(1);
    hook.unmount();
  });
});
