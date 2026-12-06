/**
 * 评价系统卡片的展示文案：把后端分类出的“谁完成了评价”翻译成明确的中文标签。
 *
 * 边界：纯函数，不读取网络或状态；平台业务键只用于区分同一文案下的评价方向，
 * 禁止在组件里按中文正文推断评价方。
 */

/** 评价卡片的完成方；空字符串表示后端无法从业务键区分评价方向。 */
export type ReviewActor = '' | 'buyer' | 'seller' | 'both';

/** 评价卡片标签输入：actor 是完成方，stage 是命中的平台业务键。 */
export interface ReviewCardLabelInput {
  /** actor 是完成评价的一方。 */
  actor?: string;
  /** stage 是平台评价业务键，例如 BUYER_CONFIRM_RATE_SELLER。 */
  stage?: string;
}

/** 平台“买家确认收货”卡片的业务键；线上买家未评价时也会推送，不能证明买家已评价。 */
const CONFIRM_WITH_RECEIPT_STAGE = 'BUYER_CONFIRM_RATE_SELLER';

/**
 * 返回评价卡片的中文标签；非评价卡片返回空字符串，调用方据此保持原有系统消息样式。
 * actor 与 stage 都为空时视为普通系统消息，不显示任何评价标签。
 */
export const reviewCardLabel = ({ actor, stage }: ReviewCardLabelInput): string => {
  /** normalizedActor 是去除空白后的评价方标识。 */
  const normalizedActor = (actor ?? '').trim();
  /** normalizedStage 是去除空白后的平台业务键。 */
  const normalizedStage = (stage ?? '').trim();
  if (!normalizedActor && !normalizedStage) return '';
  // 确认收货卡片优先判定：它只代表买家确认收货，不代表买家已提交评价，历史数据里也可能带 buyer。
  if (normalizedStage === CONFIRM_WITH_RECEIPT_STAGE) return '买家已确认收货（待评价）';
  if (normalizedActor === 'buyer') return '买家已评价（待我评价）';
  if (normalizedActor === 'both') return '双方已互评';
  if (normalizedActor === 'seller') return '我已评价买家';
  return '评价通知';
};
