import { useCallback, useEffect, useRef, useState } from 'react';
import { searchConversationMessages } from './api';
import type { ChatMessage } from './models';
import { isChatAbortError } from './state';

/** UseConversationSearchOptions 配置会话内消息搜索 Hook 的目标会话与锚点定位回调。 */
export interface UseConversationSearchOptions {
  /** accountID 是当前打开会话归属的闲鱼账号标识。 */
  accountID: string;
  /** chatID 是当前打开的聊天会话标识。 */
  chatID: string;
  /** onLocateMessage 在命中结果确定或切换上下条时通知聊天页按消息主键加载上下文并高亮。 */
  onLocateMessage: (messageID: number) => void;
  /** debounceMs 是输入防抖时长（毫秒），默认 300ms。 */
  debounceMs?: number;
}

/** UseConversationSearchResult 描述会内消息搜索栏的状态与导航动作。 */
export interface UseConversationSearchResult {
  /** open 表示会内搜索栏当前是否展开。 */
  open: boolean;
  /** openSearch 展开会内搜索栏。 */
  openSearch: () => void;
  /** closeSearch 收起会内搜索栏并取消在途请求、清空命中状态。 */
  closeSearch: () => void;
  /** toggleSearch 切换会内搜索栏展开或收起状态。 */
  toggleSearch: () => void;
  /** query 保存会内搜索输入框当前关键词（表单状态）。 */
  query: string;
  /** setQuery 更新会内搜索关键词。 */
  setQuery: (value: string) => void;
  /** matches 保存当前会话命中的消息列表（服务端数据）。 */
  matches: ChatMessage[];
  /** activeIndex 是当前聚焦命中的 0 基下标；无命中时为 -1。 */
  activeIndex: number;
  /** loading 表示会内搜索请求是否正在执行。 */
  loading: boolean;
  /** error 保存最近一次会内搜索失败原因；取消请求不写入错误。 */
  error: string;
  /** hasSearched 区分尚未检索与检索后零命中两种空态。 */
  hasSearched: boolean;
  /** submitSearch 在按下回车时立即执行检索；若关键词未变且已有命中则跳转到下一条。 */
  submitSearch: () => void;
  /** goNext 切换到下一条命中消息并触发锚点定位（循环回绕）。 */
  goNext: () => void;
  /** goPrev 切换到上一条命中消息并触发锚点定位（循环回绕）。 */
  goPrev: () => void;
}

/**
 * useConversationSearch 管理单个会话内的本地消息搜索、命中索引切换与请求取消隔离。
 * 切换账号、切换会话或关闭搜索栏时自动中止未完成请求并重置结果，防止旧会话命中高亮到新会话。
 */
