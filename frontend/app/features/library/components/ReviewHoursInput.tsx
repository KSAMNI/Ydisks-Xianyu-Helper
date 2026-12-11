import { useState } from 'react';

/** ReviewHoursInput 保留 value 的编辑空值，仅把合法非负整数通过 onChange 写回配置；className 控制外观。 */
export const ReviewHoursInput = ({ value, onChange, className }: {
  /** value 是已提交到模板草稿的小时数，零表示立即进入下一轮调度。 */
  value: number;
  /** onChange 只接收合法非负整数，不把空字符串伪造成零。 */
  onChange: (hours: number) => void;
  /** className 沿用模板编辑器的输入外观。 */
  className: string;
}) => {
  // draft、setDraft 只持有输入焦点期间的临时文本；失焦后重新展示父层的已提交值。
  const [draft, setDraft] = useState<string | null>(null);
  return <input aria-label="发货后小时数" type="number" min={0} step={1} className={className}
    value={draft ?? String(value)}
    onChange={/* event 保留编辑过程，只有明确合法数值才通知父层。 */ event => {
      // text 是用户原始输入，空值不是业务配置零。
      const text = event.target.value;
      setDraft(text);
      // hours 用于校验整数与安全范围，非法输入仍保留为可修正的临时文本。
      const hours = Number(text);
      if (text.trim() !== '' && Number.isSafeInteger(hours) && hours >= 0) onChange(hours);
    }}
    onBlur={/* 放弃未提交文本并恢复当前模板值，切换后的外部值不会被旧文本覆盖。 */ () => setDraft(null)} />;
};
