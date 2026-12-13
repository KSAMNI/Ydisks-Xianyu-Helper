import { useCallback, useEffect, useRef, useState } from 'react';
import { getBuyerOrderDeliveredCards, getBuyerOrders } from './api';
import type { ChatBuyerDeliveredCard, ChatBuyerOrder } from './models';
import { isChatAbortError } from './state';

/** UseChatBuyerOrdersOptions 配置买家订单与已发卡密速查 Hook 所需的会话上下文。 */
export interface UseChatBuyerOrdersOptions {
  /** open 控制速查面板是否打开；关闭时必须立即清空内存中的卡密明文状态。 */
  open: boolean;
  /** accountID 是当前选中会话所属的闲鱼账号标识。 */
  accountID: string;
  /** buyerID 是当前选中会话对应的买家平台标识。 */
  buyerID: string;
  /** chatID 是当前选中会话标识；切换同买家的不同会话时同样需要重置敏感卡密状态。 */
  chatID: string;
}

/** UseChatBuyerOrdersResult 暴露买家订单列表、按需加载的已发卡密、遮罩显隐与复制能力。 */
export interface UseChatBuyerOrdersResult {
  /** orders 保存当前买家在当前账号下的近期订单列表（服务端数据）。 */
  orders: ChatBuyerOrder[];
  /** ordersLoading 表示买家订单列表请求是否进行中。 */
  ordersLoading: boolean;
  /** ordersError 保存订单列表请求失败原因；取消请求不会写入错误。 */
  ordersError: string;
  /** expandedOrderIDs 记录已展开“已发卡密”区块的订单号集合（短暂 UI 状态）。 */
  expandedOrderIDs: Record<string, boolean>;
  /** cardsByOrder 按订单号缓存已加载的已发卡密记录；含明文内容，关闭面板或切换会话时立即清空。 */
  cardsByOrder: Record<string, ChatBuyerDeliveredCard[]>;
  /** cardsLoadingByOrder 按订单号记录正在请求已发卡密的加载状态。 */
  cardsLoadingByOrder: Record<string, boolean>;
  /** cardsErrorByOrder 按订单号记录已发卡密读取失败原因。 */
  cardsErrorByOrder: Record<string, string>;
  /** revealedCardIDs 记录已由用户点击“显示明文”的卡密主键集合；默认全部遮罩。 */
  revealedCardIDs: Record<number, boolean>;
  /** copiedCardID 保存刚刚复制成功的卡密主键，用于短暂按钮反馈。 */
  copiedCardID: number | null;
  /** reloadOrders 手动刷新买家订单列表，并清空已缓存的敏感卡密明文状态。 */
  reloadOrders: () => void;
  /** toggleOrderCards 展开或收起指定订单的已发卡密；首次展开时按需请求，收起时隐藏对应明文。 */
  toggleOrderCards: (orderId: string) => void;
  /** retryOrderCards 在单笔订单卡密读取失败后重试加载。 */
  retryOrderCards: (orderId: string) => void;
  /** toggleRevealCard 切换单条卡密记录的明文显示与遮罩状态。 */
  toggleRevealCard: (cardRecordId: number) => void;
  /** copyCardContent 复制单条卡密明文到系统剪贴板并给出短暂反馈。 */
  copyCardContent: (card: ChatBuyerDeliveredCard) => Promise<void>;
}

/**
 * useChatBuyerOrders 管理聊天右侧“买家订单与已发卡密”面板的异步请求、取消控制与敏感明文生命周期。
 * 严格遵循安全边界：卡密默认遮罩，面板关闭、账号切换或会话切换时立即中止请求并清空全部明文内存状态。
 */
