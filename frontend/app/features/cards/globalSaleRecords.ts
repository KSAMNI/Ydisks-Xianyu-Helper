import { useCallback, useEffect, useRef, useState } from 'react';
import { downloadBlob } from '../../../shared/browser/download';
import { exportAllCardSaleRecords, getAllCardSaleRecords } from './api';
import type { CardSalePage, CardSaleStatus, GlobalCardSaleExportQuery, GlobalCardSaleQuery } from './models';

// defaultGlobalSaleQuery 是打开全局卡密溯源台账弹窗时的初始查询条件：不限定筛选词与维度，第一页，每页 20 条。
const defaultGlobalSaleQuery: GlobalCardSaleQuery = {
  cardId: undefined,
  accountId: '',
  status: '',
  orderId: '',
  buyerId: '',
  search: '',
  page: 1,
  pageSize: 20,
};

// formatErrorText 把请求失败原因转换为可展示的中文提示，不把敏感明文或未知原始对象暴露到界面。
const formatErrorText = (
  // failure 是请求抛出的原始异常对象。
  failure: unknown,
  // fallback 是异常缺少可读 message 时的兜底中文说明。
  fallback: string,
): string => (failure instanceof Error && failure.message ? failure.message : fallback);

// GlobalCardSaleRecordsResult 暴露全局卡密售出台账的分页数据、加载态、筛选方法与重载动作。
export interface GlobalCardSaleRecordsResult {
  // page 是最近一次成功加载的一页台账记录；首次加载完成前或关闭卸载后为 null。
  page: CardSalePage | null;
  // query 是当前生效的全局筛选与分页条件。
  query: GlobalCardSaleQuery;
  // loading 表示当前台账查询是否仍在进行中。
  loading: boolean;
  // error 是最近一次台账查询失败的提示；成功或重新发起查询后清空。
  error: string | null;
  // setStatus 切换售出状态筛选并回到第一页。
  setStatus: (status: CardSaleStatus | '') => void;
  // applySearch 应用全局搜索词并回到第一页。
  applySearch: (search: string) => void;
  // setCardId 按卡密组主键筛选并回到第一页；0 或 undefined 表示全部卡密组。
  setCardId: (cardId: number | undefined) => void;
  // setAccountId 按账号标识筛选并回到第一页。
  setAccountId: (accountId: string) => void;
  // setOrderId 按订单号精确筛选并回到第一页。
  setOrderId: (orderId: string) => void;
  // setBuyerId 按买家标识精确筛选并回到第一页。
  setBuyerId: (buyerId: string) => void;
  // resetFilters 清空全部筛选条件并回到第一页。
  resetFilters: () => void;
  // setPage 跳转到指定页码（最小为 1）。
  setPage: (page: number) => void;
  // reload 按当前筛选条件重新查询。
  reload: () => void;
}

