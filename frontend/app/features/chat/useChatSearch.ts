import { useCallback, useEffect, useRef, useState } from 'react';
import { searchChat } from './api';
import type { ChatMessageSearchHit, ChatSessionSearchHit } from './models';
import { isChatAbortError } from './state';

/** ChatAccountSearchScope 表示左侧全量本地搜索的账号范围：仅当前账号或跨全部账号。 */
export type ChatAccountSearchScope = 'current' | 'all';

/** HighlightSegment 表示关键词高亮拆分后的单个文本片段及其命中状态。 */
export interface HighlightSegment {
  /** 当前片段展示的纯文本内容。 */
  text: string;
  /** 当前片段是否命中搜索关键词。 */
  matched: boolean;
}

/** matchedFieldLabelMap 将后端返回的命中字段标识映射为界面展示的中文命中原因标签。 */
const matchedFieldLabelMap: Record<string, string> = {
  buyer_name: '昵称',
  buyer_id: '昵称',
  buyer_note: '备注',
  item_title: '商品',
  item_id: '商品',
  order: '订单',
  order_id: '订单',
  last_message: '最近消息',
};

/**
 * formatMatchedFieldLabels 将会话命中的原始字段名转换为去重后的中文命中原因标签列表。
 */
export const formatMatchedFieldLabels = (
  // fields 是后端返回的原始命中字段标识集合。
  fields: string[],
): string[] => {
  // labels 保存按首次出现顺序去重后的中文命中标签。
  const labels: string[] = [];
  for (const /* field 是当前待转换的原始命中字段名。 */ field of fields) {
    // label 是对应的中文标签；未知字段保留原值以便排查。
    const label = matchedFieldLabelMap[field] || field;
    if (label && !labels.includes(label)) labels.push(label);
  }
  return labels;
};

/**
 * buildMessageSnippet 围绕首次命中关键词的位置截取紧凑消息片段，避免长文本撑开侧边搜索列表。
 */
export const buildMessageSnippet = (
  // content 是原始消息正文文本。
  content: string,
  // keyword 是当前搜索关键词，用于定位截取中心。
  keyword: string,
  // radius 是关键词前后各自保留的字符数，默认 28 个字符。
  radius = 28,
): string => {
  // normalizedContent 将换行折叠为空格，确保单行/双行片段可读。
  const normalizedContent = content.replace(/\s+/g, ' ').trim();
  // trimmedKeyword 是去除首尾空白后的关键词。
  const trimmedKeyword = keyword.trim();
  if (!normalizedContent || !trimmedKeyword || normalizedContent.length <= radius * 2 + trimmedKeyword.length) {
    return normalizedContent;
  }
  // matchIndex 保存关键词在正文中的首次不区分大小写位置。
  const matchIndex = normalizedContent.toLowerCase().indexOf(trimmedKeyword.toLowerCase());
  if (matchIndex < 0) return `${normalizedContent.slice(0, radius * 2)}…`;
  // start 是片段截取起始下标。
  const start = Math.max(0, matchIndex - radius);
  // end 是片段截取结束下标。
  const end = Math.min(normalizedContent.length, matchIndex + trimmedKeyword.length + radius);
  // prefix 在左侧存在截断时补省略号。
  const prefix = start > 0 ? '…' : '';
  // suffix 在右侧存在截断时补省略号。
  const suffix = end < normalizedContent.length ? '…' : '';
  return `${prefix}${normalizedContent.slice(start, end)}${suffix}`;
};

/**
 * splitHighlightSegments 按不区分大小写的字面子串把文本拆分为普通片段与高亮片段，避免正则表达式注入问题。
 */
