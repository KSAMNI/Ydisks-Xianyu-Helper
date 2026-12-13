// @vitest-environment jsdom
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { searchChat } from './api';
import type { ChatMessage, ChatSearchResult, ChatSession } from './models';
import {
  buildMessageSnippet,
  formatMatchedFieldLabels,
  splitHighlightSegments,
  useChatSearch,
} from './useChatSearch';

vi.mock('./api', /* chatSearchApiMock 为本地全量搜索 Hook 测试提供可控接口替身。 */ () => ({
  searchChat: vi.fn(),
}));

// searchChatMock 是本地全量聊天搜索接口的可控替身。
const searchChatMock = vi.mocked(searchChat);

// sessionFixture 是搜索命中使用的基础会话摘要夹具。
const sessionFixture: ChatSession = {
  account_id: 'acc-1',
  chat_id: 'chat-1',
  peer_user_id: 'buyer-1',
  peer_name: '张先生',
  buyer_note: '老客VIP',
  item_title: '月卡会员',
  last_message: '已拍下请发货',
  last_message_at: 100,
  unread_count: 0,
};

// messageFixture 是搜索命中使用的基础聊天消息夹具。
const messageFixture: ChatMessage = {
  id: 88,
  account_id: 'acc-1',
  chat_id: 'chat-1',
  message_key: 'msg-88',
  direction: 'incoming',
  sender_id: 'buyer-1',
  sender_name: '张先生',
  message_type: 'text',
  content: '请帮我核对一下激活码',
  status: 'received',
  sent_at: 100,
};

/** deferred 创建由测试手动控制完成时机的 Promise，用于验证并发乱序与晚到响应隔离。 */
const deferred = <T,>(): {
  /** promise 是待手动决议的异步对象。 */
  promise: Promise<T>;
  /** resolve 使用指定结果完成 Promise。 */
  resolve: (value: T) => void;
  /** reject 使用指定错误拒绝 Promise。 */
  reject: (reason: unknown) => void;
} => {
  // resolve、reject 保存由测试拥有的决议回调。
  let resolve!: (value: T) => void;
  // reject 保存由测试拥有的失败拒绝回调。
  let reject!: (reason: unknown) => void;
  // promise 是暴露给被测逻辑等待的异步任务。
  const promise = new Promise<T>(/* complete、fail 捕获 Promise 构造器的决议函数。 */ (complete, fail) => {
    resolve = complete;
    reject = fail;
  });
  return { promise, resolve, reject };
};

