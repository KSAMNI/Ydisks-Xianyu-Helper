import { describe, expect, it } from 'vitest';
import { reviewCardLabel } from './reviewCard';

/**
 * 评价卡片标签的行为测试：验证四类评价方向都能显示明确的“谁完成了评价”，
 * 并且普通系统消息不会被加上评价标签。
 */
describe('reviewCardLabel', () => {
  it('买家完成评价时显示待我评价', () => {
    expect(reviewCardLabel({ actor: 'buyer', stage: 'BUYER_RATE_SELLER' })).toBe('买家已评价（待我评价）');
  } /* 测试回调断言买家单方评价的标签。 */);

  it('买家确认收货卡片只显示确认收货，不显示已评价', () => {
    expect(reviewCardLabel({ actor: '', stage: 'BUYER_CONFIRM_RATE_SELLER' })).toBe('买家已确认收货（待评价）');
    expect(reviewCardLabel({ actor: 'buyer', stage: 'BUYER_CONFIRM_RATE_SELLER' })).toBe('买家已确认收货（待评价）');
  } /* 测试回调断言确认收货卡片不能显示成买家已评价（线上误发赠品的直接来源）。 */);

  it('双方互评完成时显示互评文案', () => {
    expect(reviewCardLabel({ actor: 'both', stage: 'BUYER_RATE_DONE_SELLER' })).toBe('双方已互评');
  } /* 测试回调断言互评完成的标签。 */);

  it('我方评价买家时显示我方动作', () => {
    expect(reviewCardLabel({ actor: 'seller', stage: 'SELLER_RATE_SELLER' })).toBe('我已评价买家');
  } /* 测试回调断言本账号评价买家的标签。 */);

  it('无法区分评价方时仍标记为评价通知', () => {
    expect(reviewCardLabel({ actor: '', stage: 'BUYER_RATE_SELLER' })).toBe('评价通知');
  } /* 测试回调断言业务键存在但评价方未知时的降级标签。 */);

  it('普通系统消息不显示评价标签', () => {
    expect(reviewCardLabel({})).toBe('');
    expect(reviewCardLabel({ actor: '  ', stage: '  ' })).toBe('');
  } /* 测试回调断言非评价系统消息保持原样式。 */);
} /* 测试分组覆盖四类评价方向与普通系统消息。 */);
