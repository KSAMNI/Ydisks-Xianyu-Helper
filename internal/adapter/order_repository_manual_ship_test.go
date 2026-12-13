package adapter

import (
	"context"
	"testing"

	orderapp "xianyu-go/internal/application/orders"
	"xianyu-go/internal/db"
)

// manualShipGuardRuntime 是手动发货回归测试的运行时替身，只记录调用次数，不访问平台。
type manualShipGuardRuntime struct {
	// fullDeliveryCalls 记录完整自动化发货被调用的次数，防重复发卡场景必须为零。
	fullDeliveryCalls int
	// notices 记录送达的通知文本，避免测试输出携带敏感内容。
	notices []string
}

// MTopAvailable 声明平台客户端已装配，避免提前返回未初始化分支。
func (r *manualShipGuardRuntime) MTopAvailable() bool { return true }

// AutomationReady 声明自动化中心已装配，使测试进入历史交付核对分支。
func (r *manualShipGuardRuntime) AutomationReady() bool { return true }

// AccountRunning 声明账号在线，排除账号离线导致的其他失败分支。
func (r *manualShipGuardRuntime) AccountRunning(string) bool { return true }

// ManualFullDelivery 记录完整发货调用并返回固定条数。
func (r *manualShipGuardRuntime) ManualFullDelivery(context.Context, *orderapp.Order) (int, error) {
	r.fullDeliveryCalls++
	return 1, nil
}

// ConfirmShipment 返回成功的远端结果，本测试不应走到该分支。
func (r *manualShipGuardRuntime) ConfirmShipment(context.Context, string, string, int64) orderapp.ConsignResult {
	return orderapp.ConsignResult{Success: true}
}

// UpdateRunningCookie 记录运行 Cookie 同步调用，本测试不应触发。
func (r *manualShipGuardRuntime) UpdateRunningCookie(context.Context, string, string) {}

// NotifyDelivery 记录通知文本，供断言通知内容不泄露卡密。
func (r *manualShipGuardRuntime) NotifyDelivery(_ string, _ string, _ string, _ string, message string) {
	r.notices = append(r.notices, message)
}

// RecordReconciliation 返回固定的补偿记录标识，本测试不应触发。
func (r *manualShipGuardRuntime) RecordReconciliation(context.Context, string, string, string, string) (string, error) {
	return "recon-1", nil
}

// ReportPersistenceFailure 记录本地持久化失败，本测试不应触发。
func (r *manualShipGuardRuntime) ReportPersistenceFailure(string, error) {}

// TestOrderRepositoryCountOrderSaleRecords 验证生产适配器能统计订单台账并正确隔离用户与空参数。
func TestOrderRepositoryCountOrderSaleRecords(t *testing.T) {
	// store 是使用临时 SQLite 数据库的测试存储。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// repository 是被测订单数据库适配器。
	repository := NewOrderRepository(store)
	if repository == nil {
		t.Fatal("订单仓储不得为 nil")
	}
	// ctx 是测试使用的根上下文。
	ctx := context.Background()
	// owner、ownerErr 是测试用户及其读取错误。
	owner, ownerErr := store.Users.GetByUsername(ctx, "admin")
	if ownerErr != nil {
		t.Fatal(ownerErr)
	}
	// cardID、cardErr 是测试卡密组标识与创建错误。
	cardID, cardErr := store.Cards.Create(ctx, &db.CardFull{Name: "防重复发卡", Type: "data", UserID: owner.ID, Enabled: true, DataContent: "K1\nK2"})
	if cardErr != nil {
		t.Fatal(cardErr)
	}
	// recordID 是预留台账标识；reserveErr 保存扣减库存并记账的错误。
	_, recordID, reserveErr := store.Cards.ReserveBatchData(ctx, cardID, db.CardSaleMeta{CookieID: "cid", OrderID: "o-guard", ItemID: "i1", BuyerID: "b1"})
	if reserveErr != nil || recordID == 0 {
		t.Fatalf("record=%d err=%v", recordID, reserveErr)
	}

	// count、countErr 是按订单统计的台账行数与错误。
	count, countErr := repository.CountOrderSaleRecords(ctx, owner.ID, " o-guard ")
	if countErr != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, countErr)
	}
	// 跨用户、未知订单与空订单号都必须统计为零，避免越权或误判。
	if foreign, foreignErr := repository.CountOrderSaleRecords(ctx, owner.ID+1, "o-guard"); foreignErr != nil || foreign != 0 {
		t.Fatalf("foreign=%d err=%v", foreign, foreignErr)
	}
	// missing、missingErr 保存未知订单的统计结果及读取错误，未知订单应无交付证据。
	if missing, missingErr := repository.CountOrderSaleRecords(ctx, owner.ID, "o-missing"); missingErr != nil || missing != 0 {
		t.Fatalf("missing=%d err=%v", missing, missingErr)
	}
	// blank、blankErr 保存空订单号的统计结果及错误，空输入不得命中其他订单。
	if blank, blankErr := repository.CountOrderSaleRecords(ctx, owner.ID, "   "); blankErr != nil || blank != 0 {
		t.Fatalf("blank=%d err=%v", blank, blankErr)
	}
	// 缺少数据库依赖时必须快速失败，不能把未装配当作“没有台账”。
	if _, missingErr := (OrderRepository{}).CountOrderSaleRecords(ctx, owner.ID, "o-guard"); missingErr == nil {
		t.Fatal("缺少依赖时必须返回错误")
	}
}

