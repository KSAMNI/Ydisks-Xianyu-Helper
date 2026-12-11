// @vitest-environment jsdom
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { useOrderActions } from './orderActions';
import { OrderRefreshStillRunningError } from './refreshErrors';
import type { OrderRefreshPollOptions, OrderRefreshResponse } from './api';

// mocks 仅替换本地同步适配层，测试不访问平台。
const mocks = vi.hoisted(/* 创建可控制状态与迟到响应的替身。 */ () => ({ sync: vi.fn(), job: vi.fn() }));
vi.mock('./api', /* 保留其它域能力，替换本次同步链。 */ async original => {
  // api 是原 feature 模块，用于保留错误归一函数。
  const api = await original<typeof import('./api')>();
  return { ...api, syncOrders: mocks.sync, getOrderRefreshJob: mocks.job };
});

// result 是服务端完整同步摘要，零变化也属于成功。
const result: OrderRefreshResponse = { partial_failure: false, message: '已完成', summary: { discovered: 0, list_updated: 0, soft_deleted: 0, detail_total: 0, total: 0, updated: 0, no_change: 0, failed: 0, restored: 0, reassigned: 0 }, results: [] };

/** deferred 为 T 类型结果提供显式完成入口，不靠计时制造交错。 */
function deferred<T>() {
  // resolve/reject 是测试释放在途操作的入口。
  let resolve!: (value: T) => void;
  // reject 是测试注入失败的入口。
  let reject!: (error: Error) => void;
  // promise 属于当前测试控制的请求。
  const promise = new Promise<T>(/* done/fail 保存成功与失败入口。 */ (done, fail) => { resolve = done; reject = fail; });
  return { promise, resolve, reject };
}

/** createHook 使用动态 accountFilter 复现筛选切换，loadOrders 只记录本地列表读取。 */
function createHook() {
  // loadOrders 是本地列表刷新替身，不访问闲鱼。
  const loadOrders = vi.fn().mockResolvedValue(undefined);
  // hook 拥有动作协调器生命周期。
  const hook = renderHook(/* accountFilter 是当前账号筛选。 */ ({ accountFilter }) => useOrderActions({ orders: [], page: 1, setPage: vi.fn(), loadOrders, accountFilter, filter: 'all' }), { initialProps: { accountFilter: 'a' } });
  return { hook, loadOrders };
}

beforeEach(/* 每项用例重建网络队列与浏览器结果提示。 */ () => {
  vi.resetAllMocks();
  vi.spyOn(window, 'alert').mockImplementation(/* 屏蔽测试结果对话框。 */ () => undefined);
  mocks.sync.mockResolvedValue(result);
});
afterEach(/* 恢复浏览器提示，测试网络不影响其他文件。 */ () => vi.restoreAllMocks());

test('进度由排队和运行回报驱动，本地收尾前保持忙碌', /* 验证真实阶段与单任务提交。 */ async () => {
  // pending 保存正在运行的任务。
  const pending = deferred<OrderRefreshResponse>();
  // options 提供适配层真实状态回调。
  let options!: OrderRefreshPollOptions;
  mocks.sync.mockImplementationOnce(/* control 是本次任务的展示回调。 */ (_account, _status, control) => { options = control; return pending.promise; });
  // hook、loadOrders 记录同步阶段与本地收尾。
  const { hook, loadOrders } = createHook();
  // task 是当前唯一提交。
  let task!: Promise<void>;
  act(/* 发起同步。 */ () => { task = hook.result.current.handleSync(); });
  expect(hook.result.current.syncStage).toBe('starting');
  act(/* 服务器排队回报。 */ () => options.onStatus?.('queued', 'job-one'));
  expect(hook.result.current.syncStage).toBe('queued');
  act(/* 服务器开始运行回报。 */ () => options.onStatus?.('running', 'job-one'));
  expect(hook.result.current.syncStage).toBe('running');
  expect(hook.result.current.syncLoading).toBe(true);
  await act(/* 重复点击只被忽略。 */ async () => hook.result.current.handleSync());
  expect(mocks.sync).toHaveBeenCalledTimes(1);
  await act(/* 任务成功并本地刷新。 */ async () => { pending.resolve(result); await task; });
  expect(loadOrders).toHaveBeenCalledTimes(1);
  expect(hook.result.current.syncStage).toBe('succeeded');
  expect(hook.result.current.syncLoading).toBe(false);
});

