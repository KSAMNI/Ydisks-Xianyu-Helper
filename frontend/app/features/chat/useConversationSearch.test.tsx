// @vitest-environment jsdom
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { searchConversationMessages } from './api';
import type { ChatMessage } from './models';
import { useConversationSearch } from './useConversationSearch';

vi.mock('./api', /* conversationSearchApiMock 提供会内消息搜索接口的可控替身。 */ () => ({
  searchConversationMessages: vi.fn(),
}));

// searchConversationMock 是会内搜索接口的可控替身。
const searchConversationMock = vi.mocked(searchConversationMessages);

/** makeMessage 构造指定主键与正文的最小聊天消息夹具。 */
const makeMessage = (
  // id 是消息主键。
  id: number,
  // content 是消息正文。
  content: string,
): ChatMessage => ({
  id,
  account_id: 'acc-1',
  chat_id: 'chat-1',
  message_key: `key-${id}`,
  direction: 'incoming',
  sender_id: 'buyer-1',
  sender_name: '买家',
  message_type: 'text',
  content,
  status: 'received',
  sent_at: id * 10,
});

describe('useConversationSearch', /* 覆盖会内搜消息防抖、上下条循环切换、失败、取消与切会话重置。 */ () => {
  beforeEach(/* 启用假定时器并清空替身调用记录。 */ () => {
    vi.useFakeTimers();
    vi.clearAllMocks();
  });

  afterEach(/* 恢复真实定时器避免跨用例污染。 */ () => {
    vi.useRealTimers();
  });

  test('命中结果自动定位首条并支持上/下一条循环切换与回车提交', /* 验证会内搜索完整交互链路。 */ async () => {
    // onLocateMessage 记录被触发定位的消息主键序列。
    const onLocateMessage = vi.fn();
    // hits 是模拟返回的 3 条命中消息。
    const hits = [makeMessage(30, '第1条命中'), makeMessage(20, '第2条命中'), makeMessage(10, '第3条命中')];
    searchConversationMock.mockResolvedValue(hits);

    // hook 挂载会内搜索 Hook。
    const hook = renderHook(/* 渲染会话内搜索 Hook。 */ () => useConversationSearch({
      accountID: 'acc-1',
      chatID: 'chat-1',
      onLocateMessage,
    }));

    act(/* 展开搜索栏并输入关键词。 */ () => {
      hook.result.current.toggleSearch();
      hook.result.current.setQuery('命中');
    });
    expect(hook.result.current.open).toBe(true);

    await act(/* 推进 300ms 防抖完成会内搜索。 */ async () => {
      await vi.advanceTimersByTimeAsync(300);
    });
    expect(searchConversationMock).toHaveBeenCalledWith(
      { accountId: 'acc-1', chatId: 'chat-1', q: '命中', limit: 50 },
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
    expect(hook.result.current.matches).toHaveLength(3);
    expect(hook.result.current.activeIndex).toBe(0);
    expect(onLocateMessage).toHaveBeenLastCalledWith(30);

    act(/* 点击下一条定位到第 2 条。 */ () => { hook.result.current.goNext(); });
    expect(hook.result.current.activeIndex).toBe(1);
    expect(onLocateMessage).toHaveBeenLastCalledWith(20);

    act(/* 关键词未变时回车直接跳到下一条（第 3 条）。 */ () => { hook.result.current.submitSearch(); });
    expect(hook.result.current.activeIndex).toBe(2);
    expect(onLocateMessage).toHaveBeenLastCalledWith(10);

    act(/* 到达末尾后再次下一条回绕到第 1 条。 */ () => { hook.result.current.goNext(); });
    expect(hook.result.current.activeIndex).toBe(0);
    expect(onLocateMessage).toHaveBeenLastCalledWith(30);

    act(/* 在首条点击上一条回绕到最后一条。 */ () => { hook.result.current.goPrev(); });
    expect(hook.result.current.activeIndex).toBe(2);
    expect(onLocateMessage).toHaveBeenLastCalledWith(10);
    hook.unmount();
  });

  test('切换会话取消在途请求并收起搜索栏，过期响应不会触发定位', /* 验证切会话时的取消、收起和晚到响应隔离。 */ async () => {
    // onLocateMessage 用于断言过期响应不得触发新会话定位。
    const onLocateMessage = vi.fn();
    // capturedSignal 记录旧会话搜索请求的取消信号。
    let capturedSignal: AbortSignal | undefined;
    // resolveOld 控制旧会话搜索请求的完成时机。
    let resolveOld!: (rows: ChatMessage[]) => void;
    searchConversationMock.mockImplementationOnce(/* 捕获旧会话请求信号并返回挂起 Promise。 */ (_params, options) => {
      capturedSignal = options?.signal;
      return new Promise<ChatMessage[]>(/* complete 保存旧请求决议回调。 */ complete => { resolveOld = complete; });
    });

    // hook 挂载支持动态切换 chatID 的会内搜索 Hook。
    const hook = renderHook(
      /* props 保存当前会话参数。 */ ({ chatID }: { /** chatID 是当前渲染的目标会话标识。 */ chatID: string }) => useConversationSearch({
        accountID: 'acc-1',
        chatID,
        onLocateMessage,
      }),
      { initialProps: { chatID: 'chat-1' } },
    );

    act(/* 展开搜索栏并输入关键词后立即提交。 */ () => {
      hook.result.current.openSearch();
      hook.result.current.setQuery('旧词');
    });
    await act(/* 等待防抖发出请求。 */ async () => {
      await vi.advanceTimersByTimeAsync(300);
    });
    expect(capturedSignal?.aborted).toBe(false);

    hook.rerender({ chatID: 'chat-2' });
    expect(capturedSignal?.aborted).toBe(true);
    expect(hook.result.current.open).toBe(false);
    expect(hook.result.current.query).toBe('');

    await act(/* 释放旧会话迟到响应，验证既不写入命中也不触发定位。 */ async () => {
      resolveOld([makeMessage(99, '迟到旧命中')]);
      await Promise.resolve();
    });
    expect(hook.result.current.matches).toEqual([]);
    expect(onLocateMessage).not.toHaveBeenCalled();
    hook.unmount();
  });

  test('会内搜索失败记录错误信息且忽略主动取消错误', /* 验证非取消失败可展示、主动取消保持静默。 */ async () => {
    // onLocateMessage 是本用例不期望被调用的定位回调。
    const onLocateMessage = vi.fn();
    searchConversationMock.mockRejectedValueOnce(new Error('本地索引读取失败'));

    // hook 挂载会内搜索 Hook。
    const hook = renderHook(/* 渲染会话内搜索 Hook。 */ () => useConversationSearch({
      accountID: 'acc-1',
      chatID: 'chat-1',
      onLocateMessage,
    }));

    act(/* 打开搜索栏并提交失败关键词。 */ () => {
      hook.result.current.openSearch();
      hook.result.current.setQuery('异常词');
    });
    await act(/* 等待防抖请求失败。 */ async () => {
      await vi.advanceTimersByTimeAsync(300);
    });
    expect(hook.result.current.error).toBe('本地索引读取失败');
    expect(hook.result.current.hasSearched).toBe(true);
    expect(hook.result.current.matches).toEqual([]);
    expect(onLocateMessage).not.toHaveBeenCalled();
    hook.unmount();
  });
});
