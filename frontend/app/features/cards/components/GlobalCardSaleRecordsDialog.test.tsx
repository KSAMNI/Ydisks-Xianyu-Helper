// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { downloadBlob } from '../../../../shared/browser/download';
import { navigateToAppRoute } from '../../../../shared/browser/navigation';
import { exportAllCardSaleRecords, getAllCardSaleRecords } from '../api';
import type { Card, CardSalePage } from '../models';
import { GlobalCardSaleRecordsDialog } from './GlobalCardSaleRecordsDialog';

vi.mock('../api', /* globalDialogApiMockFactory 提供全局台账弹窗所需的确定性 API 替身。 */ () => ({
  getAllCardSaleRecords: vi.fn(),
  exportAllCardSaleRecords: vi.fn(),
}));
vi.mock('../../../../shared/browser/download', /* downloadMockFactory 屏蔽测试中的浏览器下载。 */ () => ({
  downloadBlob: vi.fn(),
}));
vi.mock('../../../../shared/browser/navigation', /* navMockFactory 记录台账行触发的无刷新跨页跳转。 */ () => ({
  navigateToAppRoute: vi.fn(),
}));

// listMock 是全站售出台账查询替身。
const listMock = vi.mocked(getAllCardSaleRecords);
// exportMock 是全站台账 CSV 导出替身。
const exportMock = vi.mocked(exportAllCardSaleRecords);
// downloadMock 记录浏览器附件下载调用。
const downloadMock = vi.mocked(downloadBlob);
// navigateMock 记录无刷新跨页导航参数。
const navigateMock = vi.mocked(navigateToAppRoute);

// cardsFixture 是供全局台账卡密组下拉筛选使用的测试卡密组列表。
const cardsFixture: Card[] = [
  { id: 5, name: 'VIP月卡', type: 'data', enabled: true },
  { id: 8, name: 'API直充', type: 'api', enabled: true },
];

// pageFixture 构造包含成本、买家信息、备注和运行编号的全站台账测试分页。
const pageFixture: CardSalePage = {
  records: [
    {
      id: 101,
      cardId: 5,
      content: 'SECRET-KEY-999',
      status: 'sold',
      cardName: 'VIP月卡',
      cookieId: 'acc-alpha',
      orderId: 'ORD-5566',
      itemId: 'item-1',
      buyerId: 'buyer-88',
      runId: 77,
      costCents: 1990,
      buyerName: '李四',
      buyerNote: '大客户',
      soldAtMs: 1_700_000_000_000,
    },
  ],
  total: 2,
  totalPages: 2,
};

