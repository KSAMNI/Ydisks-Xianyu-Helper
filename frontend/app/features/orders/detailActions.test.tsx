// @vitest-environment jsdom
import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { useOrderDetailActions } from './detailActions';

// mocks 为详情动作提供本地 API 替身，测试不会调用平台。
const mocks = vi.hoisted(/* 工厂创建可控制迟到响应的替身。 */ () => ({ get: vi.fn(), approve: vi.fn(), revoke: vi.fn(), gift: vi.fn() }));
vi.mock('./api', /* 保留错误文本适配，只替换四项网络动作。 */ async original => {
  // api 是原模块的纯文本归一能力。
  const api = await original<typeof import('./api')>();
  return { ...api, getOwnershipApproval: mocks.get, approveOwnership: mocks.approve, revokeOwnershipApproval: mocks.revoke, sendReviewGift: mocks.gift };
});
beforeEach(/* 每个用例从无审批和明确确认开始。 */ () => {
  vi.resetAllMocks();
  mocks.get.mockResolvedValue(null);
  mocks.approve.mockResolvedValue({ order_id: 'one', target_cookie_id: 'seller', approved_at: 'now' });
  mocks.revoke.mockResolvedValue({ success: true });
  mocks.gift.mockResolvedValue({ started: true, queued: false });
  vi.spyOn(window, 'confirm').mockReturnValue(true);
});
afterEach(/* 恢复浏览器确认框。 */ () => vi.restoreAllMocks());

/** readyHook 等待 orderId 的本地审批读取完成。 */
async function readyHook(orderId = 'one') {
  // hook 是当前订单详情动作的测试生命周期。
  const hook = renderHook(/* 按给定订单构建动作。 */ () => useOrderDetailActions(orderId));
  await waitFor(/* 确认初次读取已收束。 */ () => expect(hook.result.current.loading).toBe(false));
  return hook;
}

test('审批确认、撤销和赠品启动不声称送达', /* 验证三项人工动作成功语义。 */ async () => {
  // hook 是已完成读取的当前详情。
  const hook = await readyHook();
  await act(/* 明确授权真实卖家。 */ async () => hook.result.current.approve('seller'));
  expect(mocks.approve).toHaveBeenCalledWith('one', 'seller');
  expect(hook.result.current.approval?.target_cookie_id).toBe('seller');
  await act(/* 撤销授权。 */ async () => hook.result.current.revoke());
  expect(hook.result.current.approval).toBeNull();
  await act(/* 提交一次赠品。 */ async () => hook.result.current.gift());
  expect(hook.result.current.notice).toContain('运行已启动');
  expect(hook.result.current.notice).not.toContain('已送达');
});

test('取消确认、空目标和无审批不会提交', /* 验证人工取消的无副作用边界。 */ async () => {
  // hook 是无审批详情。
  const hook = await readyHook();
  vi.mocked(window.confirm).mockReturnValue(false);
  await act(/* 取消三项动作并验证空目标。 */ async () => { await hook.result.current.approve('seller'); await hook.result.current.approve(''); await hook.result.current.revoke(); await hook.result.current.gift(); });
  expect(mocks.approve).not.toHaveBeenCalled();
  expect(mocks.revoke).not.toHaveBeenCalled();
  expect(mocks.gift).not.toHaveBeenCalled();
});

test('读取错误关闭审批变更，赠品错误不自动重试', /* 验证失败关闭及未知结果保护。 */ async () => {
  mocks.get.mockRejectedValueOnce(new Error('读取失败'));
  // hook 保留未知审批状态。
  const hook = await readyHook();
  await act(/* 未知审批不能覆盖为新授权。 */ async () => hook.result.current.approve('seller'));
  expect(mocks.approve).not.toHaveBeenCalled();
  mocks.gift.mockRejectedValueOnce(new Error('结果未知'));
  await act(/* 失败提交只提示，不重放。 */ async () => hook.result.current.gift());
  expect(hook.result.current.notice).toBe('结果未知');
  expect(mocks.gift).toHaveBeenCalledTimes(1);
  expect(hook.result.current.busy).toBe(false);
});

