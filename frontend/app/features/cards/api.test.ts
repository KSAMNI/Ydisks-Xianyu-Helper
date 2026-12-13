import { beforeEach, describe, expect, test, vi } from 'vitest';

// getMock 是卡密售出台账契约 GET 请求的共享客户端替身。
const { getMock } = vi.hoisted(/* getMockFactory 创建契约客户端 GET 方法替身。 */ () => ({ getMock: vi.fn() }));

// ContractMockResult 描述契约客户端返回给 runContractRequest 的最小结构。
interface ContractMockResult {
  // data 是解码成功的响应载荷。
  data?: unknown;
  // response 是保留响应头的底层响应对象。
  response?: Response;
}

vi.mock('../../../shared/api-contract/client', /* contractClientMockFactory 提供卡密 API 适配测试所需的契约依赖。 */ () => ({
  // contractClient 仅提供本测试用到的 GET 方法。
  contractClient: { GET: getMock },
  // contractMultipartBody 在本测试中直通返回。
  contractMultipartBody: /* value 为直通参数。 */ (value: unknown) => value,
  // runContractRequest 执行适配器传入的契约请求回调并透传调用方信号。
  runContractRequest: /* execute 是适配器构造的契约请求回调，options 是调用方传入的控制选项。 */ async (
    execute: (signal: AbortSignal) => Promise<ContractMockResult>,
    options?: { /** signal 是外部取消信号。 */ signal?: AbortSignal },
  ) => (await execute(options?.signal ?? new AbortController().signal)).data,
}));

import { exportAllCardSaleRecords, getAllCardSaleRecords, getCardSaleRecords } from './api';

// GetCallArgs 描述测试中检查的契约 GET 调用参数结构。
interface GetCallArgs {
  // params 保存路径与查询参数。
  params?: { /** query 是查询键值对。 */ query?: Record<string, unknown>; /** path 是路径键值对。 */ path?: Record<string, unknown> };
  // parseAs 是响应解码方式。
  parseAs?: string;
  // signal 是传递给底层请求的取消信号。
  signal?: AbortSignal;
}