describe('useChatSearch 与搜索辅助函数', /* 覆盖防抖、账号范围切换、失败、取消与晚到响应隔离。 */ () => {
  beforeEach(/* 在每条测试前启用假定时器并清空替身调用记录。 */ () => {
    vi.useFakeTimers();
    vi.clearAllMocks();
  });

  afterEach(/* 在每条测试后恢复真实定时器，避免影响其他套件。 */ () => {
    vi.useRealTimers();
  });

  test('命中字段映射去重、片段截取与字面高亮拆分行为正确', /* 验证纯辅助函数对中文映射、长正文截断和正则特殊字符的处理。 */ () => {
    expect(formatMatchedFieldLabels(['buyer_name', 'buyer_id', 'buyer_note', 'item_title', 'item_id', 'order', 'last_message'])).toEqual([
      '昵称', '备注', '商品', '订单', '最近消息',
    ]);
    // longText 是超过前后半径窗口的长消息正文。
    const longText = `${'前缀内容'.repeat(15)}激活码[ABC]${'后续说明'.repeat(15)}`;
    // snippet 保存围绕关键词截取出的展示片段。
    const snippet = buildMessageSnippet(longText, '激活码[abc]', 8);
    expect(snippet.startsWith('…')).toBe(true);
    expect(snippet.endsWith('…')).toBe(true);
    expect(snippet).toContain('激活码[ABC]');
    expect(splitHighlightSegments('购买 [VIP] 套餐', '[vip]')).toEqual([
      { text: '购买 ', matched: false },
      { text: '[VIP]', matched: true },
      { text: ' 套餐', matched: false },
    ]);
  });

  test('300ms 防抖发起本地搜索，切换全部账号范围与清空搜索正常生效', /* 验证防抖、scope 切换与 clearSearch 重置。 */ async () => {
    // currentResult 是当前账号范围下的命中结果。
    const currentResult: ChatSearchResult = {
      sessions: [{ session: sessionFixture, matched_fields: ['buyer_note'] }],
      messages: [{ message: messageFixture, session: sessionFixture }],
    };
    // allResult 是全账号范围下的命中结果。
    const allResult: ChatSearchResult = {
      sessions: [{ session: { ...sessionFixture, account_id: 'acc-2', chat_id: 'chat-2' }, matched_fields: ['order'] }],
      messages: [],
    };
    searchChatMock.mockResolvedValueOnce(currentResult).mockResolvedValueOnce(allResult);

    // hook 挂载本地搜索 Hook。
    const hook = renderHook(/* 渲染当前账号下的本地搜索 Hook。 */ () => useChatSearch({ activeAccountID: 'acc-1' }));

    act(/* 连续输入两次，验证 300ms 内只发送最后一次关键词。 */ () => {
      hook.result.current.setQuery('激');
      hook.result.current.setQuery('激活码');
    });
    expect(hook.result.current.isSearching).toBe(true);
    expect(hook.result.current.loading).toBe(true);
    expect(searchChatMock).not.toHaveBeenCalled();

    await act(/* 推进 300ms 触发防抖后的第一次搜索。 */ async () => {
      await vi.advanceTimersByTimeAsync(300);
    });
    expect(searchChatMock).toHaveBeenCalledTimes(1);
    expect(searchChatMock).toHaveBeenLastCalledWith(
      { q: '激活码', accountId: 'acc-1', scope: 'all', limit: 30 },
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
    expect(hook.result.current.loading).toBe(false);
    expect(hook.result.current.sessions).toEqual(currentResult.sessions);
    expect(hook.result.current.messages).toEqual(currentResult.messages);

    act(/* 切换到全部账号范围，应当不带 accountId 重新检索。 */ () => {
      hook.result.current.setAccountScope('all');
    });
    await act(/* 推进防抖计时器完成全部账号搜索。 */ async () => {
      await vi.advanceTimersByTimeAsync(300);
    });
    expect(searchChatMock).toHaveBeenCalledTimes(2);
    expect(searchChatMock).toHaveBeenLastCalledWith(
      { q: '激活码', accountId: undefined, scope: 'all', limit: 30 },
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
    expect(hook.result.current.sessions).toEqual(allResult.sessions);

    act(/* 清空搜索后立即退出搜索态并清空结果。 */ () => {
      hook.result.current.clearSearch();
    });
    expect(hook.result.current.isSearching).toBe(false);
    expect(hook.result.current.sessions).toEqual([]);
    expect(hook.result.current.messages).toEqual([]);
    hook.unmount();
  });

  test('晚到旧响应被取消和代次隔离，不覆盖最新搜索结果，且非取消错误可见', /* 验证 AbortController 取消、乱序响应丢弃和错误恢复。 */ async () => {
    // firstDeferred 控制第一次较慢搜索请求的完成时机。
    const firstDeferred = deferred<ChatSearchResult>();
    // secondDeferred 控制第二次较快搜索请求的完成时机。
    const secondDeferred = deferred<ChatSearchResult>();
    // capturedSignals 记录每次请求收到的 AbortSignal。
    const capturedSignals: AbortSignal[] = [];
    searchChatMock
      .mockImplementationOnce(/* 捕获第一次请求的取消信号并返回延迟 Promise。 */ (_params, options) => {
        if (options?.signal) capturedSignals.push(options.signal);
        return firstDeferred.promise;
      })
      .mockImplementationOnce(/* 捕获第二次请求的取消信号并返回延迟 Promise。 */ (_params, options) => {
        if (options?.signal) capturedSignals.push(options.signal);
        return secondDeferred.promise;
      })
      .mockRejectedValueOnce(new Error('数据库繁忙'));

    // hook 挂载本地搜索 Hook。
    const hook = renderHook(/* 渲染当前账号下的本地搜索 Hook。 */ () => useChatSearch({ activeAccountID: 'acc-1' }));

    act(/* 输入第一个关键词。 */ () => { hook.result.current.setQuery('旧关键词'); });
    await act(/* 触发第一个在途请求。 */ async () => { await vi.advanceTimersByTimeAsync(300); });
    expect(capturedSignals).toHaveLength(1);
    expect(capturedSignals[0].aborted).toBe(false);

    act(/* 在第一个请求完成前输入新关键词。 */ () => { hook.result.current.setQuery('新关键词'); });
    expect(capturedSignals[0].aborted).toBe(true);
    await act(/* 触发第二个在途请求。 */ async () => { await vi.advanceTimersByTimeAsync(300); });
    expect(capturedSignals).toHaveLength(2);

    // latestResult 是新关键词的合法结果。
    const latestResult: ChatSearchResult = {
      sessions: [{ session: { ...sessionFixture, peer_name: '最新命中' }, matched_fields: ['buyer_name'] }],
      messages: [],
    };
    await act(/* 先完成第二次请求。 */ async () => {
      secondDeferred.resolve(latestResult);
      await secondDeferred.promise;
    });
    expect(hook.result.current.sessions[0]?.session.peer_name).toBe('最新命中');

    await act(/* 再让已过期的第一次请求晚到返回，必须被代次守卫丢弃。 */ async () => {
      firstDeferred.resolve({
        sessions: [{ session: { ...sessionFixture, peer_name: '过期脏数据' }, matched_fields: ['buyer_name'] }],
        messages: [],
      });
      await firstDeferred.promise;
    });
    expect(hook.result.current.sessions[0]?.session.peer_name).toBe('最新命中');

    act(/* 发起第三次必然失败的搜索，验证错误信息被记录。 */ () => { hook.result.current.setQuery('触发错误'); });
    await act(/* 等待第三次防抖请求失败。 */ async () => { await vi.advanceTimersByTimeAsync(300); });
    expect(hook.result.current.error).toBe('数据库繁忙');
    expect(hook.result.current.loading).toBe(false);
    hook.unmount();
  });
});
