package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ErrOwnershipApprovalStale 表示审批目标、旧归属或版本已变化，禁止沿用旧审批。
var ErrOwnershipApprovalStale = errors.New("改挂确认已失效，请在订单详情重新确认")

// ErrOwnershipApprovalSameAccount 表示目标就是当前账号，无需审批迁移。
var ErrOwnershipApprovalSameAccount = errors.New("目标账号已是订单当前归属账号")

// OwnershipApproval 只保存操作者确认的订单身份，不保存凭证、卡密或收货资料。
type OwnershipApproval struct {
	// OrderID 是平台订单号。
	OrderID string
	// TargetCookieID 是同用户确认的真实卖家账号。
	TargetCookieID string
	// ExpectedCookieID 是确认时旧归属，消费审批必须匹配。
	ExpectedCookieID string
	// ExpectedVersion 是确认时乐观锁版本。
	ExpectedVersion int
	// ApprovedAt 是明确人工确认的 Unix 秒时间。
	ApprovedAt int64
}

// SaveOwnershipApproval 为 o 保存 userID 对 orderID 改挂到 targetCookieID 的明确确认；ctx 控制事务。
// 两账号必须同用户，串行化事务内重新核对归属并锁定订单版本；不请求平台，不直接迁移。
func (o *Orders) SaveOwnershipApproval(ctx context.Context, userID int64, orderID, targetCookieID string) (OwnershipApproval, error) {
	orderID, targetCookieID = strings.TrimSpace(orderID), strings.TrimSpace(targetCookieID)
	if userID <= 0 || orderID == "" || targetCookieID == "" {
		return OwnershipApproval{}, ErrNotFound
	}
	// ownership、readErr 是用户可见旧快照与读取错误，越权不公开旧身份。
	ownership, readErr := o.FindOwnership(ctx, userID, orderID)
	if readErr != nil {
		return OwnershipApproval{}, readErr
	}
	if !ownership.Owned {
		return OwnershipApproval{}, ErrNotFound
	}
	if ownership.CookieID == targetCookieID {
		return OwnershipApproval{}, ErrOwnershipApprovalSameAccount
	}
	// transaction、beginErr 是只进行本地读写的串行化事务与开启结果。
	transaction, beginErr := o.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if beginErr != nil {
		return OwnershipApproval{}, beginErr
	}
	defer transaction.Rollback()
	// lockErr 是两个同用户账号的稳定顺序锁定结果。
	if lockErr := o.lockRecoveryAccounts(ctx, transaction, userID, ownership.CookieID, targetCookieID); lockErr != nil {
		return OwnershipApproval{}, lockErr
	}
	// result、claimErr 是旧归属和版本未变时的无语义更新，取得订单写锁但不增加业务版本。
	result, claimErr := transaction.ExecContext(ctx, `UPDATE orders SET version=version WHERE order_id=? AND cookie_id=? AND version=?`, orderID, ownership.CookieID, ownership.Version)
	if claimErr != nil {
		return OwnershipApproval{}, claimErr
	}
	// affected、countErr 是 CAS 匹配行数与驱动结果。
	affected, countErr := result.RowsAffected()
	if countErr != nil {
		return OwnershipApproval{}, countErr
	}
	if affected != 1 {
		return OwnershipApproval{}, ErrOwnershipApprovalStale
	}
	// approval 是本次确认绑定的旧快照，生命周期由数据库持有。
	approval := OwnershipApproval{OrderID: orderID, TargetCookieID: targetCookieID, ExpectedCookieID: ownership.CookieID, ExpectedVersion: ownership.Version, ApprovedAt: time.Now().UTC().Unix()}
	// deleteErr 是旧确认覆盖删除结果，与新确认同事务提交。
	if _, deleteErr := transaction.ExecContext(ctx, `DELETE FROM order_ownership_approvals WHERE order_id=?`, orderID); deleteErr != nil {
		return OwnershipApproval{}, deleteErr
	}
	// insertErr 是人工确认写入结果，失败全部回滚。
	if _, insertErr := transaction.ExecContext(ctx, `INSERT INTO order_ownership_approvals (order_id,user_id,target_cookie_id,expected_cookie_id,expected_version,approved_at) VALUES(?,?,?,?,?,?)`, orderID, userID, targetCookieID, ownership.CookieID, ownership.Version, approval.ApprovedAt); insertErr != nil {
		return OwnershipApproval{}, insertErr
	}
	return approval, transaction.Commit()
}

