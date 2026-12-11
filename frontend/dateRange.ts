/** TimeRange 是各页面时间范围选择器共用的快捷范围键：week 表示本地自然周（周一）至今天，month 表示本地月初至今天。 */
export type TimeRange = 'today' | 'yesterday' | 'week' | 'month' | '3days' | '7days' | '30days' | 'custom';

/** DateRange 是按浏览器本地时区生成的闭区间日期，两端均为 YYYY-MM-DD，直接作为列表与统计接口的查询参数。 */
export type DateRange = {
    /** startDate 是区间首日（含当日），本地时区，格式 YYYY-MM-DD。 */
    startDate: string;
    /** endDate 是区间末日（含当日），本地时区，格式 YYYY-MM-DD。 */
    endDate: string;
};

/** formatLocalDate 把 Date 转换为本地时区的 YYYY-MM-DD 文本；刻意不使用 toISOString，避免 UTC 偏移把本地日期前后挪一天。 */
export const formatLocalDate = (date: Date): string => {
  // year 是本地四位年份，作为日期文本的第一段。
  const year = date.getFullYear();
  // month 是本地月份（1-12）补足两位后的文本，接口约定必须两位。
  const month = String(date.getMonth() + 1).padStart(2, '0');
  // day 是本地日（1-31）补足两位后的文本，接口约定必须两位。
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
};

/** addDays 返回按本地日历平移 days 天（可为负）后的新日期；统一固定为 12:00，避免夏令时切换日的 23/25 小时导致偏移一天。 */
const addDays = (date: Date, days: number): Date => {
  // next 是平移基准的日期副本，避免调用方传入的 Date 被就地修改。
  const next = new Date(date);
  next.setHours(12, 0, 0, 0);
  next.setDate(next.getDate() + days);
  return next;
};

/** startOfLocalWeek 返回 now 所在自然周的本地周一（12:00）；按中国习惯以周一为周首，故周日的 getDay()=0 归入前 6 天。 */
const startOfLocalWeek = (now: Date): Date => {
  // monday 是移到本周周一后的日期副本，保留在本地时区并固定 12:00。
  const monday = new Date(now);
  monday.setHours(12, 0, 0, 0);
  // daysSinceMonday 是当前星期距本周一的天数：周一为 0，周日为 6。
  const daysSinceMonday = (monday.getDay() + 6) % 7;
  monday.setDate(monday.getDate() - daysSinceMonday);
  return monday;
};

/** startOfLocalMonth 返回 now 所在月份的本地 1 日（12:00）；只读取本地年月，跨年时年份随月份自然回退。 */
const startOfLocalMonth = (now: Date): Date => {
  // monthStart 是本地月初日期，月份取自 now 的本地月份，避免 UTC 偏移把月初算到上月。
  const monthStart = new Date(now.getFullYear(), now.getMonth(), 1, 12, 0, 0, 0);
  return monthStart;
};

/** rangeEndingAt 生成以 end 为末日、长度为 days 个自然日的闭区间日期范围。 */
const rangeEndingAt = (end: Date, days: number): DateRange => ({
  startDate: formatLocalDate(addDays(end, -(days - 1))),
  endDate: formatLocalDate(end),
});

/**
 * getDateRange 把范围键解析为接口可用的本地日期区间。
 * 参数 range 是快捷范围键；now 是计算基准时间（默认当前时间，测试可注入）；customStartDate 与 customEndDate 仅在 range 为 custom 时生效。
 * 返回闭区间起止日期；custom 起止倒置时抛出中文错误，供页面直接展示。
 */
export const getDateRange = (
  range: TimeRange,
  now = new Date(),
  customStartDate = '',
  customEndDate = '',
): DateRange => {
  if (range === 'custom' && customStartDate && customEndDate) {
    if (customStartDate > customEndDate) {
      throw new Error('开始日期不能晚于结束日期');
    }
    return { startDate: customStartDate, endDate: customEndDate };
  }
  if (range === 'week') {
    // 本周从本地周一算到今天，周一当天即为单日区间。
    return { startDate: formatLocalDate(startOfLocalWeek(now)), endDate: formatLocalDate(now) };
  }
  if (range === 'month') {
    // 本月从本地月初算到今天，月初当天即为单日区间。
    return { startDate: formatLocalDate(startOfLocalMonth(now)), endDate: formatLocalDate(now) };
  }
  if (range === 'yesterday') {
    return rangeEndingAt(addDays(now, -1), 1);
  }
  // days 是向前滚动的自然日数量：today 为 1 天，3days/30days 按字面，其余（含 custom 缺日期时的兜底）按 7 天。
  const days = range === '3days' ? 3 : range === '30days' ? 30 : range === 'today' ? 1 : 7;
  return rangeEndingAt(now, days);
};

/** validateCustomDateRange 校验用户填写的自定义起止日期；合法返回空字符串，否则返回可直接展示的错误文案。 */
export const validateCustomDateRange = (startDate: string, endDate: string): string => {
  if (!startDate || !endDate) return '请选择开始日期和结束日期';
  if (startDate > endDate) return '开始日期不能晚于结束日期';
  return '';
};

/**
 * getPreviousDateRange 返回与 current 等长且紧邻其前的上一周期区间，供仪表盘比较趋势。
 * 参数 current 是当前生效的闭区间；返回上一周期闭区间。本周/本月同样按“相同天数”向前平移，而不是上一自然周或上月。
 */
export const getPreviousDateRange = (current: DateRange): DateRange => {
  // start 是当前区间首日的本地 12:00 日期，用于计算天数与上一周期末日。
  const start = new Date(`${current.startDate}T12:00:00`);
  // end 是当前区间末日的本地 12:00 日期。
  const end = new Date(`${current.endDate}T12:00:00`);
  // dayCount 是当前区间包含的自然日数量（闭区间，末日本身计一天）。
  const dayCount = Math.round((end.getTime() - start.getTime()) / 86_400_000) + 1;
  // previousEnd 是上一周期的末日，即当前区间首日的前一天。
  const previousEnd = addDays(start, -1);
  return rangeEndingAt(previousEnd, dayCount);
};