export const splitHighlightSegments = (
  // text 是待拆分的展示文本。
  text: string,
  // keyword 是需要高亮的搜索关键词。
  keyword: string,
): HighlightSegment[] => {
  // trimmedKeyword 是去除首尾空白后的关键词。
  const trimmedKeyword = keyword.trim();
  if (!text) return [];
  if (!trimmedKeyword) return [{ text, matched: false }];
  // lowerText 与 lowerKeyword 用于执行大小写无关的子串位置扫描。
  const lowerText = text.toLowerCase();
  // lowerKeyword 是规范化为小写的搜索关键词。
  const lowerKeyword = trimmedKeyword.toLowerCase();
  // segments 按顺序累积拆分后的文本片段。
  const segments: HighlightSegment[] = [];
  // cursor 指向当前尚未处理的原文起始下标。
  let cursor = 0;
  while (cursor < text.length) {
    // matchIndex 是从当前位置开始找到的下一处关键词下标。
    const matchIndex = lowerText.indexOf(lowerKeyword, cursor);
    if (matchIndex < 0) {
      segments.push({ text: text.slice(cursor), matched: false });
      break;
    }
    if (matchIndex > cursor) {
      segments.push({ text: text.slice(cursor, matchIndex), matched: false });
    }
    // nextCursor 指向本次命中结束后的下一字符下标。
    const nextCursor = matchIndex + trimmedKeyword.length;
    segments.push({ text: text.slice(matchIndex, nextCursor), matched: true });
    cursor = nextCursor;
  }
  return segments;
};

/** UseChatSearchOptions 配置左侧本地全量聊天搜索 Hook 的账号上下文与防抖时长。 */
export interface UseChatSearchOptions {
  /** activeAccountID 是当前选中的闲鱼账号标识；仅在“当前账号”范围下参与过滤。 */
  activeAccountID: string;
  /** debounceMs 是输入防抖延迟（毫秒），默认 300ms，避免每次按键都发出请求。 */
  debounceMs?: number;
}

/** UseChatSearchResult 是左侧本地全量聊天搜索 Hook 暴露的状态与控制动作。 */
export interface UseChatSearchResult {
  /** query 保存搜索框当前输入文本（表单状态）。 */
  query: string;
  /** setQuery 更新搜索框输入文本。 */
  setQuery: (value: string) => void;
  /** accountScope 控制检索仅限当前账号还是跨全部账号。 */
  accountScope: ChatAccountSearchScope;
  /** setAccountScope 切换搜索账号范围并按新范围重新检索。 */
  setAccountScope: (scope: ChatAccountSearchScope) => void;
  /** isSearching 表示当前是否处于非空关键词的本地搜索视图态。 */
  isSearching: boolean;
  /** loading 表示防抖等待或本地搜索请求是否正在进行。 */
  loading: boolean;
  /** error 保存最近一次本地搜索失败原因；取消请求不会写入错误。 */
  error: string;
  /** sessions 保存本次本地搜索命中的会话列表（服务端数据）。 */
  sessions: ChatSessionSearchHit[];
  /** messages 保存本次本地搜索命中的聊天记录列表（服务端数据）。 */
  messages: ChatMessageSearchHit[];
  /** clearSearch 清空关键词、取消挂起请求并恢复默认会话列表。 */
  clearSearch: () => void;
}

/**
 * useChatSearch 管理左侧栏 300ms 防抖的本地全量搜索状态。
 * 每次查询切换都通过 AbortController 取消旧请求并递增 generation，防止晚到响应覆盖新结果。
 */