// GetOwnershipApproval 从 o 读取 userID 名下 orderID 的确认；ctx 控制读取，缺失和其他用户结果均 found=false。
func (o *Orders) GetOwnershipApproval(ctx context.Context, userID int64, orderID string) (OwnershipApproval, bool, error) {
	// approval 是仅包含身份的确认结果。
	approval := OwnershipApproval{OrderID: orderID}
	// readErr 是账号当前仍归用户所有时的审批读取结果，已删除或转移账号不会泄漏旧确认。
	readErr := o.DB.QueryRowContext(ctx, `SELECT a.target_cookie_id,a.expected_cookie_id,a.expected_version,a.approved_at FROM order_ownership_approvals a JOIN cookies c ON c.id=a.expected_cookie_id WHERE a.order_id=? AND a.user_id=? AND c.user_id=?`, orderID, userID, userID).Scan(&approval.TargetCookieID, &approval.ExpectedCookieID, &approval.ExpectedVersion, &approval.ApprovedAt)
	if errors.Is(readErr, sql.ErrNoRows) {
		return OwnershipApproval{}, false, nil
	}
	return approval, readErr == nil, readErr
}

// DeleteOwnershipApproval 为 o 撤销 userID 名下 orderID 审批，ctx 控制写入，重复撤销幂等成功。
func (o *Orders) DeleteOwnershipApproval(ctx context.Context, userID int64, orderID string) error {
	// deleteErr 是限定操作者的审批删除结果。
	_, deleteErr := o.DB.ExecContext(ctx, `DELETE FROM order_ownership_approvals WHERE order_id=? AND user_id=?`, orderID, userID)
	return deleteErr
}

// approvedOwnershipAudit 保存人工迁移前的身份、阶段和发送标记，不含消息、卡密或凭证。
type approvedOwnershipAudit struct {
	// Ownership 是 CAS 匹配的旧订单归属。
	Ownership OrderOwnership `json:"ownership"`
	// ApprovedAt 是操作者确认时间，用于审核来源。
	ApprovedAt int64 `json:"approved_at"`
	// Status 是迁移前本地订单状态。
	Status string `json:"order_status"`
	// ChatID 是将被清空的旧账号会话。
	ChatID string `json:"chat_id"`
	// SystemShipped 是迁移前已发货标记，绝不清除。
	SystemShipped bool `json:"system_shipped"`
}

