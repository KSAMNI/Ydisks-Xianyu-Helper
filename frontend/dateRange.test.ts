import { describe,expect,test } from 'vitest';
import { getDateRange,getPreviousDateRange,validateCustomDateRange } from './dateRange';

// midWeekNow 是 2026-07-10（周五，本地 12:00），用于固定“今天”为周中某天的基线。
const midWeekNow = new Date('2026-07-10T12:00:00');

describe('date ranges', () => {
  // now 是多数用例共用的固定基准时间，取本地 12:00 避开夏令时切换的影响。
  const now = midWeekNow;

  test.each([
    ['3days', '2026-07-08'],
    ['7days', '2026-07-04'],
    ['30days', '2026-06-11'],
  ] as const)('%s includes exactly the requested number of days', (range, startDate) => {
    // range 是被测的滚动天数范围键，startDate 是该范围应得的本地起始日期。
    expect(getDateRange(range, now)).toEqual({ startDate, endDate: '2026-07-10' });
  } /* 参数化测试回调断言滚动天数范围的起始日期正确。 */);

  test('本周从本地周一开始，到本地今天结束', /* 当前用例验证周中某天（周五）的本周区间。 */ () => {
    expect(getDateRange('week', now)).toEqual({ startDate: '2026-07-06', endDate: '2026-07-10' });
  } /* 测试回调断言周五的本周起点是本周一。 */);

  test('周日仍归入以周一为周首的本周', /* 当前用例验证周市习惯下周日不会被算作下一周起点。 */ () => {
    // sundayNow 是 2026-07-12，即本周周日。
    const sundayNow = new Date('2026-07-12T12:00:00');
    expect(getDateRange('week', sundayNow)).toEqual({ startDate: '2026-07-06', endDate: '2026-07-12' });
  } /* 测试回调断言周日所在周的起点仍是周一。 */);

  test('周一当天的本周区间为单日', /* 当前用例验证周一不会回溯到上周。 */ () => {
    // mondayNow 是 2026-07-06，即本周周一。
    const mondayNow = new Date('2026-07-06T12:00:00');
    expect(getDateRange('week', mondayNow)).toEqual({ startDate: '2026-07-06', endDate: '2026-07-06' });
  } /* 测试回调断言周一的本周首尾同日。 */);

  test('本周区间可以跨月', /* 当前用例验证月初落在周中时起点回到上月。 */ () => {
    // crossMonthNow 是 2026-08-01（周六），其本周周一落在 2026-07-27。
    const crossMonthNow = new Date('2026-08-01T12:00:00');
    expect(getDateRange('week', crossMonthNow)).toEqual({ startDate: '2026-07-27', endDate: '2026-08-01' });
  } /* 测试回调断言跨月的本周起点落在上月。 */);

  test('本周区间可以跨年', /* 当前用例验证元旦落在周中时起点回到上一年。 */ () => {
    // crossYearNow 是 2026-01-01（周四），其本周周一落在 2025-12-29。
    const crossYearNow = new Date('2026-01-01T12:00:00');
    expect(getDateRange('week', crossYearNow)).toEqual({ startDate: '2025-12-29', endDate: '2026-01-01' });
  } /* 测试回调断言跨年的本周起点落在上一年。 */);

  test('本月从本地月初开始，到本地今天结束', /* 当前用例验证月中的本月区间。 */ () => {
    expect(getDateRange('month', now)).toEqual({ startDate: '2026-07-01', endDate: '2026-07-10' });
  } /* 测试回调断言本月起点是当月 1 日。 */);

  test('闰年 2 月的本周与本月都包含 2 月 29 日', /* 当前用例验证闰日日期的周边计算不被 28 天假设截断。 */ () => {
    // leapDayNow 是 2028-02-29（周二），闰年 2 月的最后一天。
    const leapDayNow = new Date('2028-02-29T12:00:00');
    expect(getDateRange('week', leapDayNow)).toEqual({ startDate: '2028-02-28', endDate: '2028-02-29' });
    expect(getDateRange('month', leapDayNow)).toEqual({ startDate: '2028-02-01', endDate: '2028-02-29' });
  } /* 测试回调断言闰年 2 月的周跨月起点与月初起点。 */);

  test('上一周期与当前周期等长且不重叠', /* 当前用例验证趋势比较使用的上一周期边界。 */ () => {
    // current 是 7 天范围的当前周期。
    const current = getDateRange('7days', now);
    expect(getPreviousDateRange(current)).toEqual({ startDate: '2026-06-27', endDate: '2026-07-03' });
    // currentWeek 是本周区间，其上一周期按相同天数向前平移。
    const currentWeek = getDateRange('week', now);
    expect(getPreviousDateRange(currentWeek)).toEqual({ startDate: '2026-07-01', endDate: '2026-07-05' });
  } /* 测试回调断言上一周期等长且不与当前周期重叠。 */);

  test('works across year boundaries', /* 当前用例保留滚动天数范围跨年计算。 */ () => {
    expect(getDateRange('3days', new Date('2026-01-01T12:00:00'))).toEqual({
      startDate: '2025-12-30',
      endDate: '2026-01-01',
    });
  } /* 测试回调断言跨年日期计算保持日历正确性。 */);

  test('rejects reversed custom dates', /* 当前用例验证自定义范围倒置时抛出可展示错误。 */ () => {
    expect(/* 调用被测日期转换以验证倒置范围错误。 */ () => getDateRange('custom', now, '2026-07-11', '2026-07-10')).toThrow('开始日期不能晚于结束日期');
  } /* 测试回调断言反向自定义日期被拒绝。 */);

  test('支持自定义日期和昨天范围', /* 当前用例验证自定义、昨天和今天的边界。 */ () => {
    expect(getDateRange('custom', now, '2026-07-01', '2026-07-05')).toEqual({ startDate: '2026-07-01', endDate: '2026-07-05' });
    expect(getDateRange('yesterday', now)).toEqual({ startDate: '2026-07-09', endDate: '2026-07-09' });
    expect(getDateRange('today', now)).toEqual({ startDate: '2026-07-10', endDate: '2026-07-10' });
  } /* 测试回调断言自定义、昨天与今天范围的边界。 */);

  test('自定义日期校验区分缺失、倒置与合法', /* 当前用例验证自定义日期校验的三类结果。 */ () => {
    expect(validateCustomDateRange('', '2026-07-10')).toBe('请选择开始日期和结束日期');
    expect(validateCustomDateRange('2026-07-10', '')).toBe('请选择开始日期和结束日期');
    expect(validateCustomDateRange('2026-07-11', '2026-07-10')).toBe('开始日期不能晚于结束日期');
    expect(validateCustomDateRange('2026-07-10', '2026-07-10')).toBe('');
  } /* 测试回调断言自定义日期校验的三类结果。 */);
} /* 测试套件回调汇总日期范围计算契约。 */);