test.each([{ started: false, queued: true, text: '已排队' }, { started: false, queued: false, text: '未重复启动' }])('赠品结果 $text', /* outcome 描述服务端运行准入结果。 */ async outcome => {
  mocks.gift.mockResolvedValueOnce(outcome);
  // hook 是当前详情。
  const hook = await readyHook();
  await act(/* 提交并显示准确状态。 */ async () => hook.result.current.gift());
  expect(hook.result.current.notice).toContain(outcome.text);
});

test('换单取消旧读取并忽略迟到响应', /* 验证订单切换的读取生命周期。 */ async () => {
  // resolve 提供旧订单迟到结果，不尊重取消以检验代次保护。
  let resolve!: (value: null) => void;
  mocks.get.mockImplementationOnce(/* 旧读取直到测试主动完成。 */ () => new Promise<null>(/* done 保存旧读取完成器。 */ done => { resolve = done; }));
  // hook 通过属性切换订单。
  const hook = renderHook(/* id 是当前订单标识。 */ ({ id }) => useOrderDetailActions(id), { initialProps: { id: 'one' } });
  // signal 是旧读取的取消信号。
  const signal = mocks.get.mock.calls[0][1].signal as AbortSignal;
  hook.rerender({ id: 'two' });
  await waitFor(/* 等待新读取。 */ () => expect(hook.result.current.loading).toBe(false));
  await act(/* 完成旧响应。 */ async () => resolve(null));
  expect(signal.aborted).toBe(true);
  expect(hook.result.current.notice).toBe('');
  hook.unmount();
});

test('在途人工动作防重复且换单后不更新提示', /* 验证已提交动作不会跨订单污染。 */ async () => {
  // resolve 保存旧赠品的服务端结果完成器。
  let resolve!: (value: { started: boolean; queued: boolean }) => void;
  mocks.gift.mockImplementationOnce(/* 在途动作不自动取消。 */ () => new Promise(/* done 是结果完成器。 */ done => { resolve = done; }));
  // hook 通过属性切换订单。
  const hook = renderHook(/* id 是当前详情标识。 */ ({ id }) => useOrderDetailActions(id), { initialProps: { id: 'one' } });
  await waitFor(/* 等待读取完成。 */ () => expect(hook.result.current.loading).toBe(false));
  // pending 保存旧订单已提交动作。
  let pending!: Promise<void>;
  act(/* 连续点击只能提交一次。 */ () => { pending = hook.result.current.gift(); void hook.result.current.gift(); });
  expect(mocks.gift).toHaveBeenCalledTimes(1);
  hook.rerender({ id: 'two' });
  await act(/* 旧动作完成不能更新新详情。 */ async () => { resolve({ started: true, queued: false }); await pending; });
  expect(hook.result.current.notice).toBe('');
  expect(hook.result.current.busy).toBe(false);
});

test('授权与撤销失败保留原快照', /* 验证本地写入失败不猜测成功。 */ async () => {
  mocks.get.mockResolvedValueOnce({ order_id: 'one', target_cookie_id: 'old', approved_at: 'now' });
  mocks.approve.mockRejectedValueOnce(new Error('授权失败'));
  mocks.revoke.mockRejectedValueOnce(new Error('撤销失败'));
  // hook 是已有授权的详情。
  const hook = await readyHook();
  await act(/* 新授权失败。 */ async () => hook.result.current.approve('seller'));
  expect(hook.result.current.approval?.target_cookie_id).toBe('old');
  await act(/* 撤销失败。 */ async () => hook.result.current.revoke());
  expect(hook.result.current.approval?.target_cookie_id).toBe('old');
  expect(hook.result.current.notice).toBe('撤销失败');
});
