import { useCallback,useEffect,useRef,useState,type Dispatch,type SetStateAction } from 'react';
import type { Order } from './api';
import { deleteOrder,getOrderRefreshJob,manualShipOrder,orderSyncErrorMessage,syncOrders,syncSingleOrder,updateOrder } from './api';
import { OrderRefreshStillRunningError } from './refreshErrors';
import { formatOrderSyncResult,formatSingleSyncResult } from './syncResult';

// OrderShipMode 表示订单发货操作的两种业务模式。
export type OrderShipMode = 'status_only' | 'full_delivery';

/** OrderSyncStage 是平台同步的真实任务阶段与本地列表收尾阶段，不表示完成百分比。 */
export type OrderSyncStage = 'idle' | 'starting' | 'queued' | 'running' | 'reloading' | 'succeeded' | 'partial_failure' | 'background' | 'failed';

// OrderShipResult 描述订单发货弹窗展示的结果信息。
export interface OrderShipResult {
  // success 表示发货操作是否成功。
  success: boolean;
  // message 保存发货操作的用户可见说明。
  message: string;
}

// OrderActionsOptions 描述订单动作协调器依赖的查询状态和页面操作。
export interface OrderActionsOptions {
  // orders 保存当前分页中的订单，用于删除后的分页判断。
  orders: Order[];
  // page 保存当前订单列表页码。
  page: number;
  // accountFilter 保存当前账号筛选条件。
  accountFilter: string;
  // filter 保存当前订单状态筛选条件。
  filter: string;
  // searchText 是当前搜索条件，用于隔离搜索切换前的删除结果。
  searchText?: string;
  // setPage 更新订单列表页码。
  setPage: Dispatch<SetStateAction<number>>;
  // loadOrders 刷新当前筛选条件下的订单列表。
  loadOrders: () => Promise<void>;
}

// OrderActionsState 暴露订单页面动作、弹窗状态和异步结果。
export interface OrderActionsState {
  // showDetailModal 表示订单详情弹窗是否打开。
  showDetailModal: boolean;
  // selectedOrder 保存当前查看详情的订单。
  selectedOrder: Order | null;
  // showEditModal 表示订单编辑弹窗是否打开。
  showEditModal: boolean;
  // editingOrder 保存当前编辑中的订单草稿。
  editingOrder: Partial<Order> | null;
  // showShipModal 表示订单发货弹窗是否打开。
  showShipModal: boolean;
  // shipOrderId 保存当前待发货订单号。
  shipOrderId: string;
  // shipLoading 表示发货请求是否正在执行。
  shipLoading: boolean;
  // shipResult 保存最近一次发货操作结果。
  shipResult: OrderShipResult | null;
  // syncingOrderId 保存当前正在单笔同步或强制获取的订单号。
  syncingOrderId: string | null;
  // syncNotice 保存单笔同步与强制获取的用户可见提示；等待账号刷新间隔时也会写入解释文案。
  syncNotice: string | null;
  // setSyncNotice 允许页面在用户确认后清除提示条，不改变正在执行的请求。
  setSyncNotice: Dispatch<SetStateAction<string | null>>;
  // deletingOrderId 保存当前正在删除的订单号。
  deletingOrderId: string | null;
  // syncStage 表示当前平台同步阶段，不混用本地列表刷新状态。
  syncStage: OrderSyncStage;
  // syncLoading 阻止在当前同步收束前重复创建任务。
  syncLoading: boolean;
  // syncJobId 是待核对的既有后台任务标识，仅供本地状态查询。
  syncJobId: string;
  // syncChecking 表示正在查询既有后台状态，不触发平台同步。
  syncChecking: boolean;
  // checkSyncStatus 查询仍在后台运行的同一任务并收尾列表。
  checkSyncStatus: () => Promise<void>;
  // handleSync 同步当前筛选条件下的订单。
  handleSync: () => Promise<void>;
  // handleShip 打开发货弹窗并选择待发货订单。
  handleShip: (orderId: string) => void;
  // executeShip 执行指定模式的订单发货。
  executeShip: (mode: OrderShipMode) => Promise<void>;
  // handleViewDetail 打开指定订单的详情弹窗。
  handleViewDetail: (order: Order) => void;
  // handleEdit 打开指定订单的编辑弹窗。
  handleEdit: (order: Order) => void;
  // handleSaveEdit 保存当前订单编辑草稿。
  handleSaveEdit: () => Promise<void>;
  // updateEditingOrder 更新当前订单编辑草稿的局部字段。
  updateEditingOrder: (patch: Partial<Order>) => void;
  // handleSyncSingle 同步指定的单笔订单；forced 为真时按用户确认跳过本地账号刷新间隔。
  handleSyncSingle: (orderId: string, forced?: boolean) => Promise<void>;
  // handleForceFetchDetail 在用户确认后强制获取指定订单的最新平台详情。
  handleForceFetchDetail: (orderId: string) => Promise<void>;
  // handleDelete 删除指定订单并处理分页回退。
  handleDelete: (orderId: string) => Promise<void>;
  // closeDetailModal 关闭订单详情弹窗。
  closeDetailModal: () => void;
  // closeEditModal 关闭订单编辑弹窗。
  closeEditModal: () => void;
  // closeShipModal 关闭订单发货弹窗并清理结果。
  closeShipModal: () => void;
}