// useGlobalCardSaleRecords 管理全站卡密售出台账的筛选、分页、请求取消与最新代次保护；卸载时中止请求并清空明文状态。
export const useGlobalCardSaleRecords = (): GlobalCardSaleRecordsResult => {
  // query 保存当前生效的全局检索条件与分页页码，属于瞬时 UI 状态。
  const [query, setQuery] = useState<GlobalCardSaleQuery>(defaultGlobalSaleQuery);
  // page 保存最近一次成功返回的售出台账数据，含卡密明文，仅在弹窗存活期间保留。
  const [page, setPageData] = useState<CardSalePage | null>(null);
  // loading 表示当前台账查询是否正在请求中。
  const [loading, setLoading] = useState(true);
  // error 保存最近一次台账查询失败的可展示说明。
  const [error, setError] = useState<string | null>(null);
  // reloadToken 递增时按原条件强制发起新查询。
  const [reloadToken, setReloadToken] = useState(0);
  // requestGeneration 递增标记每次请求代次，防止不响应 AbortSignal 的晚到响应覆盖新结果。
  const requestGeneration = useRef(0);

  useEffect(
    // 全局台账查询副作用：筛选条件或重载令牌变化时发起新请求，cleanup 取消旧请求并推进代次。
    () => {
      // generation 记录本次请求所属的唯一代次。
      const generation = ++requestGeneration.current;
      // controller 绑定本次请求的取消信号。
      const controller = new AbortController();
      setLoading(true);
      setError(null);
      getAllCardSaleRecords(query, controller.signal)
        .then(/* result 是本次查询返回的台账分页，仅当请求未取消且仍为最新代次时写入。 */ result => {
          if (!controller.signal.aborted && generation === requestGeneration.current) {
            setPageData(result);
          }
        })
        .catch(/* failure 是查询失败原因，已取消或过期请求的异常直接忽略。 */ failure => {
          if (!controller.signal.aborted && generation === requestGeneration.current) {
            setError(formatErrorText(failure, '加载全局售出台账失败'));
          }
        })
        .finally(/* 仅当当前请求仍为最新代次且未取消时结束加载态，避免旧请求提前关闭新请求的加载提示。 */ () => {
          if (!controller.signal.aborted && generation === requestGeneration.current) {
            setLoading(false);
          }
        });
      // 清理函数在条件变化或弹窗卸载时中止旧请求并使旧代次失效。
      return /* cleanup 取消未完成的全局台账请求。 */ () => {
        requestGeneration.current += 1;
        controller.abort();
      };
    },
    [query, reloadToken],
  );

  useEffect(
    // 卸载安全清理副作用：弹窗关闭卸载时清空内存中的卡密明文分页状态。
    () => /* cleanup 在组件卸载时清空敏感售出记录引用。 */ () => {
      setPageData(null);
    },
    [],
  );

  // setStatus 切换状态筛选并重置页码为第一页。
  const setStatus = useCallback(
    /* status 是目标状态筛选值。 */ (status: CardSaleStatus | '') =>
      setQuery(/* previous 是更新前的查询条件。 */ previous => ({ ...previous, status, page: 1 })),
    [],
  );

  // applySearch 应用裁剪空白后的全局搜索词并重置到第一页。
  const applySearch = useCallback(
    /* search 是用户提交的全局检索词。 */ (search: string) =>
      setQuery(/* previous 是更新前的查询条件。 */ previous => ({ ...previous, search: search.trim(), page: 1 })),
    [],
  );

  // setCardId 更新卡密组主键筛选并回到第一页。
  const setCardId = useCallback(
    /* cardId 是目标卡密组主键，0 或 undefined 表示不限。 */ (cardId: number | undefined) =>
      setQuery(/* previous 是更新前的查询条件。 */ previous => ({
        ...previous,
        cardId: cardId && cardId > 0 ? cardId : undefined,
        page: 1,
      })),
    [],
  );

  // setAccountId 更新闲鱼账号筛选并回到第一页。
  const setAccountId = useCallback(
    /* accountId 是目标账号标识。 */ (accountId: string) =>
      setQuery(/* previous 是更新前的查询条件。 */ previous => ({ ...previous, accountId: accountId.trim(), page: 1 })),
    [],
  );

  // setOrderId 更新订单号精确筛选并回到第一页。
  const setOrderId = useCallback(
    /* orderId 是目标平台订单号。 */ (orderId: string) =>
      setQuery(/* previous 是更新前的查询条件。 */ previous => ({ ...previous, orderId: orderId.trim(), page: 1 })),
    [],
  );

  // setBuyerId 更新买家标识精确筛选并回到第一页。
  const setBuyerId = useCallback(
    /* buyerId 是目标买家标识。 */ (buyerId: string) =>
      setQuery(/* previous 是更新前的查询条件。 */ previous => ({ ...previous, buyerId: buyerId.trim(), page: 1 })),
    [],
  );

  // resetFilters 恢复全部筛选条件为初始空状态并回到第一页。
  const resetFilters = useCallback(
    /* 重置全部全局台账筛选条件。 */ () => setQuery(defaultGlobalSaleQuery),
    [],
  );

  // setPage 跳转页码并保证页码不小于 1。
  const setPage = useCallback(
    /* next 是目标页码。 */ (next: number) =>
      setQuery(/* previous 是更新前的查询条件。 */ previous => ({ ...previous, page: Math.max(1, next) })),
    [],
  );

  // reload 递增令牌强制按当前筛选条件重新查询。
  const reload = useCallback(
    /* 递增重载令牌触发重新请求。 */ () => setReloadToken(/* previous 是上一个重载令牌。 */ previous => previous + 1),
    [],
  );

  return {
    page,
    query,
    loading,
    error,
    setStatus,
    applySearch,
    setCardId,
    setAccountId,
    setOrderId,
    setBuyerId,
    resetFilters,
    setPage,
    reload,
  };
};