export const useConversationSearch = ({
  // accountID 是当前会话所属闲鱼账号标识。
  accountID,
  // chatID 是当前会话标识。
  chatID,
  // onLocateMessage 用于将目标命中消息主键交给聊天页执行 around_message_id 定位。
  onLocateMessage,
  // debounceMs 是输入防抖延迟，默认 300 毫秒。
  debounceMs = 300,
}: UseConversationSearchOptions): UseConversationSearchResult => {
  // open 控制会内搜索条显示状态；setOpen 仅在当前会话内切换。
  const [open, setOpen] = useState(false);
  // query 保存会内搜索输入框文本；setQuery 响应用户输入。
  const [query, setQuery] = useState('');
  // matches 保存后端返回的命中消息数组；setMatches 仅由最新代次请求写入。
  const [matches, setMatches] = useState<ChatMessage[]>([]);
  // activeIndex 保存当前选中的命中下标；setActiveIndex 随搜索结果和上下翻页更新。
  const [activeIndex, setActiveIndex] = useState(-1);
  // loading 表示会内搜索是否进行中；setLoading 仅在最新代次结束时关闭。
  const [loading, setLoading] = useState(false);
  // error 保存会内搜索失败提示；setError 仅记录非取消错误。
  const [error, setError] = useState('');
  // hasSearched 标记当前关键词是否已完成过至少一次后端检索。
  const [hasSearched, setHasSearched] = useState(false);

  // generationRef 递增标识每次会内搜索请求代次，隔离晚到响应。
  const generationRef = useRef(0);
  // controllerRef 保存当前在途会内搜索请求的 AbortController。
  const controllerRef = useRef<AbortController | null>(null);
  // timerRef 保存尚未触发的会内搜索防抖定时器。
  const timerRef = useRef<number | null>(null);
  // lastSearchedQueryRef 记录已成功加载命中的关键词，供回车键直接跳下一条。
  const lastSearchedQueryRef = useRef('');
  // onLocateMessageRef 保存最新定位回调，避免回调引用变化导致不必要的重搜。
  const onLocateMessageRef = useRef(onLocateMessage);
  onLocateMessageRef.current = onLocateMessage;

  /** cancelPending 取消挂起的防抖定时器和在途会内搜索请求。 */
  const cancelPending = useCallback(/* 在关闭、切换会话、重新检索或卸载时清理外部副作用。 */ (): void => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    controllerRef.current?.abort();
    controllerRef.current = null;
  }, []);

  /** resetResults 清空当前会话的搜索命中与错误状态。 */
  const resetResults = useCallback(/* 用于空关键词、关闭搜索栏和会话切换。 */ (): void => {
    lastSearchedQueryRef.current = '';
    setMatches([]);
    setActiveIndex(-1);
    setLoading(false);
    setError('');
    setHasSearched(false);
  }, []);

  /** executeSearch 立即对当前会话发起受代次和取消信号保护的本地消息检索。 */
  const executeSearch = useCallback(/* keyword 是去除首尾空白后的非空搜索词。 */ (keyword: string): void => {
    if (!accountID || !chatID || !keyword) return;
    // generation 为本次检索分配唯一代次。
    const generation = ++generationRef.current;
    cancelPending();
    // controller 控制本次会内搜索请求的取消边界。
    const controller = new AbortController();
    controllerRef.current = controller;
    setLoading(true);
    setError('');
    void searchConversationMessages(
      { accountId: accountID, chatId: chatID, q: keyword, limit: 50 },
      { signal: controller.signal },
    )
      .then(/* hitMessages 是后端返回的本会话命中消息列表。 */ hitMessages => {
        if (generationRef.current !== generation || controller.signal.aborted) return;
        lastSearchedQueryRef.current = keyword;
        setMatches(hitMessages);
        setHasSearched(true);
        setError('');
        if (hitMessages.length > 0) {
          setActiveIndex(0);
          onLocateMessageRef.current(hitMessages[0].id);
        } else {
          setActiveIndex(-1);
        }
      })
      .catch(/* searchError 保存会内搜索失败原因；取消错误保持静默。 */ searchError => {
        if (generationRef.current !== generation || controller.signal.aborted || isChatAbortError(searchError)) return;
        setMatches([]);
        setActiveIndex(-1);
        setHasSearched(true);
        setError(searchError instanceof Error ? searchError.message : '搜索会话记录失败');
      })
      .finally(/* 仅当本次检索仍是最新代次时关闭加载状态。 */ () => {
        if (generationRef.current === generation && !controller.signal.aborted) {
          setLoading(false);
        }
      });
  }, [accountID, cancelPending, chatID]);

  useEffect(/* 切换账号或会话时取消旧会内搜索并收起搜索栏，防止旧命中跨会话定位。 */ () => {
    generationRef.current += 1;
    cancelPending();
    setOpen(false);
    setQuery('');
    resetResults();
  }, [accountID, cancelPending, chatID, resetResults]);

  useEffect(/* 会内搜索栏展开且关键词变化时按防抖执行本地搜索，清理阶段取消定时器与请求。 */ () => {
    if (!open) return undefined;
    // trimmed 是去除首尾空白后的当前搜索词。
    const trimmed = query.trim();
    if (!trimmed) {
      generationRef.current += 1;
      cancelPending();
      resetResults();
      return undefined;
    }
    if (!accountID || !chatID) return undefined;
    cancelPending();
    setLoading(true);
    setError('');
    timerRef.current = window.setTimeout(/* 防抖到期后执行会内搜索。 */ () => {
      timerRef.current = null;
      executeSearch(trimmed);
    }, debounceMs);
    return /* 关键词更新、收起搜索栏或卸载时取消挂起定时器和请求。 */ () => {
      cancelPending();
    };
  }, [accountID, cancelPending, chatID, debounceMs, executeSearch, open, query, resetResults]);

  useEffect(/* 组件卸载时递增代次并中止在途会内搜索请求。 */ () => /* cleanup 释放定时器与请求控制器。 */ () => {
    generationRef.current += 1;
    cancelPending();
  }, [cancelPending]);

  /** openSearch 展开当前会话的消息搜索栏。 */
  const openSearch = useCallback(/* 点击头部“搜记录”按钮时展开搜索条。 */ (): void => {
    if (!accountID || !chatID) return;
    setOpen(true);
  }, [accountID, chatID]);

  /** closeSearch 关闭会内搜索栏并清理搜索关键词与命中结果。 */
  const closeSearch = useCallback(/* 点击关闭按钮或按下 Escape 键时退出会内搜索。 */ (): void => {
    generationRef.current += 1;
    cancelPending();
    setOpen(false);
    setQuery('');
    resetResults();
  }, [cancelPending, resetResults]);

  /** toggleSearch 在展开与收起之间切换会内搜索栏。 */
  const toggleSearch = useCallback(/* 响应聊天头部“搜记录”按钮切换。 */ (): void => {
    if (open) {
      closeSearch();
    } else {
      openSearch();
    }
  }, [closeSearch, open, openSearch]);

  /** goNext 将命中游标移至下一条（到末尾回绕到首条）并触发锚点定位。 */
  const goNext = useCallback(/* 用户点击下一条命中按钮时触发。 */ (): void => {
    if (matches.length === 0) return;
    // nextIndex 是循环递增后的目标命中下标。
    const nextIndex = activeIndex < 0 ? 0 : (activeIndex + 1) % matches.length;
    setActiveIndex(nextIndex);
    onLocateMessageRef.current(matches[nextIndex].id);
  }, [activeIndex, matches]);

  /** goPrev 将命中游标移至上一条（到开头回绕到末条）并触发锚点定位。 */
  const goPrev = useCallback(/* 用户点击上一条命中按钮时触发。 */ (): void => {
    if (matches.length === 0) return;
    // prevIndex 是循环递减后的目标命中下标。
    const prevIndex = activeIndex <= 0 ? matches.length - 1 : activeIndex - 1;
    setActiveIndex(prevIndex);
    onLocateMessageRef.current(matches[prevIndex].id);
  }, [activeIndex, matches]);

  /** submitSearch 在回车提交时优先复用已有命中跳下一条，否则跳过防抖立即检索。 */
  const submitSearch = useCallback(/* 响应搜索输入框 Enter 键提交。 */ (): void => {
    // trimmed 是去除首尾空白后的当前关键词。
    const trimmed = query.trim();
    if (!trimmed) return;
    if (trimmed === lastSearchedQueryRef.current && matches.length > 0 && !loading) {
      goNext();
      return;
    }
    executeSearch(trimmed);
  }, [executeSearch, goNext, loading, matches.length, query]);

  return {
    open,
    openSearch,
    closeSearch,
    toggleSearch,
    query,
    setQuery,
    matches,
    activeIndex,
    loading,
    error,
    hasSearched,
    submitSearch,
    goNext,
    goPrev,
  };
};
