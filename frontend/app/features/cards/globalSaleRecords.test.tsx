// @vitest-environment jsdom
import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { downloadBlob } from '../../../shared/browser/download';
import { exportAllCardSaleRecords, getAllCardSaleRecords } from './api';
import { useGlobalCardSaleExport, useGlobalCardSaleRecords } from './globalSaleRecords';
import type { CardSalePage } from './models';

vi.mock('./api', /* globalSaleApiMockFactory 提供全局卡密台账 Hook 的确定性 API 替身。 */ () => ({
  getAllCardSaleRecords: vi.fn(),
  exportAllCardSaleRecords: vi.fn(),
}));
vi.mock('../../../shared/browser/download', /* downloadMockFactory 屏蔽测试中的浏览器下载行为。 */ () => ({
  downloadBlob: vi.fn(),
}));

// listMock 是全站售出台账查询的可控替身。
const listMock = vi.mocked(getAllCardSaleRecords);
// exportMock 是全站售出台账 CSV 导出的可控替身。
const exportMock = vi.mocked(exportAllCardSaleRecords);
// downloadMock 记录触发的浏览器附件下载调用。
const downloadMock = vi.mocked(downloadBlob);

// pageOf 构造一页包含单条台账记录的测试分页结果。
const pageOf = (
  // content 是测试卡密明文。
  content: string,
  // totalPages 是总页数。
  totalPages = 1,
): CardSalePage => ({
  records: [
    {
      id: 1,
      cardId: 9,
      content,
      status: 'sold',
      cardName: '全站组',
      cookieId: 'acc-1',
      orderId: 'ord-1',
      itemId: 'item-1',
      buyerId: 'buyer-1',
      runId: 33,
      costCents: 990,
      buyerName: '测试买家',
      buyerNote: '常客',
      soldAtMs: 1_700_000_000_000,
    },
  ],
  total: 1,
  totalPages,
});