// RecoverApprovedOwnership 为 o 在 userID 授权下消费审批，将 expected 原子改挂到 cookieID；ctx 控制事务。
// options 必须由应用层真实卖家已售响应核验；不发网络请求。已发货标记、发送记录和订单停用守卫保留。
// 未知结果、在途动作、未解决补偿或目标账号既有任务拒绝迁移，禁止通过取消旧运行抹除未知结果。
func (o *Orders) RecoverApprovedOwnership(ctx context.Context, userID int64, cookieID string, expected OrderOwnership, options OrderUpsertOpts) error {
	if !expected.Owned || userID <= 0 {
		return ErrForbidden
	}
	if expected.OrderID == "" || expected.CookieID == "" || expected.Version <= 0 || cookieID == "" || cookieID == expected.CookieID || options.ItemID == "" || (expected.ItemID != "" && expected.ItemID != options.ItemID) || options.BuyerID == "" || (options.CookieID != "" && options.CookieID != cookieID) {
		return ErrOrderConflict
	}
	if options.ChatID != "" || options.SystemShipped != nil {
		return ErrOrderRecoveryUnsafe
	}
	// transaction、beginErr 是串行化事务与开启失败，所有审计和迁移必须一起提交。
	transaction, beginErr := o.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if beginErr != nil {
		return beginErr
	}
	defer transaction.Rollback()
	// lockErr 是旧目标账号同用户归属复核与稳定顺序锁定结果。
	if lockErr := o.lockRecoveryAccounts(ctx, transaction, userID, expected.CookieID, cookieID); lockErr != nil {
		return lockErr
	}
	// approval 是事务锁定的人工确认。
	var approval OwnershipApproval
	// query 是审批读取 SQL，支持行锁方言持有到提交。
	query := `SELECT target_cookie_id,expected_cookie_id,expected_version,approved_at FROM order_ownership_approvals WHERE order_id=? AND user_id=?`
	if o.Dialect != DialectSQLite {
		query += ` FOR UPDATE`
	}
	// readErr 是审批读取结果，不存在或被撤销视为过期。
	readErr := transaction.QueryRowContext(ctx, query, expected.OrderID, userID).Scan(&approval.TargetCookieID, &approval.ExpectedCookieID, &approval.ExpectedVersion, &approval.ApprovedAt)
	if errors.Is(readErr, sql.ErrNoRows) {
		return ErrOwnershipApprovalStale
	}
	if readErr != nil {
		return readErr
	}
	if approval.TargetCookieID != cookieID || approval.ExpectedCookieID != expected.CookieID || approval.ExpectedVersion != expected.Version {
		return ErrOwnershipApprovalStale
	}
	// result、claimErr 是旧身份、版本及软删除事实完全匹配的写锁 CAS。
	result, claimErr := transaction.ExecContext(ctx, `UPDATE orders SET version=version+1 WHERE order_id=? AND cookie_id=? AND version=? AND COALESCE(item_id,'')=? AND COALESCE(buyer_id,'')=? AND (CASE WHEN deleted_at IS NOT NULL THEN 1 ELSE 0 END)=?`, expected.OrderID, expected.CookieID, expected.Version, expected.ItemID, expected.BuyerID, boolToInt(expected.Deleted))
	if claimErr != nil {
		return claimErr
	}
	// affected、countErr 是 CAS 匹配数与驱动错误。
	affected, countErr := result.RowsAffected()
	if countErr != nil {
		return countErr
	}
	if affected != 1 {
		return ErrOwnershipApprovalStale
	}
	// unsafe 是在途动作、未知结果、补偿或目标账号执行痕迹存在性，不读取秘密载荷。
	var unsafe bool
	// checkErr 是保守冲突检查结果，任何错误回滚。
	if checkErr := transaction.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM automation_runs WHERE order_id=? AND (action_started<>0 OR status='needs_review' OR (status='running' AND lease_expires_at>?) OR cookie_id=?)) OR
		EXISTS(SELECT 1 FROM order_reconciliations WHERE order_id=? AND status<>'resolved') OR
		EXISTS(SELECT 1 FROM order_automation_guards WHERE order_id=? AND cookie_id=?)`, expected.OrderID, time.Now().UTC().Unix(), cookieID, expected.OrderID, expected.OrderID, cookieID).Scan(&unsafe); checkErr != nil {
		return checkErr
	}
	if unsafe {
		return ErrOrderRecoveryUnsafe
	}
	// pendingErr 是目标账号引用该订单或无法识别身份的延期任务检查结果，不能迁移后放行旧动作。
	if pendingErr := checkApprovedPendingTasks(ctx, transaction, o.Dialect, expected.OrderID, cookieID); pendingErr != nil {
		return pendingErr
	}
	// audit 是旧上下文最小审计，不清空已有时间戳、发送计数或停用事实。
	audit := approvedOwnershipAudit{Ownership: expected, ApprovedAt: approval.ApprovedAt}
	// auditErr 是旧阶段和发送标记读取结果。
	if auditErr := transaction.QueryRowContext(ctx, `SELECT COALESCE(order_status,''),COALESCE(chat_id,''),COALESCE(system_shipped,0) FROM orders WHERE order_id=?`, expected.OrderID).Scan(&audit.Status, &audit.ChatID, &audit.SystemShipped); auditErr != nil {
		return auditErr
	}
	// rawAudit、marshalErr 是非敏感审计序列化结果。
	rawAudit, marshalErr := json.Marshal(audit)
	if marshalErr != nil {
		return marshalErr
	}
	// auditErr 是持久化人工审批迁移证据结果。
	if _, auditErr := transaction.ExecContext(ctx, `INSERT INTO order_ownership_repairs (order_id,user_id,old_cookie_id,new_cookie_id,old_version,old_fields_json,repair_kind) VALUES(?,?,?,?,?,?,'manual_approved')`, expected.OrderID, userID, expected.CookieID, cookieID, expected.Version, string(rawAudit)); auditErr != nil {
		return auditErr
	}
	// cancelErr 是旧账号确定可取消运行的停用结果；保留 action_started、发送数量、凭据和守卫。
	if _, cancelErr := transaction.ExecContext(ctx, `UPDATE automation_runs SET status='canceled',lease_expires_at=0,next_retry_at=0,error_message='订单已人工确认改挂，原账号运行停用',updated_at=CURRENT_TIMESTAMP WHERE order_id=? AND cookie_id=? AND status IN ('running','failed')`, expected.OrderID, expected.CookieID); cancelErr != nil {
		return cancelErr
	}
	// moveErr 是账号切换结果；存在已发送运行时固化已发货防重标记，不清除订单停用守卫。
	if _, moveErr := transaction.ExecContext(ctx, `UPDATE orders SET cookie_id=?,chat_id='',system_shipped=CASE WHEN system_shipped<>0 OR EXISTS(SELECT 1 FROM automation_runs r WHERE r.order_id=orders.order_id AND r.sent_count>0) THEN 1 ELSE 0 END WHERE order_id=?`, cookieID, expected.OrderID); moveErr != nil {
		return moveErr
	}
	options.CookieID = cookieID
	// mergeErr 是真实卖家快照合并结果，保留已发货状态防倒退规则。
	if mergeErr := upsertOrder(ctx, transaction, o.Dialect, expected.OrderID, options); mergeErr != nil {
		return mergeErr
	}
	// consumeErr 是审批消费结果，与迁移同时提交保证一次性。
	if _, consumeErr := transaction.ExecContext(ctx, `DELETE FROM order_ownership_approvals WHERE order_id=? AND user_id=?`, expected.OrderID, userID); consumeErr != nil {
		return consumeErr
	}
	return transaction.Commit()
}

// checkApprovedPendingTasks 在 transaction 中核验 newCookieID 的延期任务是否引用 orderID，ctx 控制读取，dialect 决定行锁。
// 只解析订单定位字段，不保存或输出任务原文；坏快照保守拒绝，与本单无关的合法任务不影响改挂。
func checkApprovedPendingTasks(ctx context.Context, transaction *sql.Tx, dialect Dialect, orderID, newCookieID string) error {
	// query 是目标账号任务查询，行锁方言锁定到迁移提交。
	query := `SELECT task_key,task_json FROM automation_pending_tasks WHERE cookie_id=?`
	if dialect != DialectSQLite {
		query += ` FOR UPDATE`
	}
	// rows、readErr 是任务游标和查询错误。
	rows, readErr := transaction.QueryContext(ctx, query, newCookieID)
	if readErr != nil {
		return readErr
	}
	defer rows.Close()
	for rows.Next() {
		// key、raw 是当前任务的本地定位键和临时载荷，禁止传播原文。
		var key, raw string
		// scanErr 是任务行读取失败，不能返回不完整的安全结果。
		if scanErr := rows.Scan(&key, &raw); scanErr != nil {
			return scanErr
		}
		// identity 只提取当前和历史订单字段，不解码秘密或动作内容。
		var identity struct {
			// OrderID 是当前任务默认 JSON 字段。
			OrderID string `json:"OrderID"`
			// LegacyOrderID 是旧任务使用的蛇形订单字段。
			LegacyOrderID string `json:"order_id"`
		}
		// decodeErr 是必要身份字段解析失败，坏任务不能被证明与订单无关。
		decodeErr := json.Unmarshal([]byte(raw), &identity)
		if decodeErr != nil || (identity.OrderID == "" && identity.LegacyOrderID == "") || identity.OrderID == orderID || identity.LegacyOrderID == orderID || strings.HasSuffix(key, ":"+orderID) {
			return ErrOrderRecoveryUnsafe
		}
	}
	return rows.Err()
}