test.each(['queued', 'running', 'failed', 'cancelled', 'succeeded'] as const)('后台任务查询 %s 不再次创建同步', /* status 是同一后台任务的持久化阶段。 */ async status => {
  mocks.sync.mockRejectedValueOnce(new OrderRefreshStillRunningError('job-existing'));
  mocks.job.mockResolvedValue({ jobId: 'job-existing', status, result: status === 'succeeded' ? result : undefined });
  // hook 是超过前端等待预算的现有任务。
  const { hook } = createHook();
  await act(/* 预算耗尽只显示后台仍在运行。 */ async () => hook.result.current.handleSync());
  expect(hook.result.current.syncStage).toBe('background');
  await act(/* 只读查询既有任务。 */ async () => hook.result.current.checkSyncStatus());
  expect(mocks.job).toHaveBeenCalledWith('job-existing');
  expect(mocks.sync).toHaveBeenCalledTimes(1);
  expect(hook.result.current.syncStage).toBe(status === 'succeeded' ? 'succeeded' : status === 'failed' || status === 'cancelled' ? 'failed' : 'background');
  expect(hook.result.current.syncChecking).toBe(false);
});

test('后台部分失败按失败计数识别，空摘要不能猜测已完成', /* 验证两种不完整终态的准确说明。 */ async () => {
  mocks.sync.mockRejectedValueOnce(new OrderRefreshStillRunningError('job-existing'));
  mocks.job.mockResolvedValueOnce({ status: 'succeeded' }).mockResolvedValueOnce({ status: 'succeeded', result: { ...result, summary: { ...result.summary, failed: 1 }, results: [{ cookie_id: 'a', success: false, error: '详情失败', message: '请核对' }] } });
  // hook 是后台任务详情。
  const { hook } = createHook();
  await act(/* 前端预算结束。 */ async () => hook.result.current.handleSync());
  await act(/* 无完整结果不能转成功。 */ async () => hook.result.current.checkSyncStatus());
  expect(hook.result.current.syncStage).toBe('background');
  await act(/* 有失败计数的结果不是全成功。 */ async () => hook.result.current.checkSyncStatus());
  expect(hook.result.current.syncStage).toBe('partial_failure');
  expect(hook.result.current.syncNotice).toContain('详情失败');
});

test.each([false, true])('查询失败或迟到结果在切换=%s 时安全收口', /* change 是否在在途查询期间切换账号。 */ async change => {
  mocks.sync.mockRejectedValueOnce(new OrderRefreshStillRunningError('job-existing'));
  // pending 控制后台查询的迟到结果。
  const pending = deferred<Awaited<ReturnType<typeof import('./api').getOrderRefreshJob>>>();
  mocks.job.mockReturnValueOnce(pending.promise);
  // hook 是动态账号详情。
  const { hook } = createHook();
  await act(/* 创建已有任务的展示。 */ async () => hook.result.current.handleSync());
  // task 是一次本地状态查询。
  let task!: Promise<void>;
  act(/* 查询开始。 */ () => { task = hook.result.current.checkSyncStatus(); });
  await act(/* 同时点击不能增加查询。 */ async () => hook.result.current.checkSyncStatus());
  expect(mocks.job).toHaveBeenCalledTimes(1);
  if (change) hook.rerender({ accountFilter: 'b' });
  await act(/* 释放查询失败。 */ async () => { pending.reject(new Error('读取失败')); await task; });
  expect(hook.result.current.syncChecking).toBe(false);
  expect(hook.result.current.syncStage).toBe(change ? 'idle' : 'background');
  expect(hook.result.current.syncNotice).toBe(change ? null : '读取失败');
});

test('旧进度回调与卸载后的结果不能复活界面', /* 验证新回调同样受代次与挂载边界保护。 */ async () => {
  // pending 是旧同步任务。
  const pending = deferred<OrderRefreshResponse>();
  // options 保存旧任务的状态回调。
  let options!: OrderRefreshPollOptions;
  mocks.sync.mockImplementationOnce(/* control 是旧任务进度回调。 */ (_account, _status, control) => { options = control; return pending.promise; });
  // hook 是可换账号的动作协调器。
  const { hook, loadOrders } = createHook();
  // task 保存旧任务。
  let task!: Promise<void>;
  act(/* 先提交旧账号任务。 */ () => { task = hook.result.current.handleSync(); });
  hook.rerender({ accountFilter: 'b' });
  act(/* 旧回报不能覆盖新范围。 */ () => options.onStatus?.('running', 'old-job'));
  expect(hook.result.current.syncStage).toBe('idle');
  hook.unmount();
  await act(/* 卸载后成功不得刷新旧列表。 */ async () => { pending.resolve(result); await task; });
  expect(loadOrders).not.toHaveBeenCalled();
});
