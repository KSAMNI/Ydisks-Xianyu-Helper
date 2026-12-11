package orders

// ServiceSet 聚合订单领域的应用服务实例，由应用层统一负责构造。
// HTTP/Server 适配层只持有该集合，不再分别创建业务服务实现。
type ServiceSet struct {
	// List 负责订单列表分页和筛选用例。
	List *ListService
	// Detail 负责订单详情读取和商品补全用例。
	Detail *DetailService
	// Delete 负责订单逻辑删除用例。
	Delete *DeleteService
	// Update 负责订单字段与商品标题更新用例。
	Update *UpdateService
	// Import 负责订单文件导入用例。
	Import *ImportService
	// ManualShip 负责手动发货和补偿用例。
	ManualShip *ManualShipService
	// Refresh 负责订单发现、详情刷新和缺失清理用例。
	Refresh *RefreshService
	// RefreshJobs 负责订单刷新后台任务的持久化操作。
	RefreshJobs RefreshJobRepository
	// OwnershipApprovals 记录同用户真实卖家改挂的明确人工确认。
	OwnershipApprovals *OwnershipApprovalService
	// ReviewGift 使用既有评价运行幂等键补发赠品。
	ReviewGift *ReviewGiftService
}

// NewServiceSet 使用应用层 Port 构造完整订单服务集合。
func NewServiceSet(repository Repository, refreshRepository RefreshRepository, manualRuntime ManualShipRuntime, refreshRuntime RefreshRuntime, refreshJobs RefreshJobRepository, detailChunkSize int) *ServiceSet {
	return &ServiceSet{
		List:        NewListService(repository),
		Detail:      NewDetailService(repository),
		Delete:      NewDeleteService(repository),
		Update:      NewUpdateService(repository),
		Import:      NewImportService(repository),
		ManualShip:  NewManualShipService(repository, manualRuntime),
		Refresh:     NewRefreshService(refreshRepository, refreshRuntime, detailChunkSize),
		RefreshJobs: refreshJobs,
	}
}

// NewServiceSetWithActions 在既有订单服务上以 constructor 输入固定审批与赠品依赖；返回完整服务集合，不启动任务。
// repository、refreshRepository 与两类 runtime 分别保留基础查询、同步和发送职责；refreshJobs/detailChunkSize 控制刷新生命周期。
// approvalRepository、giftRepository、giftRuntime 是人工动作的窄端口，生产必须在构造前装配完成。
func NewServiceSetWithActions(repository Repository, refreshRepository RefreshRepository, manualRuntime ManualShipRuntime, refreshRuntime RefreshRuntime, refreshJobs RefreshJobRepository, detailChunkSize int, approvalRepository OwnershipApprovalRepository, giftRepository ReviewGiftRepository, giftRuntime ReviewGiftRuntime) *ServiceSet {
	return &ServiceSet{
		List: NewListService(repository), Detail: NewDetailService(repository), Delete: NewDeleteService(repository),
		Update: NewUpdateService(repository), Import: NewImportService(repository), ManualShip: NewManualShipService(repository, manualRuntime),
		Refresh: NewRefreshService(refreshRepository, refreshRuntime, detailChunkSize), RefreshJobs: refreshJobs,
		OwnershipApprovals: NewOwnershipApprovalService(approvalRepository), ReviewGift: NewReviewGiftService(giftRepository, giftRuntime),
	}
}
