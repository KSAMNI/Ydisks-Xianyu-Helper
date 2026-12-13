// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { navigateToAppRoute } from '../../../../shared/browser/navigation';
import { getAuditOrderDeliveredCards, getAutomationAuditEvents } from '../api';
import type { AutomationAuditPage } from '../auditModels';
import type { AutomationAuditPanelProps } from '../types';
import AuditRunDrawer from './AuditRunDrawer';
import AutomationAuditPanel from './AutomationAuditPanel';

// rulesDeepLinkMocks 保存规则页面深链测试使用的 Hook 替身。
const rulesDeepLinkMocks = vi.hoisted(/* rulesDeepLinkMockFactory 创建规则页最小数据与动作替身。 */ () => ({
  refresh: vi.fn().mockResolvedValue(undefined),
}));

vi.mock('../../../../shared/browser/navigation', /* navMockFactory 保留 URL 读取与清理实现，仅拦截跳转动作。 */ async (/* importOriginal 用于加载原始 navigation 模块。 */ importOriginal) => {
  // actual 是原始 navigation 模块。
  const actual = await importOriginal<typeof import('../../../../shared/browser/navigation')>();
  return {
    ...actual,
    navigateToAppRoute: vi.fn(),
  };
});

vi.mock('../api', /* rulesAuditApiMockFactory 提供规则日志与卡密查看 API 替身。 */ () => ({
  getAutomationAuditEvents: vi.fn(),
  getAuditOrderDeliveredCards: vi.fn(),
}));

vi.mock('./DefaultReplyEditor', /* defaultReplyEditorMockFactory 隔离无关默认回复弹窗对完整 ruleActions 字段的依赖。 */ () => ({
  default: /* DefaultReplyEditorMock 在规则日志深链测试中不渲染默认回复弹窗。 */ () => null,
}));

vi.mock('../hooks', /* rulesHooksMockFactory 提供 Rules 页面深链测试的最小数据替身。 */ () => ({
  useRulesData: /* useRulesDataMock 返回空规则数据集。 */ () => ({
    automationRules: [],
    automationIssues: { runs: [], pending_tasks: [] },
    replyRules: [],
    defaultReplies: {},
    accounts: [{ id: 'acc-1', enabled: true, auto_confirm: false, nickname: '一号店' }],
    cards: [],
    items: [],
    deliveryTemplates: [],
    loading: false,
    setLoading: vi.fn(),
    automationTotal: 0,
    automationTotalPages: 1,
    automationTriggerCounts: {},
    setAutomationRules: vi.fn(),
    setCards: vi.fn(),
    setItems: vi.fn(),
    loadReferenceData: vi.fn().mockResolvedValue(undefined),
    loadAutomationRules: vi.fn().mockResolvedValue(undefined),
    loadReplyRules: vi.fn().mockResolvedValue(undefined),
    loadDefaultReplies: vi.fn().mockResolvedValue(undefined),
    refresh: rulesDeepLinkMocks.refresh,
  }),
}));

vi.mock('../ruleActions', /* ruleActionsMockFactory 提供 Rules 页面最小动作替身。 */ () => ({
  useRuleActions: /* useRuleActionsMock 返回关闭态弹窗与空操作句柄。 */ () => ({
    showAutomationModal: false,
    setShowAutomationModal: vi.fn(),
    showReplyModal: false,
    setShowReplyModal: vi.fn(),
    editingAutomationRule: null,
    setEditingAutomationRule: vi.fn(),
    editingReplyRule: null,
    setEditingReplyRule: vi.fn(),
    selectedRuleItem: undefined,
    isMultiSpecRule: false,
    currentTrigger: 'order_paid',
    currentMeta: { label: '', shortLabel: '', description: '', flow: [], accent: 'blue' },
    reviewConfig: {},
    displayVariants: [],
    openAutomationRule: vi.fn(),
    openNewAutomationRule: vi.fn(),
    handleTriggerChange: vi.fn(),
    handleAutomationItemChange: vi.fn(),
    updateVariant: vi.fn(),
    updateAdjustPriceTarget: vi.fn(),
    updateAdjustPriceNotifyText: vi.fn(),
    appendDeliveryContent: vi.fn(),
    handleSaveAutomationRule: vi.fn(),
    handleDeleteAutomation: vi.fn(),
    handleToggleAutomation: vi.fn(),
    handleResolveRunIssue: vi.fn(),
    handleResolveDeferredIssue: vi.fn(),
    issueActionPending: false,
    handleAddReplyRule: vi.fn(),
    handleSaveReplyRule: vi.fn(),
    handleDeleteReply: vi.fn(),
    toast: null,
    openDefaultReplyModal: vi.fn(),
    loadItemDefaultReplies: vi.fn().mockResolvedValue(undefined),
    showDefaultModal: false,
    defaultReplyLoading: false,
    defaultReplyMutation: { submitting: false },
    defaultForm: { cookie_id: '', enabled: false, reply_content: '', reply_once: false, reply_image_url: '' },
  }),
}));