// TestManualShipServiceWithOrderRepositoryNeedsConfirmation 验证真实适配器装配下，已有台账但系统未标记发货的订单必须二次确认。
func TestManualShipServiceWithOrderRepositoryNeedsConfirmation(t *testing.T) {
	// store 是使用临时 SQLite 数据库的测试存储。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是测试使用的根上下文。
	ctx := context.Background()
	// owner、ownerErr 是测试用户及其读取错误。
	owner, ownerErr := store.Users.GetByUsername(ctx, "admin")
	if ownerErr != nil {
		t.Fatal(ownerErr)
	}
	// 待发货订单必须已被系统写过卡密，但 system_shipped 仍为零，模拟历史交付后本地状态丢失。
	if upsertErr := store.Orders.Upsert(ctx, "o-guard", db.OrderUpsertOpts{CookieID: "cid", ItemID: "i1", BuyerID: "b1", OrderStatus: "pending_ship"}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	// cardID、cardErr 是测试卡密组标识与创建错误。
	cardID, cardErr := store.Cards.Create(ctx, &db.CardFull{Name: "防重复发卡", Type: "data", UserID: owner.ID, Enabled: true, DataContent: "K1"})
	if cardErr != nil {
		t.Fatal(cardErr)
	}
	// recordID 是预留台账标识；reserveErr 保存扣减库存并记账的错误。
	_, recordID, reserveErr := store.Cards.ReserveBatchData(ctx, cardID, db.CardSaleMeta{CookieID: "cid", OrderID: "o-guard", ItemID: "i1", BuyerID: "b1"})
	if reserveErr != nil || recordID == 0 {
		t.Fatalf("record=%d err=%v", recordID, reserveErr)
	}
	// repository 是生产装配使用的订单数据库适配器。
	repository := NewOrderRepository(store)
	if repository == nil {
		t.Fatal("订单仓储不得为 nil")
	}
	// runtime 是手动发货使用的运行时替身。
	runtime := &manualShipGuardRuntime{}
	// service 是按生产同构方式用数据库适配器装配的手动发货服务。
	service := orderapp.NewManualShipService(repository, runtime)
	// result、shipErr 是本次批量手动发货的结果与错误。
	result, shipErr := service.ManualShip(ctx, orderapp.ManualShipRequest{UserID: owner.ID, OrderIDs: []string{"o-guard"}, ShipMode: "full_delivery"})
	if shipErr != nil || result.SuccessCount != 0 || result.FailedCount != 1 || len(result.Results) != 1 {
		t.Fatalf("result=%+v err=%v", result, shipErr)
	}
	if result.Results[0].Status != orderapp.ManualShipNeedsConfirmation {
		t.Fatalf("已有台账必须要求二次确认: %+v", result.Results[0])
	}
	if runtime.fullDeliveryCalls != 0 {
		t.Fatalf("已有台账时不得执行完整发货, calls=%d", runtime.fullDeliveryCalls)
	}
}

// TestManualShipServiceWithOrderRepositoryAllowsConfirmedDelivery 验证操作者显式二次确认后数据库适配器放行完整发货。
func TestManualShipServiceWithOrderRepositoryAllowsConfirmedDelivery(t *testing.T) {
	// store 是使用临时 SQLite 数据库的测试存储。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是测试使用的根上下文。
	ctx := context.Background()
	// owner、ownerErr 是测试用户及其读取错误。
	owner, ownerErr := store.Users.GetByUsername(ctx, "admin")
	if ownerErr != nil {
		t.Fatal(ownerErr)
	}
	// 待发货订单已有台账，必须由操作者显式二次确认后才能再次执行完整发货。
	if upsertErr := store.Orders.Upsert(ctx, "o-fresh", db.OrderUpsertOpts{CookieID: "cid", ItemID: "i1", BuyerID: "b1", OrderStatus: "pending_ship"}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	// cardID、cardErr 保存已有交付卡密组的标识与创建错误。
	cardID, cardErr := store.Cards.Create(ctx, &db.CardFull{Name: "确认后补发", Type: "data", UserID: owner.ID, Enabled: true, DataContent: "K1"})
	if cardErr != nil {
		t.Fatal(cardErr)
	}
	// reserveErr 保存历史交付预留台账写入结果，使测试真正覆盖有交付证据的显式确认分支。
	if _, _, reserveErr := store.Cards.ReserveBatchData(ctx, cardID, db.CardSaleMeta{CookieID: "cid", OrderID: "o-fresh"}); reserveErr != nil {
		t.Fatal(reserveErr)
	}
	// repository 是生产装配使用的订单数据库适配器。
	repository := NewOrderRepository(store)
	if repository == nil {
		t.Fatal("订单仓储不得为 nil")
	}
	// runtime 是手动发货使用的运行时替身。
	runtime := &manualShipGuardRuntime{}
	// service 是按生产同构方式用数据库适配器装配的手动发货服务。
	service := orderapp.NewManualShipService(repository, runtime)
	// result、shipErr 是本次批量手动发货的结果与错误。
	result, shipErr := service.ManualShip(ctx, orderapp.ManualShipRequest{
		UserID: owner.ID, OrderIDs: []string{"o-fresh"}, ShipMode: "full_delivery", ConfirmPriorDelivery: true,
	})
	if shipErr != nil || result.SuccessCount != 1 || len(result.Results) != 1 || result.Results[0].Status != "succeeded" {
		t.Fatalf("result=%+v err=%v", result, shipErr)
	}
	if runtime.fullDeliveryCalls != 1 {
		t.Fatalf("显式确认后应执行一次完整发货, calls=%d", runtime.fullDeliveryCalls)
	}
}