describe('cards sale records api adapter', /* 验证单卡密组与全局卡密售出台账的查询参数映射、字段归一化与 CSV 导出。 */ () => {
  beforeEach(/* 每个用例前重置契约 GET 替身。 */ () => {
    getMock.mockReset();
  });

  test('getCardSaleRecords 完整映射 cardId、runId、costCents、buyerName 与 buyerNote', /* 验证单卡密组台账不丢弃新增溯源字段。 */ async () => {
    getMock.mockResolvedValue({
      data: {
        success: true,
        total: 2,
        page: 1,
        page_size: 20,
        total_pages: 0,
        data: [
          {
            id: 11,
            card_id: 5,
            card_name: '会员月卡',
            card_type: 'data',
            content: 'CODE-1',
            status: 'sold',
            cookie_id: 'acc-1',
            order_id: 'ord-1',
            item_id: 'item-1',
            buyer_id: 'buyer-1',
            run_id: 99,
            cost_cents: 880,
            buyer_name: '小红',
            buyer_note: '老客户',
            created_at: 100,
            sold_at: 200,
          },
          {
            id: 12,
            card_id: 5,
            card_name: '会员月卡',
            card_type: 'data',
            content: 'CODE-2',
            status: 'reserved',
            cookie_id: 'acc-1',
            order_id: 'ord-2',
            item_id: 'item-2',
            buyer_id: 'buyer-2',
            created_at: 150,
            sold_at: 0,
          },
        ],
      },
    });

    // page 是归一化后的单卡密组售出分页。
    const page = await getCardSaleRecords(5, { status: '', search: ' CODE ', page: 1, pageSize: 20 });
    expect(getMock.mock.calls[0][0]).toBe('/api/v1/cards/{card_id}/sale-records');
    expect(page.totalPages).toBe(1);
    expect(page.records[0]).toEqual({
      id: 11,
      cardId: 5,
      content: 'CODE-1',
      status: 'sold',
      cardName: '会员月卡',
      cookieId: 'acc-1',
      orderId: 'ord-1',
      itemId: 'item-1',
      buyerId: 'buyer-1',
      runId: 99,
      costCents: 880,
      buyerName: '小红',
      buyerNote: '老客户',
      soldAtMs: 200_000,
    });
    expect(page.records[1]).toMatchObject({
      id: 12,
      status: 'reserved',
      runId: 0,
      costCents: 0,
      buyerName: '',
      buyerNote: '',
      soldAtMs: 150_000,
    });
  });

  test('getAllCardSaleRecords 映射全局筛选参数、省略空值并透传 AbortSignal', /* 验证全站售出台账接口契约与信号传递。 */ async () => {
    getMock.mockResolvedValue({
      data: {
        success: true,
        total: 1,
        page: 2,
        page_size: 20,
        total_pages: 3,
        data: [
          {
            id: 21,
            card_id: 8,
            card_name: '年卡',
            card_type: 'api',
            content: 'API-KEY-1',
            status: 'sold',
            cookie_id: 'acc-2',
            order_id: 'ord-88',
            item_id: 'item-9',
            buyer_id: 'buyer-8',
            run_id: 120,
            cost_cents: 5000,
            buyer_name: '买家乙',
            buyer_note: '二次复购',
            created_at: 300,
            sold_at: 350,
          },
        ],
      },
    });
    // controller 构造传给全局台账查询的取消控制器。
    const controller = new AbortController();
    // page 是全站台账分页响应。
    const page = await getAllCardSaleRecords(
      {
        cardId: 8,
        accountId: ' acc-2 ',
        status: 'sold',
        orderId: ' ord-88 ',
        buyerId: ' buyer-8 ',
        search: ' API-KEY ',
        startAt: 1000,
        endAt: 2000,
        page: 2,
        pageSize: 20,
      },
      controller.signal,
    );
    // callArgs 是契约客户端收到的完整参数。
    const callArgs = getMock.mock.calls[0][1] as GetCallArgs;
    expect(getMock.mock.calls[0][0]).toBe('/api/v1/cards/sale-records');
    expect(callArgs.params?.query).toEqual({
      card_id: 8,
      account_id: 'acc-2',
      status: 'sold',
      order_id: 'ord-88',
      buyer_id: 'buyer-8',
      search: 'API-KEY',
      start_at: 1000,
      end_at: 2000,
      page: 2,
      page_size: 20,
    });
    expect(callArgs.signal).toBe(controller.signal);
    expect(page.totalPages).toBe(3);
    expect(page.records[0]).toMatchObject({ cardId: 8, runId: 120, costCents: 5000, buyerName: '买家乙', buyerNote: '二次复购' });
  });

  test('exportAllCardSaleRecords 以 blob 读取 CSV、解析文件名且不发送分页字段', /* 验证全站 CSV 导出路径与响应头解析。 */ async () => {
    // blob 是模拟的 CSV 二进制数据。
    const blob = new Blob(['card,order\nA,1\n'], { type: 'text/csv' });
    getMock.mockResolvedValueOnce({
      data: blob,
      response: new Response(blob, {
        headers: { 'Content-Disposition': "attachment; filename*=UTF-8''%E5%85%A8%E7%AB%99%E5%8F%B0%E8%B4%A6.csv" },
      }),
    });
    // file 是解析后的导出结果。
    const file = await exportAllCardSaleRecords({
      cardId: 0,
      accountId: '  ',
      status: 'reserved',
      orderId: '',
      buyerId: '',
      search: ' 关键字 ',
    });
    // callArgs 是导出请求的契约参数。
    const callArgs = getMock.mock.calls[0][1] as GetCallArgs;
    expect(getMock.mock.calls[0][0]).toBe('/api/v1/cards/sale-records/export');
    expect(callArgs.parseAs).toBe('blob');
    expect(callArgs.params?.query).toEqual({
      card_id: undefined,
      account_id: undefined,
      status: 'reserved',
      order_id: undefined,
      buyer_id: undefined,
      search: '关键字',
      start_at: undefined,
      end_at: undefined,
    });
    expect(file.blob).toBe(blob);
    expect(file.filename).toBe('全站台账.csv');

    getMock.mockResolvedValueOnce({
      data: blob,
      response: new Response(blob),
    });
    // fallbackFile 验证缺少 Content-Disposition 时回退默认文件名。
    const fallbackFile = await exportAllCardSaleRecords({ status: '', search: '' });
    expect(fallbackFile.filename).toBe('card-sale-records.csv');
  });
});
