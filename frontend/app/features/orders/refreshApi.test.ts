import { afterEach, expect, test, vi } from 'vitest';
import { getOrderRefreshJob, syncOrders } from './api';

afterEach(/* 清理订单契约请求的全局网络替身。 */ () => vi.unstubAllGlobals());

test.each([false, true])('刷新计数兼容老任务并保留新任务统计，终态复查=%s', /* finalRead 决定使用普通轮询还是等待预算耗尽后的终态复查路径。 */ async (finalRead) => {
  // counts 分别表示旧任务省略统计、新任务提供恢复和错绑修正统计。
  for (const /* counts 是当前新旧持久化任务的计数字段组合。 */ counts of [{}, { restored: 3, reassigned: 2 }]) {
    // response 是旧后端仍合法返回的最小订单刷新结果。
    const response = { partial_failure: false, message: '同步完成', summary: { discovered: 0, list_updated: 0, soft_deleted: 0, detail_total: 0, total: 0, updated: 0, no_change: 0, failed: 0, ...counts }, results: [] };
    // fetchMock 按任务创建、终态查询顺序返回契约响应；预算耗尽路径不再发送取消命令。
    const fetchMock = vi.fn().mockResolvedValueOnce(Response.json({ success: true, job_id: 'job-counts', status: 'running' }));
    fetchMock.mockResolvedValueOnce(Response.json({ success: true, job_id: 'job-counts', status: 'succeeded', result: response }));
    vi.stubGlobal('fetch', fetchMock);
    // result 是 adapter 最终输出给 UI 的模型，两个可选 transport 字段必须已补零。
    const result = await syncOrders(undefined, undefined, { pollLimit: finalRead ? 0 : 1 });
    expect(result.summary).toMatchObject({ restored: counts.restored ?? 0, reassigned: counts.reassigned ?? 0 });
    expect(result.message).toBe('同步完成');
  }
});

test('进度回调仅消费既有任务状态，不增加请求', /* 验证创建、轮询和终态三个真实状态。 */ async () => {
  // response 是终态完整结果。
  const response = { partial_failure: false, message: '完成', summary: { discovered: 0, list_updated: 0, soft_deleted: 0, detail_total: 0, total: 0, updated: 0, no_change: 0, failed: 0 }, results: [] };
  // fetchMock 只包含一次创建和两次既有轮询。
  const fetchMock = vi.fn().mockResolvedValueOnce(Response.json({ success: true, job_id: 'job-progress', status: 'queued' })).mockResolvedValueOnce(Response.json({ success: true, job_id: 'job-progress', status: 'running' })).mockResolvedValueOnce(Response.json({ success: true, job_id: 'job-progress', status: 'succeeded', result: response }));
  // onStatus 记录适配层展示事件，不触发网络。
  const onStatus = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  await syncOrders(undefined, undefined, { pollLimit: 2, pollIntervalMs: 0, onStatus });
  expect(fetchMock).toHaveBeenCalledTimes(3);
  expect(onStatus.mock.calls).toEqual([['queued', 'job-progress'], ['running', 'job-progress'], ['succeeded', 'job-progress']]);
});

test.each([false, true])('既有任务状态查询归一终态结果，结果存在=%s', /* withResult 区分运行中和已完成的本地任务。 */ async withResult => {
  // response 是服务端任务的完整结果，旧记录没有恢复计数。
  const response = { partial_failure: false, message: '完成', summary: { discovered: 0, list_updated: 0, soft_deleted: 0, detail_total: 0, total: 0, updated: 0, no_change: 0, failed: 0 }, results: [] };
  // fetchMock 只提供一次本地 GET，不创建平台任务。
  const fetchMock = vi.fn().mockResolvedValueOnce(Response.json({ success: true, job_id: 'existing', status: withResult ? 'succeeded' : 'running', ...(withResult ? { result: response } : {}) }));
  vi.stubGlobal('fetch', fetchMock);
  // job 是 adapter 转换后的既有任务。
  const job = await getOrderRefreshJob('existing');
  expect(fetchMock).toHaveBeenCalledTimes(1);
  // request 是共享契约层创建的只读请求。
  const request = fetchMock.mock.calls[0][0] as Request;
  expect(request.method).toBe('GET');
  expect(request.url).toContain('/api/v1/orders/refresh/existing');
  if (withResult) expect(job.result?.summary).toMatchObject({ restored: 0, reassigned: 0 });
  else expect(job.result).toBeUndefined();
});
