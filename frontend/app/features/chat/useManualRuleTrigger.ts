import { useCallback,useEffect,useRef,useState } from 'react';
import { getManualTriggerRules,runAutomationRuleManually } from './api';
import type { ManualTriggerRule } from './models';
import { isChatAbortError,isCurrentChatRequest } from './state';

/** UseManualRuleTriggerOptions 描述聊天内手动触发对话框依赖的当前账号。 */
export interface UseManualRuleTriggerOptions {
  /** open 控制对话框是否可见；关闭时会取消规则加载与执行请求。 */
  open: boolean;
  /** accountID 是当前会话所属闲鱼账号标识，规则列表按该账号过滤。 */
  accountID: string;
}

/** UseManualRuleTriggerResult 暴露订单号输入、规则选择、二次确认执行与结果提示状态。 */
export interface UseManualRuleTriggerResult {
  /** orderID 是操作者填写的订单号，人工触发必须由后端复核订单归属。 */
  orderID: string;
  /** rules 是当前账号已启用且允许人工触发的规则集合。 */
  rules: ManualTriggerRule[];
  /** selectedRuleID 是当前选中的规则主键；零表示尚未选择。 */
  selectedRuleID: number;
  /** loading 表示规则列表是否仍在加载。 */
  loading: boolean;
  /** running 表示人工触发请求是否正在执行。 */
  running: boolean;
  /** notice 保存成功结果提示，例如“已发送 2 条”。 */
  notice: string;
  /** error 保存失败原因，直接使用后端统一错误说明。 */
  error: string;
  /** canSubmit 表示订单号非空、已选择规则且当前没有执行中的请求。 */
  canSubmit: boolean;
  /** setOrderID 只更新订单号输入，不触发任何请求。 */
  setOrderID: React.Dispatch<React.SetStateAction<string>>;
  /** selectRule 记录操作者选择的规则，等待二次确认执行。 */
  selectRule: (ruleID: number) => void;
  /** run 提交当前订单号与已选规则的二次确认执行。 */
  run: () => Promise<void>;
}

/** useManualRuleTrigger 管理手动触发对话框的规则加载、取消、输入校验与执行结果。 */
export const useManualRuleTrigger = (options: UseManualRuleTriggerOptions): UseManualRuleTriggerResult => {
  // open 与 accountID 是当前渲染拥有的对话框上下文；关闭回调由对话框自身持有，Hook 不再重复依赖。
  const { open, accountID } = options;
  // orderID 保存操作者填写的订单号输入原文。
  const [orderID, setOrderID] = useState('');
  // rules 保存当前账号已启用且允许人工触发的规则。
  const [rules, setRules] = useState<ManualTriggerRule[]>([]);
  // selectedRuleID 保存当前选中的规则主键；零表示尚未选择。
  const [selectedRuleID, setSelectedRuleID] = useState(0);
  // loading 表示规则列表请求是否进行中。
  const [loading, setLoading] = useState(false);
  // running 表示人工触发请求是否进行中，期间禁用重复提交。
  const [running, setRunning] = useState(false);
  // notice 保存最近一次成功结果提示。
  const [notice, setNotice] = useState('');
  // error 保存最近一次失败原因。
  const [error, setError] = useState('');
  // listSequence 隔离账号切换或重新打开产生的旧规则列表响应。
  const listSequence = useRef(0);
  // listController 保存当前规则列表请求控制器。
  const listController = useRef<AbortController | null>(null);
  // runSequence 隔离关闭对话框后返回的旧执行响应。
  const runSequence = useRef(0);
  // runController 保存当前人工触发请求控制器。
  const runController = useRef<AbortController | null>(null);

  useEffect(/* 当前副作用在打开或账号变化时加载规则，并取消旧账号的请求。 */ () => {
    listController.current?.abort();
    // sequence 是当前规则列表请求代次。
    const sequence = ++listSequence.current;
    setSelectedRuleID(0);
    setNotice('');
    setError('');
    if (!open || !accountID) {
      setRules([]);
      setLoading(false);
      return;
    }
    // controller 负责取消当前账号的规则列表查询。
    const controller = new AbortController();
    listController.current = controller;
    setRules([]);
    setLoading(true);
    /** loadRules 执行当前账号的已启用规则查询。 */
    const loadRules = async (): Promise<void> => {
      try {
        // result 是当前账号可人工触发的规则集合。
        const result = await getManualTriggerRules(accountID, { signal: controller.signal });
        if (!isCurrentChatRequest(listSequence.current, sequence, controller.signal)) return;
        setRules(result);
      } catch (/* requestError 是规则列表查询失败原因。 */ requestError) {
        if (isCurrentChatRequest(listSequence.current, sequence, controller.signal) && !isChatAbortError(requestError)) {
          setError(requestError instanceof Error ? requestError.message : '自动化规则加载失败');
        }
      } finally {
        if (isCurrentChatRequest(listSequence.current, sequence, controller.signal)) setLoading(false);
      }
    };
    void loadRules();
    return /* cleanup 取消失去对话框所有权的规则列表查询。 */ () => controller.abort();
  }, [accountID, open]);

  useEffect(/* 当前副作用在关闭或账号切换时取消未完成执行，防止旧账号结果回写。 */ () => {
    setRunning(false);
    return /* cleanup 取消失去对话框所有权的执行请求，并使忽略 AbortSignal 的旧 Promise 失效。 */ () => {
      runController.current?.abort();
      ++runSequence.current;
    };
  }, [accountID, open]);

  /** 切换选中规则并清除上一次结果提示，避免旧提示误导操作者。 */
  const selectRule = useCallback(/* ruleID 是操作者点击选择的规则主键。 */ (ruleID: number): void => {
    setSelectedRuleID(ruleID);
    setNotice('');
    setError('');
  }, []);

  /** 提交二次确认执行；成功显示“已发送 N 条”，失败显示后端说明。 */
  const run = useCallback(/* 当前回调执行一次人工触发并收口结果。 */ async (): Promise<void> => {
    // normalizedOrderID 是去除首尾空白后的订单号，空值直接拒绝提交。
    const normalizedOrderID = orderID.trim();
    if (!open || !accountID || selectedRuleID <= 0 || !normalizedOrderID || running) return;
    runController.current?.abort();
    // sequence 是当前执行请求代次。
    const sequence = ++runSequence.current;
    // controller 负责在关闭对话框或重新提交时取消当前执行请求。
    const controller = new AbortController();
    runController.current = controller;
    setRunning(true);
    setNotice('');
    setError('');
    try {
      // result 是后端返回的人工触发结果摘要。
      const result = await runAutomationRuleManually({ ruleId: selectedRuleID, orderId: normalizedOrderID }, { signal: controller.signal });
      if (!isCurrentChatRequest(runSequence.current, sequence, controller.signal)) return;
      setNotice(result.message || `已发送 ${result.sent} 条`);
    } catch (/* runError 是人工触发失败原因。 */ runError) {
      if (!isCurrentChatRequest(runSequence.current, sequence, controller.signal)) return;
      if (!isChatAbortError(runError)) setError(runError instanceof Error ? runError.message : '手动触发自动化规则失败');
    } finally {
      if (isCurrentChatRequest(runSequence.current, sequence, controller.signal)) setRunning(false);
    }
  }, [accountID, open, orderID, running, selectedRuleID]);

  // canSubmit 汇总订单号、规则选择与执行状态，供对话框禁用提交按钮。
  const canSubmit = selectedRuleID > 0 && orderID.trim() !== '' && !running;
  return { orderID, rules, selectedRuleID, loading, running, notice, error, canSubmit, setOrderID, selectRule, run };
};
