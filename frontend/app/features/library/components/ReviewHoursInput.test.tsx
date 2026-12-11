// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { ReviewHoursInput } from './ReviewHoursInput';

afterEach(/* 释放每次输入测试的 DOM，避免查询命中旧模板。 */ () => cleanup());

test('小时输入保留清空过程并支持零，非法值不写入配置', /* 验证用户清空、零值提交、非法修正和失焦还原。 */ () => {
  // onChange 记录真实提交值，不接收编辑中的空值。
  const onChange = vi.fn();
  // view 支持模拟模板值切换，不执行平台请求。
  const view = render(<ReviewHoursInput value={24} onChange={onChange} className="" />);
  // input 是当前模板的小时输入。
  const input = screen.getByLabelText('发货后小时数') as HTMLInputElement;
  fireEvent.change(input, { target: { value: '' } });
  expect(input.value).toBe('');
  expect(onChange).not.toHaveBeenCalled();
  fireEvent.change(input, { target: { value: '0' } });
  expect(onChange).toHaveBeenLastCalledWith(0);
  fireEvent.change(input, { target: { value: '-1' } });
  fireEvent.change(input, { target: { value: '1.5' } });
  expect(onChange).toHaveBeenCalledTimes(1);
  view.rerender(<ReviewHoursInput value={72} onChange={onChange} className="" />);
  fireEvent.blur(input);
  expect(input.value).toBe('72');
  fireEvent.change(input, { target: { value: '2' } });
  expect(onChange).toHaveBeenLastCalledWith(2);
});
