import { useEffect, useRef, useState } from 'react';
import { clearUrlSearchParams, readUrlSearchParam } from '../../../shared/browser/navigation';
import { searchChat } from './api';
import type { AccountDetail, ChatSession } from './models';
import { isChatAbortError } from './state';
import type { SessionsByAccount } from './types';

/** deepLinkParamKeys 列出聊天页消费完成后需要从浏览器地址栏清理的一次性深链查询参数。 */
const deepLinkParamKeys = ['account_id', 'chat_id', 'buyer_id'];

/** UseChatDeepLinkOptions 提供聊天页消费 URL 溯源深链所需的账号列表、已加载会话与导航动作。 */
export interface UseChatDeepLinkOptions {
  /** loading 表示聊天初始账号与首页会话是否仍在加载中；加载完成前暂缓消费深链。 */
  loading: boolean;
  /** accounts 是当前登录用户已启用的闲鱼账号列表。 */
  accounts: AccountDetail[];
  /** activeAccountID 是当前聊天页选中的账号标识。 */
  activeAccountID: string;
  /** sessionsByAccount 是按账号缓存的已加载会话映射，用于优先做零请求本地匹配。 */
  sessionsByAccount: SessionsByAccount;
  /** setActiveAccountID 用于在仅提供账号或未找到对应会话时切换到目标账号。 */
  setActiveAccountID: (accountID: string) => void;
  /** openConversation 将目标会话合并到列表并切换到对应账号与会话。 */
  openConversation: (
    accountID: string,
    chatID: string,
    options?: {
      /** session 是已知的会话摘要，传入后立即合并到目标账号会话列表中。 */
      session?: ChatSession;
      /** aroundMessageID 是可选的消息主键锚点。 */
      aroundMessageID?: number;
    },
  ) => void;
}

/**
 * findLocalSessionByBuyer 在已加载的本地会话缓存中按 buyer_id 定位会话。
 * 优先在指定账号或当前账号中查找，避免误跨账号选中同名或关联会话。
 */
const findLocalSessionByBuyer = (
  // sessionsByAccount 是按账号分组的已加载会话映射。
  sessionsByAccount: SessionsByAccount,
  // buyerID 是深链传入的目标买家平台标识。
  buyerID: string,
  // preferredAccountID 是深链指定的目标账号；空串时按当前账号优先再遍历其他账号。
  preferredAccountID: string,
  // activeAccountID 是聊天页当前活跃账号。
  activeAccountID: string,
): ChatSession | undefined => {
  // matchesBuyer 判断单条会话是否对应目标买家。
  const matchesBuyer = (/* session 是待检查的本地会话摘要。 */ session: ChatSession): boolean => (
    session.buyer_user_id === buyerID || session.peer_user_id === buyerID
  );
  if (preferredAccountID) {
    return (sessionsByAccount[preferredAccountID] || []).find(matchesBuyer);
  }
  if (activeAccountID) {
    // activeMatch 优先返回当前活跃账号下的匹配会话。
    const activeMatch = (sessionsByAccount[activeAccountID] || []).find(matchesBuyer);
    if (activeMatch) return activeMatch;
  }
  for (const /* sessions 是当前遍历账号的本地会话列表。 */ sessions of Object.values(sessionsByAccount)) {
    // matched 是在其他已加载账号中找到的目标买家会话。
    const matched = sessions.find(matchesBuyer);
    if (matched) return matched;
  }
  return undefined;
};

/**
 * findLocalSessionByChat 在已加载的本地会话缓存中按 chat_id 定位会话摘要。
 */
const findLocalSessionByChat = (
  // sessionsByAccount 是按账号分组的已加载会话映射。
  sessionsByAccount: SessionsByAccount,
  // chatID 是深链指定的目标会话标识。
  chatID: string,
  // preferredAccountID 是深链指定的账号标识；为空时扫描全部已加载账号。
  preferredAccountID: string,
): ChatSession | undefined => {
  if (preferredAccountID) {
    return (sessionsByAccount[preferredAccountID] || []).find(/* session 是待匹配 chat_id 的会话摘要。 */ session => session.chat_id === chatID);
  }
  for (const /* sessions 是当前遍历账号的本地会话列表。 */ sessions of Object.values(sessionsByAccount)) {
    // matched 是按 chat_id 找到的会话摘要。
    const matched = sessions.find(/* session 是待匹配 chat_id 的会话摘要。 */ session => session.chat_id === chatID);
    if (matched) return matched;
  }
  return undefined;
};

/**
 * useChatDeepLink 监听初始加载完成与浏览器 popstate 事件，消费 ?account_id=&chat_id=&buyer_id= 深链参数。
 * 仅指定 buyer_id 且当前页未加载到对应会话时，自动调用本地 searchChat(scope='sessions') 定位会话并在消费后清理地址栏参数。
 */