// deferred 创建可由测试手动触发完成或失败的 Promise，用于验证乱序与晚到响应隔离。
const deferred = <T,>() => {
  // resolve 与 reject 由测试手工调用以控制时序。
  let resolve!: (value: T) => void;
  // reject 用于手工触发失败分支。
  let reject!: (reason: unknown) => void;
  // promise 是挂起的异步任务。
  const promise = new Promise<T>(/* executor 捕获 Promise 的结算回调。 */ (res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
};

describe('useGlobalCardSaleRecords', /* 验证全站卡密台账 Hook 的检索、筛选、分页、失败恢复与竞态取消。 */ () => {
  beforeEach(/* 每个用例前重置 API 替身。 */ () => {
    vi.clearAllMocks();
  });

  test('支持首次加载、全部筛选维度切换、翻页与一键重置', /* 验证各筛选方法正确回退第一页并触发对应查询。 */ async () => {
    listMock.mockResolvedValue(pageOf('GLOBAL-1', 3));
    // result 是 Hook 渲染结果引用。
    const { result } = renderHook(/* hookFactory 创建全站台账查询 Hook。 */ () => useGlobalCardSaleRecords());
    expect(result.current.loading).toBe(true);
    await waitFor(/* 等待首次查询结束。 */ () => expect(result.current.loading).toBe(false));
    expect(result.current.page?.records[0].content).toBe('GLOBAL-1');

    act(/* 翻到第 2 页。 */ () => { result.current.setPage(2); });
    await waitFor(/* 等待第 2 页请求。 */ () => expect(listMock.mock.calls.at(-1)?.[0].page).toBe(2));

    act(/* 按状态筛选并验证页码归 1。 */ () => { result.current.setStatus('reserved'); });
    await waitFor(/* 等待状态筛选请求。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({ status: 'reserved', page: 1 }));

    act(/* 按卡密组筛选。 */ () => { result.current.setCardId(5); });
    await waitFor(/* 等待卡密组筛选请求。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({ cardId: 5, page: 1 }));

    act(/* 按账号、订单与买家筛选。 */ () => {
      result.current.setAccountId(' acc-9 ');
      result.current.setOrderId(' ord-9 ');
      result.current.setBuyerId(' buyer-9 ');
      result.current.applySearch(' VIP ');
    });
    await waitFor(/* 等待组合筛选请求。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({
      accountId: 'acc-9',
      orderId: 'ord-9',
      buyerId: 'buyer-9',
      search: 'VIP',
      page: 1,
    }));

    act(/* 重置全部筛选条件。 */ () => { result.current.resetFilters(); });
    await waitFor(/* 等待重置后的空条件查询。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({
      cardId: undefined,
      accountId: '',
      status: '',
      orderId: '',
      buyerId: '',
      search: '',
      page: 1,
    }));
  });

  test('加载失败展示中文错误并在重试后恢复，非 Error 失败使用兜底文案', /* 验证错误状态与重试恢复。 */ async () => {
    listMock.mockRejectedValueOnce(new Error('数据库繁忙')).mockResolvedValueOnce(pageOf('RECOVERED'));
    // result 是失败重试场景下的 Hook 渲染结果引用。
    const { result } = renderHook(/* hookFactory 创建全站台账查询 Hook。 */ () => useGlobalCardSaleRecords());
    await waitFor(/* 等待首次失败提示。 */ () => expect(result.current.error).toBe('数据库繁忙'));
    expect(result.current.loading).toBe(false);
    act(/* 触发重试。 */ () => { result.current.reload(); });
    await waitFor(/* 等待重试成功。 */ () => expect(result.current.page?.records[0].content).toBe('RECOVERED'));
    expect(result.current.error).toBeNull();

    listMock.mockRejectedValueOnce('unknown-failure');
    act(/* 触发非 Error 失败。 */ () => { result.current.reload(); });
    await waitFor(/* 等待兜底文案出现。 */ () => expect(result.current.error).toBe('加载全局售出台账失败'));
  });

  test('筛选切换与卸载会取消旧请求并隔离晚到响应及晚到错误', /* 验证 AbortSignal 与 generation 双重保护。 */ async () => {
    // first 是首次挂起请求，second 是切换条件后的新请求。
    const first = deferred<CardSalePage>();
    // second 是新条件的挂起请求。
    const second = deferred<CardSalePage>();
    listMock.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
    // result 与 unmount 分别引用当前状态和卸载函数。
    const { result, unmount } = renderHook(/* hookFactory 创建全站台账查询 Hook。 */ () => useGlobalCardSaleRecords());
    // firstSignal 是首次请求的取消信号。
    const firstSignal = listMock.mock.calls[0][1] as AbortSignal;

    act(/* 在首次请求未完成时切换搜索词。 */ () => { result.current.applySearch('FRESH'); });
    await waitFor(/* 等待第二次请求发出。 */ () => expect(listMock).toHaveBeenCalledTimes(2));
    expect(firstSignal.aborted).toBe(true);

    await act(/* 新请求先返回。 */ async () => { second.resolve(pageOf('NEW-CODE')); });
    await waitFor(/* 等待新结果生效。 */ () => expect(result.current.page?.records[0].content).toBe('NEW-CODE'));

    await act(/* 旧请求晚到返回必须被丢弃。 */ async () => { first.resolve(pageOf('STALE-CODE')); });
    expect(result.current.page?.records[0].content).toBe('NEW-CODE');

    // staleFailure 是切换后才失败的旧请求。
    const staleFailure = deferred<CardSalePage>();
    listMock.mockReturnValueOnce(staleFailure.promise).mockResolvedValueOnce(pageOf('AFTER-ERROR'));
    act(/* 触发挂起重载。 */ () => { result.current.reload(); });
    act(/* 立即切换状态使上一请求过期。 */ () => { result.current.setStatus('sold'); });
    await waitFor(/* 等待新状态成功。 */ () => expect(result.current.page?.records[0].content).toBe('AFTER-ERROR'));
    await act(/* 过期请求晚到失败不得污染错误态。 */ async () => { staleFailure.reject(new Error('stale fail')); });
    expect(result.current.error).toBeNull();

    // pendingOnUnmount 是卸载时仍在途的请求。
    const pendingOnUnmount = deferred<CardSalePage>();
    listMock.mockReturnValueOnce(pendingOnUnmount.promise);
    act(/* 触发请求后立即卸载。 */ () => { result.current.reload(); });
    // lastSignal 是最后一次在途请求的取消信号。
    const lastSignal = listMock.mock.calls.at(-1)?.[1] as AbortSignal;
    unmount();
    expect(lastSignal.aborted).toBe(true);
  });
});

describe('useGlobalCardSaleExport', /* 验证全站 CSV 导出 Hook 的下载、失败、并发防重入与卸载取消。 */ () => {
  beforeEach(/* 重置导出与下载替身。 */ () => {
    vi.clearAllMocks();
  });

  test('导出成功触发下载、失败展示提示且忽略重复点击', /* 验证正常导出、失败恢复和并发防重入。 */ async () => {
    // pending 是挂起的首次导出任务。
    const pending = deferred<{ /** blob 是 CSV 二进制正文。 */ blob: Blob; /** filename 是下载文件名。 */ filename: string }>();
    exportMock.mockReturnValueOnce(pending.promise);
    const { result } = renderHook(/* hookFactory 创建全站导出 Hook。 */ () => useGlobalCardSaleExport());

    act(/* 触发第一次导出。 */ () => { void result.current.runExport({ status: 'sold', search: 'vip' }); });
    await waitFor(/* 等待进入导出中状态。 */ () => expect(result.current.exporting).toBe(true));

    await act(/* 导出进行中重复点击应被忽略。 */ async () => { await result.current.runExport({ status: 'sold', search: 'vip' }); });
    expect(exportMock).toHaveBeenCalledTimes(1);

    // csvBlob 是导出的 CSV 正文。
    const csvBlob = new Blob(['a,b']);
    await act(/* 完成导出。 */ async () => { pending.resolve({ blob: csvBlob, filename: 'sale.csv' }); });
    await waitFor(/* 等待导出结束。 */ () => expect(result.current.exporting).toBe(false));
    expect(downloadMock).toHaveBeenCalledWith(csvBlob, 'sale.csv');

    exportMock.mockRejectedValueOnce(new Error('导出超限')).mockRejectedValueOnce('boom');
    await act(/* 触发带消息失败。 */ async () => { await result.current.runExport({ status: '', search: '' }); });
    expect(result.current.exportError).toBe('导出超限');
    await act(/* 触发兜底失败。 */ async () => { await result.current.runExport({ status: '', search: '' }); });
    expect(result.current.exportError).toBe('导出全局台账失败');
  });

  test('卸载时取消在途导出并阻止晚到结果弹出下载', /* 验证弹窗关闭后不泄露晚到下载。 */ async () => {
    // pending 是卸载时仍在进行的导出任务。
    const pending = deferred<{ /** blob 是 CSV 二进制正文。 */ blob: Blob; /** filename 是下载文件名。 */ filename: string }>();
    exportMock.mockReturnValueOnce(pending.promise);
    const { result, unmount } = renderHook(/* hookFactory 创建全站导出 Hook。 */ () => useGlobalCardSaleExport());
    act(/* 发起导出。 */ () => { void result.current.runExport({ status: '', search: '' }); });
    // signal 是本次导出的取消信号。
    const signal = exportMock.mock.calls[0][1] as AbortSignal;
    unmount();
    expect(signal.aborted).toBe(true);
    await act(/* 晚到完成不得触发浏览器下载。 */ async () => { pending.resolve({ blob: new Blob(['late']), filename: 'late.csv' }); });
    expect(downloadMock).not.toHaveBeenCalled();
  });
});
