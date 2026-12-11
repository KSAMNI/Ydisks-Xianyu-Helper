// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { formatLocalDate } from '../../../../dateRange';
import { getSalesStats } from '../api';
import SalesStats from './SalesStats';

vi.mock('../api', () => ({ getSalesStats: vi.fn() }));
vi.mock('recharts', /* rechartsFactory 用空组件替换图表，避免 jsdom 无法测量尺寸。 */ () => {
  // Empty 是渲染空内容的图表替身组件。
  const Empty = /* emptyComponent 不渲染任何内容。 */ () => null;
  return {
    Area: Empty, AreaChart: Empty, CartesianGrid: Empty, Tooltip: Empty, XAxis: Empty, YAxis: Empty,
    ResponsiveContainer: /* containerComponent 直接渲染子节点。 */ (props: { /** children 是图表子节点。 */ children: React.ReactNode }) => React.createElement('div', null, props.children),
  };
});

// statsMock 是销售统计请求的可控测试替身。
const statsMock = vi.mocked(getSalesStats);
// sampleStats 是服务端返回形状的销售统计样例数据。
const sampleStats = { salesAmount: 10, salesOrders: 1, receivedAmount: 5, receivedOrders: 1, refundedAmount: 0, refundedOrders: 0, daily: [] };

// flush 等待已解决的请求刷新页面状态。
const flush = async (): Promise<void> => { await act(/* flushAction 刷新异步状态。 */ async () => {}); };

describe('SalesStats 自定义日期', /* 当前测试组验证草稿、校验与应用的页面行为。 */ () => {
  beforeEach(/* 重置请求替身。 */ () => { vi.clearAllMocks(); statsMock.mockResolvedValue(sampleStats); });
  afterEach(/* 卸载页面。 */ () => cleanup());

  test('日期填反只提示错误，保留数据与输入框且不请求，修正后可应用', /* 当前回调覆盖倒置日期的页内修正。 */ async () => {
    render(<SalesStats />);
    await flush();
    expect(statsMock).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByText('自定义'));
    // dates 是起止日期输入框。
    const dates = document.querySelectorAll('input[type="date"]');
    fireEvent.change(dates[0], { target: { value: '2026-10-11' } });
    fireEvent.change(dates[1], { target: { value: '2026-10-10' } });
    expect(statsMock).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByText('应用'));
    await flush();
    expect(screen.getByRole('alert').textContent).toContain('开始日期不能晚于结束日期');
    expect(statsMock).toHaveBeenCalledTimes(1);
    expect(document.querySelectorAll('input[type="date"]').length).toBe(2);
    fireEvent.change(dates[0], { target: { value: '2026-10-09' } });
    fireEvent.click(screen.getByText('应用'));
    await flush();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(statsMock).toHaveBeenCalledTimes(2);
    expect(statsMock.mock.calls[1][0]).toEqual({ start_date: '2026-10-09', end_date: '2026-10-10' });
  });

  test('日期未填齐点击应用提示缺失且不请求', /* 当前回调验证不会静默回退 7 天。 */ async () => {
    render(<SalesStats />);
    await flush();
    fireEvent.click(screen.getByText('自定义'));
    fireEvent.change(document.querySelectorAll('input[type="date"]')[0], { target: { value: '2026-10-09' } });
    // 新默认结束日期为今天；明确清空后仍保留原缺失日期断言。
    fireEvent.change(document.querySelectorAll('input[type="date"]')[1], { target: { value: '' } });
    fireEvent.click(screen.getByText('应用'));
    expect(screen.getByRole('alert').textContent).toContain('请选择开始日期和结束日期');
    expect(statsMock).toHaveBeenCalledTimes(1);
  });

  test('对同一自定义范围再次点击应用会重新请求', /* 当前回调验证范围未变时“应用”仍等价于刷新。 */ async () => {
    render(<SalesStats />);
    await flush();
    fireEvent.click(screen.getByText('自定义'));
    // dates 是起止日期输入框。
    const dates = document.querySelectorAll('input[type="date"]');
    fireEvent.change(dates[0], { target: { value: '2026-10-09' } });
    fireEvent.change(dates[1], { target: { value: '2026-10-10' } });
    fireEvent.click(screen.getByText('应用'));
    await flush();
    expect(statsMock).toHaveBeenCalledTimes(2);
    fireEvent.click(screen.getByText('应用'));
    await flush();
    expect(statsMock).toHaveBeenCalledTimes(3);
    expect(statsMock.mock.calls[2][0]).toEqual({ start_date: '2026-10-09', end_date: '2026-10-10' });
  });

  test('全部请求空日期，自定义结束日期默认今天且保留已填草稿', /* 验证全部范围不附带日期过滤与自定义草稿的生命周期。 */ async () => {
    render(<SalesStats />); await flush();
    fireEvent.click(screen.getByText('全部')); await flush();
    expect(statsMock.mock.calls[1][0]).toEqual({ start_date: '', end_date: '' });
    fireEvent.click(screen.getByText('自定义'));
    // dates 保存当前自定义起止输入；today 是浏览器本地今天。
    const dates = document.querySelectorAll<HTMLInputElement>('input[type="date"]');
    // today 保存浏览器本地今天，用于精确校验结束日期默认值。
    const today = new Date();
    expect(dates[1].value).toBe(`${today.getFullYear()}-${String(today.getMonth()+1).padStart(2,'0')}-${String(today.getDate()).padStart(2,'0')}`);
    fireEvent.change(dates[1], { target: { value: '2026-10-10' } });
    fireEvent.click(screen.getByText('全部')); fireEvent.click(screen.getByText('自定义'));
    expect(document.querySelectorAll<HTMLInputElement>('input[type="date"]')[1].value).toBe('2026-10-10');
  });

  test('本周与本月按钮按本地周一和月初发起请求', /* 当前用例验证新增快捷按钮切换后的请求日期。 */ async () => {
    render(<SalesStats />);
    await flush();
    expect(statsMock).toHaveBeenCalledTimes(1);
    // requestNow 是本周期望日期的计算基准，取自与页面相同的真实本地时间。
    const requestNow = new Date();
    // expectedWeekStart 是按本地日历独立推算的本周周一，不复用被测 helper。
    const expectedWeekStart = new Date(requestNow.getFullYear(), requestNow.getMonth(), requestNow.getDate(), 12);
    expectedWeekStart.setDate(expectedWeekStart.getDate() - ((expectedWeekStart.getDay() + 6) % 7));
    // expectedMonthStart 是本月 1 日的本地日期，用于校验本月范围起点。
    const expectedMonthStart = new Date(requestNow.getFullYear(), requestNow.getMonth(), 1, 12);

    fireEvent.click(screen.getByText('本周'));
    await flush();
    expect(statsMock.mock.calls[1][0]).toEqual({ start_date: formatLocalDate(expectedWeekStart), end_date: formatLocalDate(requestNow) });

    fireEvent.click(screen.getByText('本月'));
    await flush();
    expect(statsMock.mock.calls[2][0]).toEqual({ start_date: formatLocalDate(expectedMonthStart), end_date: formatLocalDate(requestNow) });
  } /* 测试回调断言本周与本月按钮发出本地自然周/月区间请求。 */);
});