import Rules from '../pages/Rules';

// eventsMock 是自动化审计日志查询替身。
const eventsMock = vi.mocked(getAutomationAuditEvents);
// deliveredCardsMock 是时间线内按需读取卡密替身。
const deliveredCardsMock = vi.mocked(getAuditOrderDeliveredCards);
// navigateMock 记录无刷新跨页导航参数。
const navigateMock = vi.mocked(navigateToAppRoute);

// auditPageOf 构造一页包含单条自动化审计事件的测试响应。
const auditPageOf = (
  // orderId 是事件关联订单号。
  orderId: string,
  // runId 是事件关联运行标识。
  runId: number,
): AutomationAuditPage => ({
  events: [
    {
      id: 10,
      cookieId: 'acc-1',
      orderId,
      itemId: 'item-1',
      ruleId: 2,
      runId,
      triggerType: 'order_paid',
      source: 'ws',
      eventType: 'action_finished',
      status: 'success',
      actionType: 'send_card',
      summary: '已自动发货',
      reason: '',
      createdAtMs: 1_700_000_000_000,
    },
  ],
  total: 1,
  totalPages: 1,
});

describe('Rules 与 AutomationAuditPanel 深链及 AuditRunDrawer 跳转', /* 验证规则页日志深链消费与运行抽屉跳转订单详情。 */ () => {
  beforeEach(/* 重置替身和浏览器地址。 */ () => {
    vi.clearAllMocks();
    window.history.replaceState({}, '', '/app/rules');
    eventsMock.mockResolvedValue(auditPageOf('ORD-77', 88));
    deliveredCardsMock.mockResolvedValue([]);
  });

  afterEach(/* 卸载渲染树。 */ () => cleanup());

  test('Rules 挂载与 popstate 消费 tab=logs、order_id、run_id 并自动切页签和清理地址栏', /* 验证 Rules 与注入的 AuditPanel 协同完成深链定位。 */ async () => {
    window.history.replaceState({}, '', '/app/rules?tab=logs&order_id=ORD-77&run_id=88&keep=yes');
    // AuditPanelWrapper 包装真实 AutomationAuditPanel，便于测试直接同步渲染。
    const AuditPanelWrapper: React.FC<AutomationAuditPanelProps> = (
      // props 是 Rules 页面传给日志面板的全部属性。
      props,
    ) => <AutomationAuditPanel {...props} />;

    render(<Rules auditPanel={AuditPanelWrapper} />);

    // 应自动切到日志页签、预填订单号并打开运行时间线 #88 抽屉，同时清理已消费参数。
    await waitFor(/* 等待时间线抽屉标题展示。 */ () => expect(screen.getByText('运行时间线 #88')).toBeTruthy());
    expect((screen.getByLabelText('订单号搜索') as HTMLInputElement).value).toBe('ORD-77');
    expect(eventsMock).toHaveBeenCalledWith(expect.objectContaining({ search: 'ORD-77', cookieId: '' }), expect.any(Object));
    expect(window.location.search).toBe('?keep=yes');

    // 点击抽屉头部“查看订单详情”应无刷新跳转到订单中心。
    fireEvent.click(screen.getByRole('button', { name: '查看订单详情' }));
    expect(navigateMock).toHaveBeenCalledWith('/app/orders', { order_id: 'ORD-77', search: 'ORD-77' });

    // 通过 popstate 派发新一轮深链，验证已停留规则页时再次响应。
    eventsMock.mockResolvedValue(auditPageOf('ORD-99', 105));
    act(/* 模拟浏览器历史变更携带新订单与运行参数。 */ () => {
      window.history.pushState({}, '', '/app/rules?tab=logs&order_id=ORD-99&run_id=105');
      window.dispatchEvent(new PopStateEvent('popstate'));
    });
    await waitFor(/* 等待新的运行时间线抽屉打开。 */ () => expect(screen.getByText('运行时间线 #105')).toBeTruthy());
    expect((screen.getByLabelText('订单号搜索') as HTMLInputElement).value).toBe('ORD-99');
    expect(window.location.search).toBe('');
  });

  test('AuditRunDrawer 在外部 orderId 缺省时回退使用时间线事件订单号并可跳转订单详情', /* 验证抽屉头部查看订单详情兜底逻辑。 */ async () => {
    eventsMock.mockResolvedValueOnce(auditPageOf('ORD-FROM-TIMELINE', 51));
    // onClose 记录点击查看订单详情前关闭抽屉回调。
    const onClose = vi.fn();
    render(<AuditRunDrawer runId={51} orderId="" onClose={onClose} />);
    await waitFor(/* 等待时间线加载并展示查看订单详情按钮。 */ () => expect(screen.getByRole('button', { name: '查看订单详情' })).toBeTruthy());
    fireEvent.click(screen.getByRole('button', { name: '查看订单详情' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(navigateMock).toHaveBeenCalledWith('/app/orders', { order_id: 'ORD-FROM-TIMELINE', search: 'ORD-FROM-TIMELINE' });
  });
});
