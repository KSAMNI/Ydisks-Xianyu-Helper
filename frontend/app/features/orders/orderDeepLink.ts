import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from 'react';
import { clearUrlSearchParams, readUrlSearchParam } from '../../../shared/browser/navigation';
import { getOrderDetail, orderFromDetailDTO, type Order } from './api';

// OrderDeepLinkOptions 描述订单深链消费 Hook 依赖的列表状态和定位回调。
export interface OrderDeepLinkOptions {
  // orders 是当前列表分页中已加载的订单集合，优先直接命中以避免额外请求。
  orders: Order[];
  // loading 表示订单列表当前是否正在加载。
  loading: boolean;
  // setSearchText 将 URL 中的 search 或 order_id 写入订单搜索框。
  setSearchText: Dispatch<SetStateAction<string>>;
  // setPage 重置订单列表到第一页，确保搜索条件生效。
  setPage: Dispatch<SetStateAction<number>>;
  // onOpenOrder 在命中订单或按单号拉取详情成功后打开订单详情弹窗。
  onOpenOrder: (order: Order) => void;
}

// PendingOrderTarget 表示等待定位打开的深链订单号及触发序号。
interface PendingOrderTarget {
  // orderId 是需要打开详情的平台订单号。
  orderId: string;
  // nonce 区分连续跳转到同一订单号的两次深链触发。
  nonce: number;
}

// useOrderDeepLink 消费订单页 URL 参数（order_id、search），带入搜索框、按列表或单订单详情打开弹窗并清理地址栏参数。
export const useOrderDeepLink = ({
  orders,
  loading,
  setSearchText,
  setPage,
  onOpenOrder,
}: OrderDeepLinkOptions): void => {
  // pendingTarget 保存尚未完成详情打开的深链目标订单，属于瞬时 UI 状态。
  const [pendingTarget, setPendingTarget] = useState<PendingOrderTarget | null>(null);
  // nonceRef 递增生成深链触发序号。
  const nonceRef = useRef(0);
  // fetchGeneration 隔离连续深链或卸载产生的单订单详情晚到响应。
  const fetchGeneration = useRef(0);

  useEffect(
    // 深链监听副作用：挂载和 popstate 时读取 order_id 与 search，消费后立即清理地址栏查询键。
    () => {
      // consumeDeepLink 解析地址栏参数并更新搜索条件与待打开订单。
      const consumeDeepLink = () => {
        // orderId 是深链指定的平台订单号。
        const orderId = readUrlSearchParam('order_id');
        // search 是深链指定的订单搜索词。
        const search = readUrlSearchParam('search');
        if (!orderId && !search) return;
        clearUrlSearchParams(['order_id', 'search']);
        // nextSearch 优先使用显式 search，缺省回退为 order_id。
        const nextSearch = search || orderId;
        if (nextSearch) {
          setSearchText(nextSearch);
          setPage(1);
        }
        if (orderId) {
          nonceRef.current += 1;
          setPendingTarget({ orderId, nonce: nonceRef.current });
        }
      };
      consumeDeepLink();
      window.addEventListener('popstate', consumeDeepLink);
      return /* 清理函数移除 popstate 监听器。 */ () => window.removeEventListener('popstate', consumeDeepLink);
    },
    [setPage, setSearchText],
  );

  useEffect(
    // 订单定位副作用：优先在当前页命中目标订单，未命中且列表空闲时通过单订单详情接口拉取并打开；卸载或目标变化时取消请求。
    () => {
      if (!pendingTarget) return;
      // matched 是当前列表分页中与目标单号一致的订单。
      const matched = orders.find(/* item 是当前检查的列表订单。 */ item => item.order_id === pendingTarget.orderId);
      if (matched) {
        onOpenOrder(matched);
        setPendingTarget(null);
        return;
      }
      if (loading) return;
      // generation 标记本次单订单详情请求的代次。
      const generation = ++fetchGeneration.current;
      // controller 绑定本次单订单详情请求的取消信号。
      const controller = new AbortController();
      void getOrderDetail(pendingTarget.orderId, { signal: controller.signal })
        .then(/* response 是单订单详情接口返回结果，未取消且仍为最新代次时打开弹窗。 */ response => {
          if (controller.signal.aborted || generation !== fetchGeneration.current) return;
          if (response.data) {
            onOpenOrder(orderFromDetailDTO(response.data));
          }
          setPendingTarget(null);
        })
        .catch(/* failure 是深链读取单订单详情失败的原因，取消或过期时静默忽略。 */ () => {
          if (!controller.signal.aborted && generation === fetchGeneration.current) {
            setPendingTarget(null);
          }
        });
      // 清理函数在目标变化或页面卸载时取消未完成的详情请求并推进代次。
      return /* cleanup 取消进行中的单订单详情请求。 */ () => {
        fetchGeneration.current += 1;
        controller.abort();
      };
    },
    [loading, onOpenOrder, orders, pendingTarget],
  );
};