export const useChatDeepLink = ({
  // loading 表示初始聊天数据是否加载中。
  loading,
  // accounts 是已启用账号列表。
  accounts,
  // activeAccountID 是当前选中的闲鱼账号标识。
  activeAccountID,
  // sessionsByAccount 是按账号分组的本地会话缓存。
  sessionsByAccount,
  // setActiveAccountID 用于切换账号。
  setActiveAccountID,
  // openConversation 用于跨账号或同账号打开指定会话。
  openConversation,
}: UseChatDeepLinkOptions): void => {
  // locationTick 在每次浏览器 popstate 发生时递增，以重新触发深链参数消费。
  const [locationTick, setLocationTick] = useState(0);
  // generationRef 隔离连续跨页跳转产生的旧异步 buyer_id 搜索响应。
  const generationRef = useRef(0);
  // controllerRef 保存当前异步深链搜索请求的取消控制器。
  const controllerRef = useRef<AbortController | null>(null);
  // sessionsRef 保存最新会话缓存，避免普通实时消息更新重复触发深链副作用。
  const sessionsRef = useRef(sessionsByAccount);
  sessionsRef.current = sessionsByAccount;
  // activeAccountRef 保存最新选中账号，供异步回落逻辑读取。
  const activeAccountRef = useRef(activeAccountID);
  activeAccountRef.current = activeAccountID;
  // openConversationRef 保存最新会话打开回调。
  const openConversationRef = useRef(openConversation);
  openConversationRef.current = openConversation;
  // setActiveAccountIDRef 保存最新账号切换回调。
  const setActiveAccountIDRef = useRef(setActiveAccountID);
  setActiveAccountIDRef.current = setActiveAccountID;

  useEffect(/* 监听浏览器 popstate，确保留在聊天页时跨页溯源跳转也能再次消费新查询参数。 */ () => {
    /** handlePopState 递增地址变更计数，驱动深链消费副作用重新运行。 */
    const handlePopState = (): void => {
      setLocationTick(/* current 递增版本号触发深链检查。 */ current => current + 1);
    };
    window.addEventListener('popstate', handlePopState);
    return /* 组件卸载时移除 popstate 监听。 */ () => window.removeEventListener('popstate', handlePopState);
  }, []);

  useEffect(/* 在聊天页数据就绪或地址参数变化时消费 account_id、chat_id、buyer_id 深链并清理查询串。 */ () => {
    if (loading || accounts.length === 0) return undefined;
    // accountID、chatID、buyerID 是从浏览器地址栏读取的一次性溯源定位参数。
    const accountID = readUrlSearchParam('account_id');
    // chatID 是深链直接指定的会话标识。
    const chatID = readUrlSearchParam('chat_id');
    // buyerID 是深链指定的买家平台标识。
    const buyerID = readUrlSearchParam('buyer_id');
    if (!accountID && !chatID && !buyerID) return undefined;

    // generation 为本次深链消费分配唯一代次，并中止可能未完成的旧异步定位请求。
    const generation = ++generationRef.current;
    controllerRef.current?.abort();
    controllerRef.current = null;

    // validAccountID 仅在深链账号属于当前启用账号集合时采用，避免切换到无效账号。
    const validAccountID = accountID && accounts.some(/* account 是当前已启用的账号摘要。 */ account => account.id === accountID)
      ? accountID
      : '';

    if (chatID) {
      // localSession 尝试从当前已加载会话中找回完整摘要。
      const localSession = findLocalSessionByChat(sessionsRef.current, chatID, validAccountID);
      // targetAccountID 优先取深链有效账号，其次取命中会话所属账号，最后回落到当前或首个账号。
      const targetAccountID = validAccountID || localSession?.account_id || activeAccountRef.current || accounts[0]?.id || '';
      if (targetAccountID) {
        openConversationRef.current(targetAccountID, chatID, { session: localSession });
      }
      clearUrlSearchParams(deepLinkParamKeys);
      return undefined;
    }

    if (buyerID) {
      // localBuyerSession 先在当前已加载的会话列表中执行零请求匹配。
      const localBuyerSession = findLocalSessionByBuyer(sessionsRef.current, buyerID, validAccountID, activeAccountRef.current);
      if (localBuyerSession) {
        openConversationRef.current(localBuyerSession.account_id, localBuyerSession.chat_id, { session: localBuyerSession });
        clearUrlSearchParams(deepLinkParamKeys);
        return undefined;
      }

      // controller 控制本地会话补查请求的取消生命周期。
      const controller = new AbortController();
      controllerRef.current = controller;
      void searchChat(
        {
          q: buyerID,
          accountId: validAccountID || undefined,
          scope: 'sessions',
          limit: 20,
        },
        { signal: controller.signal },
      )
        .then(/* result 保存后端本地会话检索返回的命中列表。 */ result => {
          if (generationRef.current !== generation || controller.signal.aborted) return;
          // exactHit 优先匹配买家标识或对端标识完全一致的会话。
          const exactHit = result.sessions.find(/* hit 是本地搜索返回的单条会话命中。 */ hit => (
            hit.session.buyer_user_id === buyerID || hit.session.peer_user_id === buyerID
          ));
          // targetSession 在无精确命中时回落到首位会话命中。
          const targetSession = exactHit?.session || result.sessions[0]?.session;
          if (targetSession) {
            openConversationRef.current(targetSession.account_id, targetSession.chat_id, { session: targetSession });
          } else if (validAccountID) {
            setActiveAccountIDRef.current(validAccountID);
          }
          clearUrlSearchParams(deepLinkParamKeys);
        })
        .catch(/* searchError 保存深链买家检索失败原因；主动取消不清理地址栏以保留最新导航。 */ searchError => {
          if (generationRef.current !== generation || controller.signal.aborted || isChatAbortError(searchError)) return;
          if (validAccountID) {
            setActiveAccountIDRef.current(validAccountID);
          }
          clearUrlSearchParams(deepLinkParamKeys);
        });

      return /* 后续深链变化或组件卸载时中止旧 buyer_id 补查请求。 */ () => {
        generationRef.current += 1;
        controller.abort();
      };
    }

    if (validAccountID) {
      setActiveAccountIDRef.current(validAccountID);
    }
    clearUrlSearchParams(deepLinkParamKeys);
    return undefined;
  }, [accounts, loading, locationTick]);
};