// GlobalCardSaleExportResult 暴露全局售出台账 CSV 导出的进行态、错误提示与触发方法。
export interface GlobalCardSaleExportResult {
  // exporting 表示当前是否正在导出全局台账 CSV。
  exporting: boolean;
  // exportError 是最近一次导出失败的提示；成功或重新导出后清空。
  exportError: string | null;
  // runExport 按指定筛选条件请求并触发浏览器下载 CSV。
  runExport: (query: GlobalCardSaleExportQuery) => Promise<void>;
}

// useGlobalCardSaleExport 管理全站卡密售出台账 CSV 导出，防重复触发且在卸载时中止导出并阻止晚到下载。
export const useGlobalCardSaleExport = (): GlobalCardSaleExportResult => {
  // exporting 保存全局导出进行态，用于禁用按钮。
  const [exporting, setExporting] = useState(false);
  // exportError 保存最近一次全局导出失败说明。
  const [exportError, setExportError] = useState<string | null>(null);
  // activeController 保存当前在途导出请求的取消控制器，卸载时中止。
  const activeController = useRef<AbortController | null>(null);
  // exportGeneration 隔离卸载或重新发起后的旧导出响应。
  const exportGeneration = useRef(0);

  useEffect(
    // 卸载清理副作用：弹窗关闭时中止在途导出请求并推进代次，避免卸载后弹出下载。
    () => /* cleanup 中止进行中的全局导出请求。 */ () => {
      exportGeneration.current += 1;
      activeController.current?.abort();
      activeController.current = null;
    },
    [],
  );

  // runExport 按筛选条件请求 CSV 文件并触发浏览器保存，在途期间忽略重复点击。
  const runExport = useCallback(/* 执行全局卡密售出台账 CSV 导出。 */ async (
    // query 是不含分页参数的全局筛选条件。
    query: GlobalCardSaleExportQuery,
  ) => {
    if (activeController.current) return;
    // generation 记录本次导出请求的唯一代次。
    const generation = ++exportGeneration.current;
    // controller 绑定本次导出请求的取消信号。
    const controller = new AbortController();
    activeController.current = controller;
    setExporting(true);
    setExportError(null);
    try {
      // file 是服务端返回的 CSV 文件与建议文件名。
      const file = await exportAllCardSaleRecords(query, controller.signal);
      if (!controller.signal.aborted && generation === exportGeneration.current) {
        downloadBlob(file.blob, file.filename);
      }
    } catch (failure /* failure 是全局台账导出失败原因。 */) {
      if (!controller.signal.aborted && generation === exportGeneration.current) {
        setExportError(formatErrorText(failure, '导出全局台账失败'));
      }
    } finally {
      if (activeController.current === controller) {
        activeController.current = null;
      }
      if (!controller.signal.aborted && generation === exportGeneration.current) {
        setExporting(false);
      }
    }
  }, []);

  return { exporting, exportError, runExport };
};