export const useChatBuyerOrders = ({
  // open 控制面板是否处于展开态。
  open,
  // accountID 是当前聊天账号标识。
  accountID,
  // buyerID 是当前买家平台标识。
  buyerID,
  // chatID 是当前聊天会话标识。
  chatID,
}: UseChatBuyerOrdersOptions): UseChatBuyerOrdersResult => {
  // orders 保存当前买家的近期订单；setOrders 仅由最新代次请求写入。
  const [orders, setOrders] = useState<ChatBuyerOrder[]>([]);
  // ordersLoading 表示订单列表加载状态；setOrdersLoading 由最新代次控制。
  const [ordersLoading, setOrdersLoading] = useState(false);
  // ordersError 保存订单列表加载失败原因；setOrdersError 忽略主动取消错误。
  const [ordersError, setOrdersError] = useState('');
  // expandedOrderIDs 记录各订单卡密抽屉的展开状态；setExpandedOrderIDs 响应点击切换。
  const [expandedOrderIDs, setExpandedOrderIDs] = useState<Record<string, boolean>>({});
  // cardsByOrder 保存按订单号缓存的已发卡密（含明文）；setCardsByOrder 在关闭或切换会话时立即清空。
  const [cardsByOrder, setCardsByOrder] = useState<Record<string, ChatBuyerDeliveredCard[]>>({});
  // cardsLoadingByOrder 记录单笔订单的卡密加载状态；setCardsLoadingByOrder 按订单号更新。
  const [cardsLoadingByOrder, setCardsLoadingByOrder] = useState<Record<string, boolean>>({});
  // cardsErrorByOrder 记录单笔订单的卡密读取错误；setCardsErrorByOrder 按订单号更新。
  const [cardsErrorByOrder, setCardsErrorByOrder] = useState<Record<string, string>>({});
  // revealedCardIDs 记录已解除遮罩显明文的卡密主键；默认空对象确保全部遮罩。
  const [revealedCardIDs, setRevealedCardIDs] = useState<Record<number, boolean>>({});
  // copiedCardID 保存最近复制成功的卡密主键；setCopiedCardID 在提示结束后清零。
  const [copiedCardID, setCopiedCardID] = useState<number | null>(null);
  // reloadToken 递增用于触发手动刷新订单列表。
  const [reloadToken, setReloadToken] = useState(0);

  // ordersGenerationRef 隔离切换账号、会话、关闭面板和手动刷新产生的旧订单响应。
  const ordersGenerationRef = useRef(0);
  // ordersControllerRef 保存当前在途买家订单列表请求的取消控制器。
  const ordersControllerRef = useRef<AbortController | null>(null);
  // cardsGenerationRef 隔离旧面板周期或旧会话产生的晚到卡密明文响应。
  const cardsGenerationRef = useRef(0);
  // cardControllersRef 按订单号保存各在途卡密读取请求的取消控制器。
  const cardControllersRef = useRef<Map<string, AbortController>>(new Map());
  // copyTimerRef 保存复制提示自动恢复定时器，关闭或卸载时必须清理。
  const copyTimerRef = useRef<number | null>(null);
  // cardsByOrderRef 保存最新卡密缓存引用，供点击展开时避免重复请求且不把敏感状态放进回调依赖。
  const cardsByOrderRef = useRef<Record<string, ChatBuyerDeliveredCard[]>>({});
  cardsByOrderRef.current = cardsByOrder;
  // expandedOrderIDsRef 保存最新展开状态引用，供切换回调同步读取。
  const expandedOrderIDsRef = useRef<Record<string, boolean>>({});
  expandedOrderIDsRef.current = expandedOrderIDs;
  // cardsErrorByOrderRef 保存最新订单卡密错误引用，失败过的订单再次展开时允许重查。
  const cardsErrorByOrderRef = useRef<Record<string, string>>({});
  cardsErrorByOrderRef.current = cardsErrorByOrder;

  /** clearSensitiveCardsState 立即中止所有在途卡密请求并清空内存中的卡密明文与显隐状态。 */
  const clearSensitiveCardsState = useCallback(/* 在关闭面板、切换会话、刷新列表和卸载时统一执行安全清理。 */ (): void => {
    cardsGenerationRef.current += 1;
    for (const /* controller 是当前待中止的单笔订单卡密请求控制器。 */ controller of cardControllersRef.current.values()) {
      controller.abort();
    }
    cardControllersRef.current.clear();
    if (copyTimerRef.current !== null) {
      window.clearTimeout(copyTimerRef.current);
      copyTimerRef.current = null;
    }
    setCardsByOrder({});
    setRevealedCardIDs({});
    setExpandedOrderIDs({});
    setCardsLoadingByOrder({});
    setCardsErrorByOrder({});
    setCopiedCardID(null);
  }, []);

  /** fetchOrderDeliveredCards 为指定订单按需发起已发卡密请求，并受当前会话卡密代次保护。 */
  const fetchOrderDeliveredCards = useCallback(/* orderId 是需要按需加载已发卡密的平台订单号。 */ (orderId: string): void => {
    if (!orderId) return;
    // generation 捕获本次卡密请求所属的面板与会话生命周期代次。
    const generation = cardsGenerationRef.current;
    // existingController 取消同一订单上可能尚未完成的旧卡密请求。
    const existingController = cardControllersRef.current.get(orderId);
    existingController?.abort();
    // controller 控制本次卡密读取请求的取消边界。
    const controller = new AbortController();
    cardControllersRef.current.set(orderId, controller);
    setCardsLoadingByOrder(/* current 保存其余订单加载状态，只标记当前订单加载中。 */ current => ({ ...current, [orderId]: true }));
    setCardsErrorByOrder(/* current 清除当前订单的旧卡密错误信息。 */ current => {
      if (!(orderId in current)) return current;
      // next 是移除当前订单错误项后的浅拷贝字典。
      const next = { ...current };
      delete next[orderId];
      return next;
    });
    void getBuyerOrderDeliveredCards(orderId, controller.signal)
      .then(/* deliveredCards 是后端返回的该订单已发卡密明文记录列表。 */ deliveredCards => {
        if (cardsGenerationRef.current !== generation || controller.signal.aborted) return;
        setCardsByOrder(/* current 将最新加载的订单卡密写入当前会话缓存。 */ current => ({ ...current, [orderId]: deliveredCards }));
      })
      .catch(/* cardError 保存订单卡密读取失败原因；取消请求不展示错误。 */ cardError => {
        if (cardsGenerationRef.current !== generation || controller.signal.aborted || isChatAbortError(cardError)) return;
        setCardsErrorByOrder(/* current 记录该订单的卡密加载失败原因供重试。 */ current => ({
          ...current,
          [orderId]: cardError instanceof Error ? cardError.message : '加载已发卡密失败',
        }));
      })
      .finally(/* 仅当本次请求仍属于当前代次且控制器未被替换时结束加载状态。 */ () => {
        if (cardControllersRef.current.get(orderId) === controller) {
          cardControllersRef.current.delete(orderId);
        }
        if (cardsGenerationRef.current === generation && !controller.signal.aborted) {
          setCardsLoadingByOrder(/* current 关闭当前订单的卡密加载指示。 */ current => ({ ...current, [orderId]: false }));
        }
      });
  }, []);

  useEffect(/* 面板开关、账号、买家或会话变化时立即清空敏感卡密明文；打开且上下文有效时拉取近期订单。 */ () => {
    // generation 为本次订单列表加载分配唯一代次，防止晚到响应污染新会话。
    const generation = ++ordersGenerationRef.current;
    ordersControllerRef.current?.abort();
    ordersControllerRef.current = null;
    clearSensitiveCardsState();

    if (!open || !accountID || !buyerID) {
      setOrders([]);
      setOrdersLoading(false);
      setOrdersError('');
      return undefined;
    }

    // controller 控制本次买家订单列表请求的取消生命周期。
    const controller = new AbortController();
    ordersControllerRef.current = controller;
    setOrders([]);
    setOrdersLoading(true);
    setOrdersError('');

    void getBuyerOrders(accountID, buyerID, controller.signal)
      .then(/* rows 是后端返回的该买家近期订单列表。 */ rows => {
        if (ordersGenerationRef.current !== generation || controller.signal.aborted) return;
        setOrders(rows);
        setOrdersError('');
      })
      .catch(/* loadError 保存买家订单加载失败原因；取消错误保持静默。 */ loadError => {
        if (ordersGenerationRef.current !== generation || controller.signal.aborted || isChatAbortError(loadError)) return;
        setOrders([]);
        setOrdersError(loadError instanceof Error ? loadError.message : '加载买家订单失败');
      })
      .finally(/* 仅当本次请求仍为最新代次时关闭订单加载状态。 */ () => {
        if (ordersGenerationRef.current === generation && !controller.signal.aborted) {
          setOrdersLoading(false);
        }
      });

    return /* 面板关闭、切换会话或组件卸载时中止订单与卡密请求并清空敏感状态。 */ () => {
      ordersGenerationRef.current += 1;
      controller.abort();
      clearSensitiveCardsState();
    };
  }, [accountID, buyerID, chatID, clearSensitiveCardsState, open, reloadToken]);

  /** reloadOrders 触发重新拉取当前买家近期订单，并同步清除旧卡密明文缓存。 */
  const reloadOrders = useCallback(/* 用户点击面板刷新按钮时调用。 */ (): void => {
    if (!open || !accountID || !buyerID) return;
    setReloadToken(/* current 递增刷新序号以重新执行订单读取副作用。 */ current => current + 1);
  }, [accountID, buyerID, open]);

  /** toggleOrderCards 展开或收起单笔订单的已发卡密；首次展开时按需拉取，收起时隐藏明文。 */
  const toggleOrderCards = useCallback(/* orderId 是用户点击“已发卡密”的目标订单号。 */ (orderId: string): void => {
    // currentlyExpanded 表示该订单卡密区域切换前是否处于展开态。
    const currentlyExpanded = Boolean(expandedOrderIDsRef.current[orderId]);
    if (currentlyExpanded) {
      // existingController 收起时顺便取消该订单尚未完成的卡密请求。
      const existingController = cardControllersRef.current.get(orderId);
      existingController?.abort();
      cardControllersRef.current.delete(orderId);
      setExpandedOrderIDs(/* current 收起该订单的卡密展示区域。 */ current => ({ ...current, [orderId]: false }));
      // orderCards 保存该订单已加载的卡密列表，用于收起时恢复遮罩。
      const orderCards = cardsByOrderRef.current[orderId] || [];
      if (orderCards.length > 0) {
        setRevealedCardIDs(/* current 移除该订单下已展开的明文标记，确保再次打开时重新遮罩。 */ current => {
          // next 是清除该订单明文显隐标记后的副本。
          const next = { ...current };
          for (const /* card 是该订单下的单条卡密记录。 */ card of orderCards) {
            delete next[card.id];
          }
          return next;
        });
      }
      return;
    }
    setExpandedOrderIDs(/* current 展开该订单的已发卡密展示区域。 */ current => ({ ...current, [orderId]: true }));
    // alreadyLoaded 检查该订单是否已有成功缓存且无错误。
    const alreadyLoaded = Object.prototype.hasOwnProperty.call(cardsByOrderRef.current, orderId) && !cardsErrorByOrderRef.current[orderId];
    if (!alreadyLoaded) {
      fetchOrderDeliveredCards(orderId);
    }
  }, [fetchOrderDeliveredCards]);

  /** retryOrderCards 重新请求指定订单的已发卡密列表。 */
  const retryOrderCards = useCallback(/* orderId 是读取失败后用户请求重试的订单号。 */ (orderId: string): void => {
    setExpandedOrderIDs(/* current 确保重试期间卡密区域保持展开。 */ current => ({ ...current, [orderId]: true }));
    fetchOrderDeliveredCards(orderId);
  }, [fetchOrderDeliveredCards]);

  /** toggleRevealCard 切换单条已发卡密的明文显示与遮罩状态。 */
  const toggleRevealCard = useCallback(/* cardRecordId 是待切换显隐的卡密售出记录主键。 */ (cardRecordId: number): void => {
    setRevealedCardIDs(/* current 翻转该卡密主键的显明文标记。 */ current => ({
      ...current,
      [cardRecordId]: !current[cardRecordId],
    }));
  }, []);

  /** copyCardContent 将单条卡密正文写入系统剪贴板并短暂高亮已复制状态。 */
  const copyCardContent = useCallback(/* card 是用户请求复制正文的已发卡密记录。 */ async (card: ChatBuyerDeliveredCard): Promise<void> => {
    if (!card.content) return;
    try {
      await navigator.clipboard?.writeText(card.content);
      setCopiedCardID(card.id);
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = window.setTimeout(/* 1.5 秒后自动复位已复制按钮状态。 */ () => {
        copyTimerRef.current = null;
        setCopiedCardID(/* current 仅清除仍匹配当前记录的复制标记。 */ current => (current === card.id ? null : current));
      }, 1500);
    } catch {
      // 剪贴板权限受限时静默忽略，用户仍可通过“显示明文”手动选择复制。
    }
  }, []);

  return {
    orders,
    ordersLoading,
    ordersError,
    expandedOrderIDs,
    cardsByOrder,
    cardsLoadingByOrder,
    cardsErrorByOrder,
    revealedCardIDs,
    copiedCardID,
    reloadOrders,
    toggleOrderCards,
    retryOrderCards,
    toggleRevealCard,
    copyCardContent,
  };
};
