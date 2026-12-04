// @vitest-environment jsdom
import { act,renderHook,waitFor } from '@testing-library/react';
import { beforeEach,describe,expect,test,vi } from 'vitest';
import { getManualTriggerRules,runAutomationRuleManually } from './api';
import type { ManualTriggerRule } from './models';
import { useManualRuleTrigger } from './useManualRuleTrigger';

vi.mock('./api', /* manualRuleApiMockFactory 提供手动触发 Hook 的确定性 API 替身。 */ () => ({
  getManualTriggerRules: vi.fn(),
  runAutomationRuleManually: vi.fn(),
}));

// getManualTriggerRulesMock 是规则列表请求的可控替身。
const getManualTriggerRulesMock = vi.mocked(getManualTriggerRules);
// runAutomationRuleManuallyMock 是人工触发请求的可控替身。
const runAutomationRuleManuallyMock = vi.mocked(runAutomationRuleManually);
// paidRule 是付款发货类型的人工触发规则夹具。
const paidRule: ManualTriggerRule = { id: 7, name: '付款后自动发货 - 测试商品', trigger_type: 'order_paid' };

describe('useManualRuleTrigger', /* 当前测试组覆盖手动触发对话框的加载、提交与结果提示。 */ () => {
  beforeEach(/* 当前回调重置手动触发 API 替身并提供默认成功响应。 */ () => {
    vi.clearAllMocks();
    getManualTriggerRulesMock.mockResolvedValue([paidRule]);
    runAutomationRuleManuallyMock.mockResolvedValue({ success: true, sent: 2, message: '已发送 2 条' });
  });

  test('选择规则并填写订单号后提交，成功显示已发送数量', /* 当前回调验证成功路径的结果提示与请求参数。 */ async () => {
    // hook 是当前手动触发状态的渲染结果。
    const hook = renderHook(/* triggerFactory 创建固定账号的手动触发 Hook。 */ () => useManualRuleTrigger({ open: true, accountID: 'account-1' }));
    await waitFor(/* rulesAssertion 等待当前账号规则加载完成。 */ () => expect(hook.result.current.rules).toEqual([paidRule]));
    expect(getManualTriggerRulesMock).toHaveBeenLastCalledWith('account-1', expect.objectContaining({ signal: expect.any(AbortSignal) }));

    await act(/* orderAction 只填写订单号，不发起请求。 */ () => hook.result.current.setOrderID(' order-1 '));
    await act(/* selectAction 记录选中规则，等待二次确认执行。 */ () => hook.result.current.selectRule(paidRule.id));
    expect(hook.result.current.canSubmit).toBe(true);

    await act(/* runAction 提交二次确认执行。 */ () => hook.result.current.run());
    await waitFor(/* noticeAssertion 等待成功提示写入状态。 */ () => expect(hook.result.current.notice).toBe('已发送 2 条'));
    expect(runAutomationRuleManuallyMock).toHaveBeenLastCalledWith({ ruleId: 7, orderId: 'order-1' }, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(hook.result.current.error).toBe('');
    expect(hook.result.current.running).toBe(false);
  });

  test('后端拒绝时展示统一错误说明', /* 当前回调验证失败路径把后端消息原样展示。 */ async () => {
    // hook 是当前手动触发状态的渲染结果。
    const hook = renderHook(/* triggerFactory 创建固定账号的手动触发 Hook。 */ () => useManualRuleTrigger({ open: true, accountID: 'account-1' }));
    await waitFor(/* rulesAssertion 等待当前账号规则加载完成。 */ () => expect(hook.result.current.rules).toEqual([paidRule]));

    // failure 是后端统一错误响应包装出的错误实例。
    const failure = new Error('该规则类型不支持手动触发');
    runAutomationRuleManuallyMock.mockRejectedValueOnce(failure);
    await act(/* orderAction 填写订单号。 */ () => hook.result.current.setOrderID('order-1'));
    await act(/* selectAction 记录选中规则。 */ () => hook.result.current.selectRule(paidRule.id));
    await act(/* runAction 提交二次确认执行并等待失败收口。 */ () => hook.result.current.run());
    await waitFor(/* errorAssertion 等待失败提示写入状态。 */ () => expect(hook.result.current.error).toBe('该规则类型不支持手动触发'));
    expect(hook.result.current.notice).toBe('');
    expect(hook.result.current.running).toBe(false);
  });

  test('订单号为空时禁用提交且不发起请求', /* 当前回调验证空订单号不会触达人工触发接口。 */ async () => {
    // hook 是当前手动触发状态的渲染结果。
    const hook = renderHook(/* triggerFactory 创建固定账号的手动触发 Hook。 */ () => useManualRuleTrigger({ open: true, accountID: 'account-1' }));
    await waitFor(/* rulesAssertion 等待当前账号规则加载完成。 */ () => expect(hook.result.current.rules).toEqual([paidRule]));

    await act(/* selectAction 只选择规则，订单号保持为空。 */ () => hook.result.current.selectRule(paidRule.id));
    expect(hook.result.current.canSubmit).toBe(false);

    await act(/* runAction 在禁用状态下尝试提交。 */ () => hook.result.current.run());
    expect(runAutomationRuleManuallyMock).not.toHaveBeenCalled();
    expect(hook.result.current.notice).toBe('');
    expect(hook.result.current.error).toBe('');
  });
});