describe('GlobalCardSaleRecordsDialog', /* 验证全局卡密溯源台账弹窗的检索、筛选、导出、跳转与关闭清空。 */ () => {
  beforeEach(/* 每个用例前重置替身。 */ () => {
    vi.clearAllMocks();
    listMock.mockResolvedValue(pageFixture);
    exportMock.mockResolvedValue({ blob: new Blob(['csv']), filename: 'global-sales.csv' });
  });

  afterEach(/* 每个用例后卸载 DOM。 */ () => cleanup());

  test('展示全站台账列并支持搜索、筛选、重置、翻页与导出 CSV', /* 验证核心检索与导出交互。 */ async () => {
    render(<GlobalCardSaleRecordsDialog cards={cardsFixture} onClose={vi.fn()} />);
    await waitFor(/* 等待首次台账加载完成。 */ () => expect(screen.getByText('SECRET-KEY-999')).toBeTruthy());
    expect(screen.getByText('¥19.90')).toBeTruthy();
    expect(screen.getByText('李四')).toBeTruthy();
    expect(screen.getByText('大客户')).toBeTruthy();
    expect(screen.getByText('buyer-88')).toBeTruthy();
    expect(screen.getByText('1 / 2')).toBeTruthy();

    fireEvent.change(screen.getByLabelText('全局搜索卡密台账'), { target: { value: ' SECRET ' } });
    fireEvent.submit(screen.getByLabelText('全局搜索卡密台账').closest('form') as HTMLFormElement);
    await waitFor(/* 等待搜索请求携带裁剪后的搜索词。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({ search: 'SECRET', page: 1 }));

    fireEvent.change(screen.getByLabelText('全局状态筛选'), { target: { value: 'sold' } });
    await waitFor(/* 等待状态筛选请求。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({ status: 'sold', page: 1 }));

    fireEvent.change(screen.getByLabelText('按卡密组筛选'), { target: { value: '8' } });
    await waitFor(/* 等待卡密组筛选请求。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({ cardId: 8, page: 1 }));

    fireEvent.click(screen.getByRole('button', { name: '导出 CSV' }));
    await waitFor(/* 等待导出下载触发。 */ () => expect(downloadMock).toHaveBeenCalledTimes(1));
    expect(exportMock.mock.calls[0][0]).toMatchObject({ search: 'SECRET', status: 'sold', cardId: 8 });
    expect(downloadMock.mock.calls[0][1]).toBe('global-sales.csv');

    fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    await waitFor(/* 等待翻到第 2 页。 */ () => expect(listMock.mock.calls.at(-1)?.[0].page).toBe(2));

    fireEvent.click(screen.getByRole('button', { name: '重置' }));
    await waitFor(/* 等待筛选条件清空。 */ () => expect(listMock.mock.calls.at(-1)?.[0]).toMatchObject({ search: '', status: '', cardId: undefined, page: 1 }));
  });

  test('表格行支持无刷新跳转到订单、买家聊天和自动化日志，卸载后不残留明文', /* 验证三向跳转与关闭安全边界。 */ async () => {
    // onClose 记录关闭回调调用。
    const onClose = vi.fn();
    // unmount 用于验证弹窗卸载后明文从 DOM 清空。
    const { unmount } = render(<GlobalCardSaleRecordsDialog cards={cardsFixture} onClose={onClose} />);
    await waitFor(/* 等待台账加载。 */ () => expect(screen.getByText('SECRET-KEY-999')).toBeTruthy());

    fireEvent.click(screen.getByRole('button', { name: 'ORD-5566' }));
    expect(navigateMock).toHaveBeenLastCalledWith('/app/orders', { order_id: 'ORD-5566', search: 'ORD-5566' });

    fireEvent.click(screen.getByRole('button', { name: '李四' }));
    expect(navigateMock).toHaveBeenLastCalledWith('/app/chat', { account_id: 'acc-alpha', buyer_id: 'buyer-88' });

    fireEvent.click(screen.getByRole('button', { name: '#77' }));
    expect(navigateMock).toHaveBeenLastCalledWith('/app/rules', { tab: 'logs', order_id: 'ORD-5566', run_id: 77 });
    expect(onClose).toHaveBeenCalledTimes(3);

    unmount();
    expect(screen.queryByText('SECRET-KEY-999')).toBeNull();
  });

  test('加载失败展示重试且导出失败展示错误提示', /* 验证失败分支展示。 */ async () => {
    listMock.mockRejectedValueOnce(new Error('查询超时')).mockResolvedValueOnce({ records: [], total: 0, totalPages: 1 });
    exportMock.mockRejectedValueOnce(new Error('导出失败原因'));
    render(<GlobalCardSaleRecordsDialog onClose={vi.fn()} />);
    await waitFor(/* 等待查询错误展示。 */ () => expect(screen.getByRole('alert').textContent).toContain('查询超时'));

    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    await waitFor(/* 等待空态展示。 */ () => expect(screen.getByText(/暂无匹配的售出记录/)).toBeTruthy());

    fireEvent.click(screen.getByRole('button', { name: '导出 CSV' }));
    await waitFor(/* 等待导出错误提示。 */ () => expect(screen.getByRole('alert').textContent).toContain('导出失败原因'));
  });
});
