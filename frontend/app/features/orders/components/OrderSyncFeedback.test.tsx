// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { OrderSyncFeedback } from './OrderSyncFeedback';
import type { OrderSyncStage } from '../orderActions';

afterEach(/* 清除每个任务面板的 DOM。 */ () => cleanup());

test.each(['starting', 'queued', 'running', 'reloading', 'background'] as OrderSyncStage[])('阶段 %s 使用不定进度而非虚假百分比', /* stage 是当前真实任务阶段。 */ stage => {
  render(<OrderSyncFeedback stage={stage} notice="后台正在工作" jobId="job-one" checking={false} onCheck={vi.fn()} />);
  // progress 是没有数值的原生不定进度控件。
  const progress = screen.getByRole('progressbar', { name: '订单后台同步进度' });
  expect(progress.hasAttribute('value')).toBe(false);
  expect(screen.getByRole('status').getAttribute('aria-busy')).toBe('true');
  expect(screen.getByText('后台正在工作')).toBeTruthy();
});

test.each(['succeeded', 'partial_failure', 'failed', 'idle'] as OrderSyncStage[])('终态 %s 不继续旋转进度', /* stage 是终态或尚无任务。 */ stage => {
  render(<OrderSyncFeedback stage={stage} notice="本次结果" jobId="" checking={false} onCheck={vi.fn()} />);
  expect(screen.queryByRole('progressbar')).toBeNull();
  if (stage === 'idle') expect(screen.queryByRole('status')).toBeNull();
  else expect(screen.getByRole('status').getAttribute('aria-busy')).toBe('false');
});

test('后台状态按钮只核对现有任务，查询中禁用', /* 验证后台查询事件及重复点击保护。 */ () => {
  // onCheck 是既有任务查询替身。
  const onCheck = vi.fn().mockResolvedValue(undefined);
  // view 拥有任务面板的重渲染生命周期。
  const view = render(<OrderSyncFeedback stage="background" notice={null} jobId="job-existing" checking={false} onCheck={onCheck} />);
  fireEvent.click(screen.getByRole('button', { name: '查看后台状态' }));
  expect(onCheck).toHaveBeenCalledTimes(1);
  view.rerender(<OrderSyncFeedback stage="background" notice={null} jobId="job-existing" checking={true} onCheck={onCheck} />);
  expect((screen.getByRole('button', { name: '查询中…' }) as HTMLButtonElement).disabled).toBe(true);
});
