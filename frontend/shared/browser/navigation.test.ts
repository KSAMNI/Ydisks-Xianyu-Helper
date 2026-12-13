// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { buildAppRouteUrl, clearUrlSearchParams, navigateToAppRoute, readUrlSearchParam } from './navigation';

describe('shared/browser/navigation', () => {
  beforeEach(/* resetLocation 每次测试前重置浏览器地址栏。 */ () => {
    window.history.replaceState({}, '', '/app/dashboard');
  });

  it('拼装溯源跳转地址时会忽略空字符串与未定义参数', /* verifyBuildUrl 验证空值过滤与编码逻辑。 */ () => {
    expect(buildAppRouteUrl('/app/orders', { search: '  ORD-1  ', card_id: 9, empty: '   ', missing: undefined }))
      .toBe('/app/orders?search=ORD-1&card_id=9');
    expect(buildAppRouteUrl('/app/cards', {})).toBe('/app/cards');
  });

  it('执行无刷新跨页跳转后会更新地址栏并派发 popstate 事件', /* verifyNavigate 验证路由同步机制。 */ () => {
    // listener 监听浏览器 popstate 事件以验证 AppRouter 能感知路由变化。
    const listener = vi.fn();
    window.addEventListener('popstate', listener);
    navigateToAppRoute('/app/chat', { account_id: 'acc1', buyer_id: 'buyer-1' });
    window.removeEventListener('popstate', listener);

    expect(window.location.pathname).toBe('/app/chat');
    expect(readUrlSearchParam('account_id')).toBe('acc1');
    expect(readUrlSearchParam('buyer_id')).toBe('buyer-1');
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it('清理已消费的查询参数时会保留其余无关参数', /* verifyClearParams 验证部分参数清理。 */ () => {
    window.history.replaceState({}, '', '/app/rules?tab=logs&order_id=ORD-1&keep=yes');
    clearUrlSearchParams(['tab', 'order_id']);
    expect(window.location.pathname).toBe('/app/rules');
    expect(readUrlSearchParam('order_id')).toBe('');
    expect(readUrlSearchParam('keep')).toBe('yes');
  });
});