export const useChatSearch = ({
  // activeAccountID 是当前选中的闲鱼账号标识。
  activeAccountID,
  // debounceMs 是搜索防抖时长，默认 300 毫秒。
  debounceMs = 300,
}: UseChatSearchOptions): UseChatSearchResult => {
  // query 保存输入框当前文本；setQuery 响应用户输入。
  const [query, setQuery] = useState('');
  // accountScope 保存搜索范围（当前账号或全部账号）；setAccountScope 切换范围。
  const [accountScope, setAccountScope] = useState<ChatAccountSearchScope>('current');
  // loading 表示本地搜索是否处于加载态；setLoading 只由当前代次请求更新。
  const [loading, setLoading] = useState(false);
  // error 保存本地搜索失败提示；setError 仅在最新代次发生非取消错误时写入。
  const [error, setError] = useState('');
  // sessions 保存命中的会话结果列表；setSessions 仅由最新代次响应更新。
  const [sessions, setSessions] = useState<ChatSessionSearchHit[]>([]);
  // messages 保存命中的消息结果列表；setMessages 仅由最新代次响应更新。
  const [messages, setMessages] = useState<ChatMessageSearchHit[]>([]);

  // generationRef 递增标记每次搜索任务代次，用于丢弃晚到响应。
  const generationRef = useRef(0);
  // controllerRef 保存当前在途本地搜索请求的取消控制器。
  const controllerRef = useRef<AbortController | null>(null);
  // timerRef 保存尚未触发的防抖定时器编号。
  const timerRef = useRef<number | null>(null);

  // trimmedQuery 是去除首尾空白后的有效搜索词。
  const trimmedQuery = query.trim();
  // isSearching 标记当前是否应展示搜索结果分组而非默认会话列表。
  const isSearching = trimmedQuery.length > 0;
  // scopedAccountID 在“全部账号”模式下保持空串，避免跨账号跳转命中项时重复触发搜索。
  const scopedAccountID = accountScope === 'current' ? activeAccountID : '';

  /** clearPendingSearch 立即取消尚未触发的防抖定时器和在途网络请求。 */
  const clearPendingSearch = useCallback(/* 供清空搜索、依赖变化和卸载清理共用。 */ (): void => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    controllerRef.current?.abort();
    controllerRef.current = null;
  }, []);

  /** clearSearch 清空搜索词并立即回到正常会话列表状态。 */
  const clearSearch = useCallback(/* 用户点击清空按钮或退出搜索态时调用。 */ (): void => {
    generationRef.current += 1;
    clearPendingSearch();
    setQuery('');
    setLoading(false);
    setError('');
    setSessions([]);
    setMessages([]);
  }, [clearPendingSearch]);

  useEffect(/* 监听关键词与账号范围变化，按 300ms 防抖执行本地全量搜索，并在清理阶段取消旧定时器和请求。 */ () => {
    // generation 为本次搜索副作用分配唯一代次，防止旧请求晚到覆盖状态。
    const generation = ++generationRef.current;
    clearPendingSearch();

    if (!trimmedQuery) {
      setLoading(false);
      setError('');
      setSessions([]);
      setMessages([]);
      return undefined;
    }

    if (accountScope === 'current' && !scopedAccountID) {
      setLoading(false);
      setError('');
      setSessions([]);
      setMessages([]);
      return undefined;
    }

    setLoading(true);
    setError('');

    timerRef.current = window.setTimeout(/* 防抖到期后发起受 AbortController 与 generation 保护的本地搜索。 */ () => {
      timerRef.current = null;
      if (generationRef.current !== generation) return;
      // controller 控制本次本地搜索请求的取消生命周期。
      const controller = new AbortController();
      controllerRef.current = controller;
      void searchChat(
        {
          q: trimmedQuery,
          accountId: scopedAccountID || undefined,
          scope: 'all',
          limit: 30,
        },
        { signal: controller.signal },
      )
        .then(/* result 保存本地搜索接口返回的会话与消息命中分组。 */ result => {
          if (generationRef.current !== generation || controller.signal.aborted) return;
          setSessions(result.sessions);
          setMessages(result.messages);
          setError('');
        })
        .catch(/* searchError 保存本地搜索请求失败原因；主动取消不向用户报错。 */ searchError => {
          if (generationRef.current !== generation || controller.signal.aborted || isChatAbortError(searchError)) return;
          setSessions([]);
          setMessages([]);
          setError(searchError instanceof Error ? searchError.message : '搜索本地聊天记录失败');
        })
        .finally(/* 仅当本次请求仍为最新代次时结束加载指示。 */ () => {
          if (generationRef.current === generation && !controller.signal.aborted) {
            setLoading(false);
          }
        });
    }, debounceMs);

    return /* 依赖变更或组件卸载时推进代次并中止挂起定时器和请求。 */ () => {
      generationRef.current += 1;
      clearPendingSearch();
    };
  }, [accountScope, clearPendingSearch, debounceMs, scopedAccountID, trimmedQuery]);

  return {
    query,
    setQuery,
    accountScope,
    setAccountScope,
    isSearching,
    loading,
    error,
    sessions,
    messages,
    clearSearch,
  };
};
