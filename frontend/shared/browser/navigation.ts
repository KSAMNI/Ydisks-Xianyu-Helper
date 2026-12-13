/** AppTracePath 表示支持跨页面溯源深链跳转的应用内规范路径集合。 */
export type AppTracePath = '/app/chat' | '/app/orders' | '/app/cards' | '/app/rules';

/** buildAppRouteUrl 拼装带非空查询参数的应用内 URL，用于溯源跳转与测试断言。 */
export const buildAppRouteUrl = (
  // path 是目标业务页面的规范路径。
  path: AppTracePath,
  // params 是需要附加到 URL 查询串上的溯源参数字典，空值或未定义项会被自动忽略。
  params?: Record<string, string | number | undefined>,
): string => {
  // searchParams 保存过滤空值后的 URL 查询参数。
  const searchParams = new URLSearchParams();
  if (params) {
    // entries 是待序列化到查询串上的参数键值对数组。
    const entries = Object.entries(params);
    for (const [key, rawValue] /* key 是查询参数名；rawValue 是对应的原始标量值。 */ of entries) {
      if (rawValue === undefined) continue;
      // normalized 是去除首尾空白后的参数字符串。
      const normalized = String(rawValue).trim();
      if (normalized !== '') searchParams.set(key, normalized);
    }
  }
  // queryText 是编码后的查询串正文。
  const queryText = searchParams.toString();
  return queryText ? `${path}?${queryText}` : path;
};

/** navigateToAppRoute 使用 History API 执行无刷新跨页溯源跳转，并派发 popstate 同步应用路由。 */
export const navigateToAppRoute = (
  // path 是目标业务页面的规范路径。
  path: AppTracePath,
  // params 是需要传递给目标页面的溯源筛选或定位参数。
  params?: Record<string, string | number | undefined>,
): void => {
  // nextUrl 是拼接后的目标浏览器相对地址。
  const nextUrl = buildAppRouteUrl(path, params);
  window.history.pushState({}, '', nextUrl);
  window.dispatchEvent(new PopStateEvent('popstate'));
};

/** readUrlSearchParam 从当前浏览器地址读取并裁剪指定溯源查询参数，不存在时返回空串。 */
export const readUrlSearchParam = (
  // key 是待读取的 URL 查询参数名。
  key: string,
): string => {
  // params 解析当前浏览器地址中的查询串。
  const params = new URLSearchParams(window.location.search);
  return (params.get(key) ?? '').trim();
};

/** clearUrlSearchParams 在目标页面消费一次性深链参数后移除对应键，避免刷新后重复触发定位。 */
export const clearUrlSearchParams = (
  // keys 是已经消费完毕需要从地址栏清理的参数名列表。
  keys: string[],
): void => {
  // params 保存待修改的当前地址查询参数副本。
  const params = new URLSearchParams(window.location.search);
  // changed 标记本次是否有至少一个参数被实际移除。
  let changed = false;
  for (const key /* key 是当前待检查并移除的查询参数名。 */ of keys) {
    if (params.has(key)) {
      params.delete(key);
      changed = true;
    }
  }
  if (!changed) return;
  // queryText 是清理后剩余的查询串文本。
  const queryText = params.toString();
  // nextUrl 是保留原路径与剩余参数后的地址栏目标值。
  const nextUrl = queryText ? `${window.location.pathname}?${queryText}` : window.location.pathname;
  window.history.replaceState({}, '', nextUrl);
};