// orderErrorMessage 将未知异常转换为稳定的订单动作提示；统一错误码的语义由 feature API adapter 解释。
const orderErrorMessage = (error: unknown, fallback: string): string => orderSyncErrorMessage(error, fallback);

// useOrderActions 集中管理订单同步、发货、编辑、删除和弹窗生命周期。
export const useOrderActions = ({ orders, page, accountFilter, filter, searchText = '', setPage, loadOrders }: OrderActionsOptions): OrderActionsState => {
  // showDetailModal 表示订单详情弹窗是否打开。
  const [showDetailModal, setShowDetailModal] = useState(false);
  // selectedOrder 保存当前查看详情的订单。
  const [selectedOrder, setSelectedOrder] = useState<Order | null>(null);
  // showEditModal 表示订单编辑弹窗是否打开。
  const [showEditModal, setShowEditModal] = useState(false);
  // editingOrder 保存当前编辑中的订单草稿。
  const [editingOrder, setEditingOrder] = useState<Partial<Order> | null>(null);
  // showShipModal 表示订单发货弹窗是否打开。
  const [showShipModal, setShowShipModal] = useState(false);
  // shipOrderId 保存当前待发货订单号。
  const [shipOrderId, setShipOrderId] = useState('');
  // shipLoading 表示发货请求是否正在执行。
  const [shipLoading, setShipLoading] = useState(false);
  // shipResult 保存最近一次发货操作结果。
  // shipResult 保存最近一次发货操作结果。
  const [shipResult, setShipResult] = useState<OrderShipResult | null>(null);
  // syncingOrderId 保存当前正在单笔同步或强制获取的订单号。
  const [syncingOrderId, setSyncingOrderId] = useState<string | null>(null);
  // syncNotice 保存单笔同步或强制获取的结果与等待说明，让用户看到限流而不是静默等待。
  const [syncNotice, setSyncNotice] = useState<string | null>(null);
  // deletingOrderId 保存当前正在删除的订单号。
  const [deletingOrderId, setDeletingOrderId] = useState<string | null>(null);
  // syncGeneration 区分连续发起的批量刷新，旧任务完成后不得覆盖最新一次用户操作的列表和提示。
  const syncGeneration = useRef(0);
  // syncStage/setSyncStage 保存真实同步阶段与更新器。
  const [syncStage, setSyncStage] = useState<OrderSyncStage>('idle');
  // syncLoading/setSyncLoading 保存当前同步的界面忙碌状态。
  const [syncLoading, setSyncLoading] = useState(false);
  // syncJobId/setSyncJobId 保存服务端已创建的任务，避免重新提交。
  const [syncJobId, setSyncJobId] = useState('');
  // syncChecking/setSyncChecking 保存单次后台状态核对的忙碌状态。
  const [syncChecking, setSyncChecking] = useState(false);
  // syncBusy 同步防止同一事件循环重复点击，直到当前请求收束才释放。
  const syncBusy = useRef(false);
  // checkingBusy 防止并发核对同一后台任务，不拥有平台 worker。
  const checkingBusy = useRef(false);

  // shipGeneration 绑定当前发货弹窗；关闭、换单或卸载会使旧结果失效，平台动作本身继续完成。
  const shipGeneration = useRef(0);
  // shipBusy 防止同一 Hook 在发货未收束前重复提交；弹窗切换不会取消外部发货。
  const shipBusy = useRef(false);
  // mounted 防止外部发货完成后写入已卸载页面。
  const mounted = useRef(true);
  // deleteGeneration 隔离不同页面和连续删除请求的迟到结果。
  const deleteGeneration = useRef(0);

  useEffect(/* 挂载周期只控制本地展示，清理时不假装撤销已提交的发货。 */ () => {
    mounted.current = true;
    return /* 卸载使弹窗结果失效；在途动作仍由服务端负责完成。 */ () => {
      mounted.current = false;
      shipGeneration.current += 1;
    };
  }, []);

  useEffect(/* 当前查询条件拥有删除后的分页变化，切换时清除旧页面忙碌状态。 */ () => {
    setDeletingOrderId(null);
    return /* 离开本页使旧删除无法递减新页码、刷新旧列表或清理新请求。 */ () => { deleteGeneration.current += 1; };
  }, [accountFilter, filter, page, searchText]);

  // 筛选切换使旧同步展示失效，但不取消已交给服务端的任务。
  useEffect(/* 当前同步反馈只归属于提交时的账号和状态范围。 */ () => {
    setSyncStage('idle');
    setSyncJobId('');
    setSyncNotice(null);
    return /* 过期结果不能刷新切换后的列表或提示。 */ () => { syncGeneration.current += 1; };
  }, [accountFilter, filter]);

  // handleSync 串行创建一个平台同步任务，真实状态由既有轮询回报。
  const handleSync = useCallback(/* 用户点击从闲鱼同步时创建任务并显示全过程。 */ async () => {
    if (syncBusy.current || syncStage === 'background') return;
    syncBusy.current = true;
    // generation 绑定提交时的筛选上下文，旧结果不能作用于新列表。
    const generation = ++syncGeneration.current;
    setSyncLoading(true);
    setSyncStage('starting');
    setSyncJobId('');
    setSyncNotice('正在创建闲鱼订单同步任务…');
    try {
      // result 是服务端同步结果；onStatus 只消费已有本地任务轮询。
      const result = await syncOrders(accountFilter || undefined, filter, {
        onStatus: /* status 是服务端阶段，jobId 是已创建任务号。 */ (status, jobId) => {
          if (generation !== syncGeneration.current || !mounted.current) return;
          setSyncJobId(jobId);
          if (status === 'queued' || status === 'running') {
            setSyncStage(status);
            setSyncNotice(status === 'queued' ? '同步任务已排队，等待后台处理…' : '后台正在从闲鱼同步订单；为避免风控会按账号间隔处理，请勿重复点击。');
          }
        },
      });
      if (generation !== syncGeneration.current || !mounted.current) return;
      setSyncStage('reloading');
      setSyncNotice('平台同步已完成，正在更新当前列表…');
      await loadOrders();
      if (generation !== syncGeneration.current || !mounted.current) return;
      // message 保留新增、更新、恢复和失败统计，无变化也明确给出结果。
      const message = formatOrderSyncResult(result) || '同步完成；平台未返回需要更新的订单。';
      setSyncStage(result.partial_failure || (result.summary?.failed ?? 0) > 0 ? 'partial_failure' : 'succeeded');
      setSyncNotice(message);
      alert(message);
    } catch (/* error 是任务创建、轮询或收尾失败，不自动重新提交平台任务。 */ error: unknown) {
      if (generation !== syncGeneration.current || !mounted.current) return;
      if (error instanceof OrderRefreshStillRunningError) {
        setSyncJobId(error.jobId);
        await loadOrders();
        if (generation !== syncGeneration.current || !mounted.current) return;
        setSyncStage('background');
        setSyncNotice(`${error.message} 可点击“查看后台状态”，不会再次访问闲鱼创建任务。`);
        alert(error.message);
        return;
      }
      setSyncStage('failed');
      setSyncNotice(orderErrorMessage(error, '同步失败，请核对后重试'));
      alert(orderErrorMessage(error, '同步失败，请重试'));
    } finally {
      syncBusy.current = false;
      if (mounted.current) setSyncLoading(false);
    }
  }, [accountFilter, filter, loadOrders, syncStage]);

  // checkSyncStatus 仅核对现有 job 的本地状态，不重新执行平台同步。
  const checkSyncStatus = useCallback(/* 用户查询超出前端等待预算的既有任务。 */ async () => {
    if (!syncJobId || checkingBusy.current) return;
    checkingBusy.current = true;
    // generation 标记核对时的筛选上下文，切换后忽略旧结果。
    const generation = syncGeneration.current;
    setSyncChecking(true);
    try {
      // job 是持久化后台任务，GET 请求不触发 MTOP。
      const job = await getOrderRefreshJob(syncJobId);
      if (generation !== syncGeneration.current || !mounted.current) return;
      if (job.status === 'succeeded' && job.result) {
        setSyncStage('reloading');
        await loadOrders();
        if (generation !== syncGeneration.current || !mounted.current) return;
        setSyncStage(job.result.partial_failure || (job.result.summary?.failed ?? 0) > 0 ? 'partial_failure' : 'succeeded');
        setSyncNotice(formatOrderSyncResult(job.result) || '后台同步已完成；没有需要更新的订单。');
      } else if (job.status === 'failed' || job.status === 'cancelled') {
        setSyncStage('failed');
        setSyncNotice(job.errorMessage || (job.status === 'cancelled' ? '后台同步已取消' : '后台同步失败'));
      } else {
        setSyncNotice(job.status === 'queued' ? '后台任务仍在排队，请稍后查看。' : '后台任务仍在运行，请稍后查看；没有重新提交同步。');
      }
    } catch (/* error 仅表示本地状态查询失败，不能推断平台任务已终止。 */ error) {
      if (generation === syncGeneration.current && mounted.current) setSyncNotice(orderErrorMessage(error, '后台状态查询失败，请稍后再查看'));
    } finally {
      checkingBusy.current = false;
      if (mounted.current) setSyncChecking(false);
    }
  }, [loadOrders, syncJobId]);

  // handleShip 打开发货弹窗并选择待发货订单。
  const handleShip = useCallback(/* shipAction 打开发货弹窗并保存订单号。 */ (orderId: string) => {
    shipGeneration.current += 1;
    setShipOrderId(orderId);
    setShipResult(null);
    setShowShipModal(true);
  }, []);

  // executeShip 执行指定模式的订单发货并更新结果。
  const executeShip = useCallback(/* executeShipAction 执行指定模式的订单发货。 */ async (mode: OrderShipMode) => {
    if (shipBusy.current) return;
    shipBusy.current = true;
    // generation 是提交时弹窗代次，只有同一弹窗可展示结果。
    const generation = shipGeneration.current;
    setShipLoading(true);
    setShipResult(null);
    try {
      // response 保存订单批量发货接口响应。
      const response = await manualShipOrder([shipOrderId], mode);
      if (generation !== shipGeneration.current) return;
      if (response.results?.[0]?.status === 'needs_confirmation') {
        if (!confirm(`${response.results[0].message}\n确认已经核对并仍要完整发货？可能重复发送卡密。`)) {
          setShipResult({ success: false, message: '已取消重复交付确认，未继续发货' });
          return;
        }
        // confirmed 是明确二次确认后的结果，服务端仍保留未知结果和停单保护。
        const confirmed = await manualShipOrder([shipOrderId], mode, true);
        if (generation !== shipGeneration.current) return;
        // confirmedResult 只属于当前发货弹窗，不自动重复任何不确定动作。
        const confirmedResult = confirmed.results?.[0];
        setShipResult({ success: !!confirmedResult?.success, message: confirmedResult?.message || '发货失败' });
        if (confirmedResult?.success) void loadOrders();
        return;
      }
      if (generation !== shipGeneration.current) return;
      // result 保存当前订单的发货结果行。
      const result = response.results?.[0];
      if (result?.success) {
        setShipResult({ success: true, message: result.message });
        void loadOrders();
      } else {
        setShipResult({ success: false, message: result?.message || '发货失败' });
      }
    } catch (/* error 表示订单发货请求异常。 */ error: unknown) {
      if (generation !== shipGeneration.current) return;
      setShipResult({ success: false, message: orderErrorMessage(error, '请求失败') });
    } finally {
      shipBusy.current = false;
      if (mounted.current) setShipLoading(false);
    }
  }, [loadOrders, shipOrderId]);

  // handleViewDetail 打开指定订单的详情弹窗。
  const handleViewDetail = useCallback(/* detailAction 打开订单详情弹窗。 */ (order: Order) => {
    setSelectedOrder(order);
    setShowDetailModal(true);
  }, []);

  // handleEdit 打开指定订单的编辑弹窗并复制编辑草稿。
  const handleEdit = useCallback(/* editAction 打开订单编辑弹窗。 */ (order: Order) => {
    setEditingOrder({ ...order });
    setShowEditModal(true);
  }, []);

  // updateEditingOrder 使用函数式更新合并订单编辑草稿字段。
  const updateEditingOrder = useCallback(/* draftAction 合并订单编辑草稿字段。 */ (patch: Partial<Order>) => {
    setEditingOrder(/* currentDraft 当前订单编辑草稿。 */ current => current ? { ...current, ...patch } : current);
  }, []);

  // handleSaveEdit 保存当前订单编辑草稿并刷新列表。
  const handleSaveEdit = useCallback(/* saveEditAction 保存订单编辑草稿。 */ async () => {
    if (!editingOrder?.order_id) return;
    try {
      // updateData 保存映射到订单更新接口的字段。
      const updateData: Partial<Order> = {};
      if (editingOrder.status !== undefined) updateData.order_status = editingOrder.status;
      if (editingOrder.buyer_id !== undefined) updateData.buyer_id = editingOrder.buyer_id;
      if (editingOrder.amount !== undefined) updateData.amount = editingOrder.amount;
      if (editingOrder.receiver_name !== undefined) updateData.receiver_name = editingOrder.receiver_name;
      if (editingOrder.receiver_phone !== undefined) updateData.receiver_phone = editingOrder.receiver_phone;
      if (editingOrder.receiver_address !== undefined) updateData.receiver_address = editingOrder.receiver_address;
      if (editingOrder.item_id !== undefined) updateData.item_id = editingOrder.item_id;
      if (editingOrder.quantity !== undefined) updateData.quantity = editingOrder.quantity;
      if (editingOrder.item_title !== undefined) updateData.item_title = editingOrder.item_title;

      await updateOrder(editingOrder.order_id, updateData);
      setShowEditModal(false);
      setEditingOrder(null);
      await loadOrders();
    } catch (/* error 表示订单编辑请求异常。 */ error: unknown) {
      console.error('更新订单失败:', error);
      alert('更新失败，请重试');
    }
  }, [editingOrder, loadOrders]);

  // handleSyncSingle 同步或强制获取指定订单的最新详情并刷新列表。
  // forced 为真表示用户在界面上确认跳过本地账号刷新间隔；请求发出前先提示等待原因，避免按钮转圈期间没有任何说明。
  const handleSyncSingle = useCallback(/* singleSyncAction 执行单笔订单同步或强制获取。 */ async (orderId: string, forced = false) => {
    setSyncingOrderId(orderId);
    setSyncNotice(forced ? '正在强制获取最新订单详情（跳过本地账号刷新间隔）…' : '正在同步订单详情；若该账号刚刷新过，需等待账号刷新间隔…');
    try {
      // result 保存单笔订单同步接口响应，含服务端上报的限流等待时长。
      const result = await syncSingleOrder(orderId, { force: forced });
      setSyncNotice(formatSingleSyncResult(result, forced ? 'force' : 'sync'));
      if (result.success) {
        await loadOrders();
      }
    } catch (/* error 表示单笔订单同步请求异常；平台风控会以 429 错误码返回。 */ error: unknown) {
      console.error('同步订单失败:', error);
      // message 优先使用服务端统一错误说明，保留“平台要求完成风控验证”等可操作信息。
      const message = orderSyncErrorMessage(error, '同步失败，请重试');
      setSyncNotice(message);
    } finally {
      setSyncingOrderId(null);
    }
  }, [loadOrders]);

  // handleForceFetchDetail 在用户明确确认后强制获取订单详情；确认提示说明该操作会跳过本地限流并提高平台风控概率。
  const handleForceFetchDetail = useCallback(/* forceFetchAction 经用户确认后强制获取订单最新详情。 */ async (orderId: string) => {
    if (!confirm('强制获取会跳过本地账号刷新间隔，立即访问闲鱼平台。\n频繁使用可能触发平台风控，是否继续？')) return;
    await handleSyncSingle(orderId, true);
  }, [handleSyncSingle]);

  // handleDelete 删除指定订单并在当前页为空时回退页码。
  const handleDelete = useCallback(/* deleteAction 删除订单并处理分页回退。 */ async (orderId: string) => {
    if (!confirm('确认删除该订单吗？删除后无法恢复。')) return;
    // generation 是当前页面本次删除的唯一代次，旧结果不能作用于新页面。
    const generation = ++deleteGeneration.current;
    setDeletingOrderId(orderId);
    try {
      await deleteOrder(orderId);
      if (generation !== deleteGeneration.current) return;
      if (orders.length === 1 && page > 1) {
        setPage(/* currentPage 当前订单页码。 */ current => Math.max(1, current - 1));
      } else {
        await loadOrders();
      }
    } catch (/* error 表示订单删除请求异常。 */ error: unknown) {
      if (generation !== deleteGeneration.current) return;
      console.error('删除订单失败:', error);
      alert(orderErrorMessage(error, '删除失败，请重试'));
      await loadOrders();
    } finally {
      if (generation === deleteGeneration.current) setDeletingOrderId(null);
    }
  }, [loadOrders, orders.length, page, setPage]);

  // closeDetailModal 关闭订单详情弹窗。
  const closeDetailModal = useCallback(/* closeDetailAction 关闭订单详情弹窗。 */ () => setShowDetailModal(false), []);
  // closeEditModal 关闭订单编辑弹窗。
  const closeEditModal = useCallback(/* closeEditAction 关闭订单编辑弹窗。 */ () => setShowEditModal(false), []);
  // closeShipModal 关闭订单发货弹窗并清理结果。
  const closeShipModal = useCallback(/* closeShipAction 关闭订单发货弹窗。 */ () => {
    shipGeneration.current += 1;
    setShowShipModal(false);
    setShipResult(null);
  }, []);

  return {
    showDetailModal,
    selectedOrder,
    showEditModal,
    editingOrder,
    showShipModal,
    shipOrderId,
    shipLoading,
    shipResult,
    syncingOrderId,
    syncStage,
    syncLoading,
    syncJobId,
    syncChecking,
    checkSyncStatus,
    syncNotice,
    setSyncNotice,
    deletingOrderId,
    handleSync,
    handleShip,
    executeShip,
    handleViewDetail,
    handleEdit,
    handleSaveEdit,
    updateEditingOrder,
    handleSyncSingle,
    handleForceFetchDetail,
    handleDelete,
    closeDetailModal,
    closeEditModal,
    closeShipModal,
  };
};
