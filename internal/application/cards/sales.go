package cards

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"time"
)

const (
	// SaleStatusReserved 表示卡密已从库存扣除但买家是否收到尚未确认，需要人工核对。
	SaleStatusReserved = "reserved"
	// SaleStatusSold 表示卡密已确认发给买家。
	SaleStatusSold = "sold"

	// DefaultSalePageSize 是售出记录分页的默认每页数量。
	DefaultSalePageSize = 20
	// MaxSalePageSize 是售出记录分页允许的最大每页数量。
	MaxSalePageSize = 100
)

// ExportScopeUnsold 与 ExportScopeSold 是导出范围：未售导出当前库存，已售导出售出台账。
const (
	ExportScopeUnsold = "unsold"
	ExportScopeSold   = "sold"
)

// SaleRecord 是应用层的卡密售出记录，Content 为已发出的卡密明文，只允许所有者读取。
type SaleRecord struct {
	// CostCents 是消费时固定的成本快照，单位分；历史零值表示未设置成本。
	CostCents int64
	// ID 是售出记录标识。
	ID int64
	// CardID 是售出时的卡密组标识；卡密组之后被删除时仍保留。
	CardID int64
	// CardName 与 CardType 是售出时的卡密组名称和类型快照。
	CardName string
	CardType string
	// Content 是实际发给买家的卡密正文或 API 返回内容。
	Content string
	// Status 取 SaleStatusReserved 或 SaleStatusSold。
	Status string
	// RunID 是触发本次消费的自动化运行标识；独立动作或人工路径为零。
	RunID int64
	// CookieID、OrderID、ItemID、BuyerID 是售出时的订单上下文。
	CookieID string
	OrderID  string
	ItemID   string
	BuyerID  string
	// BuyerName 是读取时关联出的买家昵称，只用于展示与导出。
	BuyerName string
	// BuyerNote 是读取时关联出的本地买家备注，只用于展示与导出。
	BuyerNote string
	// CreatedAt 是扣减库存时刻，SoldAt 是确认售出时刻，均为 Unix 秒，未确认时 SoldAt 为零。
	CreatedAt int64
	SoldAt    int64
}

// SaleListQuery 是传给仓储的已规范化台账查询条件；CardID 为零表示跨卡密组查询全局台账。
type SaleListQuery struct {
	// CardID 为零时不限卡密组，否则只查询该卡密组。
	CardID int64
	// CookieID 为空时不限账号，否则精确匹配账号标识。
	CookieID string
	// Status 为空表示不限状态。
	Status string
	// OrderID 为空时不限订单，否则精确匹配订单号。
	OrderID string
	// BuyerID 为空时不限买家，否则精确匹配买家标识。
	BuyerID string
	// Search 是订单号、卡密内容、买家、商品、卡密组名称、买家昵称与备注的搜索词。
	Search string
	// StartAt 与 EndAt 是 Unix 秒时间范围，零表示该侧不限。
	StartAt int64
	EndAt   int64
	// Limit 与 Offset 是已规范化的分页参数。
	Limit  int
	Offset int
}

// SalePage 是一页售出记录及符合条件的总数。
type SalePage struct {
	// Records 是当前页记录，按售出先后倒序。
	Records []SaleRecord
	// Total 是符合条件的记录总数。
	Total int64
	// Page 与 PageSize 是规范化后的分页参数。
	Page     int
	PageSize int
}

// SaleListInput 是调用方提交的售出记录查询条件。
type SaleListInput struct {
	// Status 为空、reserved 或 sold。
	Status string
	// Search 是订单号或卡密内容搜索词。
	Search string
	// Page 从 1 开始，非法值按 1 处理。
	Page int
	// PageSize 非法或超限时取默认或最大值。
	PageSize int
}

// GlobalSaleListInput 是跨卡密组售出台账检索与导出的调用方输入。
type GlobalSaleListInput struct {
	// CardID 为零表示不限卡密组，大于零时只检索该卡密组。
	CardID int64
	// CookieID 为空时不限账号，否则精确过滤账号标识。
	CookieID string
	// Status 为空、reserved 或 sold。
	Status string
	// OrderID 为空时不限订单，否则精确过滤订单号。
	OrderID string
	// BuyerID 为空时不限买家，否则精确过滤买家标识。
	BuyerID string
	// Search 是订单号、卡密内容、买家、商品、卡密组名称、买家昵称与备注的搜索词。
	Search string
	// StartAt 与 EndAt 是 Unix 秒时间范围，零表示该侧不限。
	StartAt int64
	EndAt   int64
	// Page 从 1 开始，非法值按 1 处理。
	Page int
	// PageSize 非法或超限时取默认或最大值。
	PageSize int
}

// GlobalSaleListQuery 是 GlobalSaleListInput 校验并规范化后的查询条件，可直接交给仓储执行。
type GlobalSaleListQuery struct {
	// SaleListQuery 是除分页外的筛选条件与已计算的分页偏移。
	SaleListQuery
	// Page 与 PageSize 是规范化后的分页参数，用于回填响应。
	Page     int
	PageSize int
}

// Export 是一次导出生成的文件内容。
type Export struct {
	// Filename 是建议的下载文件名，包含卡密组名称和范围。
	Filename string
	// ContentType 是 text/plain 或 text/csv，均为 UTF-8。
	ContentType string
	// Body 是完整文件内容；CSV 带 UTF-8 BOM 以便 Excel 正确识别中文。
	Body []byte
}

// ListSaleRecords 分页查询 cardID 的售出记录；卡密组必须属于 userID。
func (s *Service) ListSaleRecords(ctx context.Context, userID, cardID int64, input SaleListInput) (SalePage, error) {
	// err 保存用户校验错误，用户非法时拒绝查询。
	if err := s.validateUser(userID); err != nil {
		return SalePage{}, err
	}
	// err 保存卡密组归属校验错误，卡密组不属于该用户时拒绝查询。
	if _, err := s.ownedCard(ctx, userID, cardID); err != nil {
		return SalePage{}, err
	}
	// normalized 是校验并规范化后的查询条件，含卡密组、状态与分页参数。
	normalized, normalizeErr := normalizeSaleList(GlobalSaleListInput{
		CardID: cardID, Status: input.Status, Search: input.Search, Page: input.Page, PageSize: input.PageSize,
	})
	if normalizeErr != nil {
		return SalePage{}, normalizeErr
	}
	// result、err 保存仓储返回的一页记录及错误。
	result, err := s.repository.ListSaleRecords(ctx, userID, normalized.SaleListQuery)
	if err != nil {
		return SalePage{}, err
	}
	result.Page, result.PageSize = normalized.Page, normalized.PageSize
	return result, nil
}

// ListAllSaleRecords 分页查询 userID 的跨卡密组售出台账；CardID 大于零时只查询该卡密组。
func (s *Service) ListAllSaleRecords(ctx context.Context, userID int64, input GlobalSaleListInput) (SalePage, error) {
	// err 保存用户校验错误，用户非法时拒绝查询。
	if err := s.validateUser(userID); err != nil {
		return SalePage{}, err
	}
	// normalized 是校验并规范化后的全局查询条件。
	normalized, normalizeErr := normalizeSaleList(input)
	if normalizeErr != nil {
		return SalePage{}, normalizeErr
	}
	// result、listErr 保存仓储返回的一页全局台账及错误。
	result, listErr := s.repository.ListSaleRecords(ctx, userID, normalized.SaleListQuery)
	if listErr != nil {
		return SalePage{}, listErr
	}
	result.Page, result.PageSize = normalized.Page, normalized.PageSize
	return result, nil
}

// ExportAllSold 按跨卡密组条件导出全部售出台账为带 UTF-8 BOM 的 CSV，供对账与追溯。
func (s *Service) ExportAllSold(ctx context.Context, userID int64, input GlobalSaleListInput) (Export, error) {
	// err 保存用户校验错误，用户非法时拒绝导出。
	if err := s.validateUser(userID); err != nil {
		return Export{}, err
	}
	// normalized 是校验并规范化后的全局查询条件；导出不分页，只复用筛选条件。
	normalized, normalizeErr := normalizeSaleList(input)
	if normalizeErr != nil {
		return Export{}, normalizeErr
	}
	// records、listErr 保存符合筛选条件的全部台账，按 id 倒序。
	records, listErr := s.repository.AllSaleRecordsForExport(ctx, userID, normalized.SaleListQuery)
	if listErr != nil {
		return Export{}, listErr
	}
	// body、writeErr 保存 CSV 内容及写入错误。
	body, writeErr := buildGlobalSoldCSV(records)
	if writeErr != nil {
		return Export{}, writeErr
	}
	// scope 是文件名中的范围说明，限定卡密组时带上卡密组标识以便区分多个导出文件。
	scope := "已售"
	if normalized.CardID > 0 {
		scope = "已售-卡密组" + strconv.FormatInt(normalized.CardID, 10)
	}
	return Export{Filename: exportFilename("全部卡密", scope, "csv"), ContentType: "text/csv; charset=utf-8", Body: body}, nil
}

// normalizeSaleList 校验状态与时间范围并规范化分页，返回可直接交给仓储的全局台账查询条件。
func normalizeSaleList(input GlobalSaleListInput) (GlobalSaleListQuery, error) {
	if input.Status != "" && input.Status != SaleStatusReserved && input.Status != SaleStatusSold {
		return GlobalSaleListQuery{}, &ValidationError{Message: "状态必须为 reserved 或 sold"}
	}
	if input.StartAt > 0 && input.EndAt > 0 && input.StartAt > input.EndAt {
		return GlobalSaleListQuery{}, &ValidationError{Message: "开始时间不能晚于结束时间"}
	}
	// page、pageSize 是规范化后的分页参数，非法值回落到默认值，超限截断到最大值。
	page, pageSize := input.Page, input.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = DefaultSalePageSize
	}
	if pageSize > MaxSalePageSize {
		pageSize = MaxSalePageSize
	}
	// cardID 是规范化的卡密组筛选值，负数按不限卡密组处理。
	cardID := input.CardID
	if cardID < 0 {
		cardID = 0
	}
	// startAt、endAt 是规范化的时间范围端点，负数按该侧不限处理。
	startAt, endAt := input.StartAt, input.EndAt
	if startAt < 0 {
		startAt = 0
	}
	if endAt < 0 {
		endAt = 0
	}
	return GlobalSaleListQuery{
		SaleListQuery: SaleListQuery{
			CardID: cardID, CookieID: strings.TrimSpace(input.CookieID), Status: input.Status,
			OrderID: strings.TrimSpace(input.OrderID), BuyerID: strings.TrimSpace(input.BuyerID),
			Search: strings.TrimSpace(input.Search), StartAt: startAt, EndAt: endAt,
			Limit: pageSize, Offset: (page - 1) * pageSize,
		},
		Page: page, PageSize: pageSize,
	}, nil
}

// ExportUnsold 导出 data 卡密组当前未售库存，一行一条，可直接再次导入；非 data 类型返回 ErrNotDataType。
func (s *Service) ExportUnsold(ctx context.Context, userID, cardID int64) (Export, error) {
	// err 保存用户校验错误，用户非法时拒绝导出。
	if err := s.validateUser(userID); err != nil {
		return Export{}, err
	}
	// card、err 保存已通过归属校验的卡密组。
	card, err := s.ownedCard(ctx, userID, cardID)
	if err != nil {
		return Export{}, err
	}
	if card.Type != "data" {
		return Export{}, ErrNotDataType
	}
	// body 保存去掉空行并统一换行后的库存。
	var body bytes.Buffer
	for /* line 是库存中的一行 */ _, line := range strings.Split(strings.ReplaceAll(card.DataContent, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			body.WriteString(strings.TrimSpace(line))
			body.WriteString("\n")
		}
	}
	return Export{Filename: exportFilename(card.Name, "未售", "txt"), ContentType: "text/plain; charset=utf-8", Body: body.Bytes()}, nil
}

// ExportSold 导出卡密组的全部售出记录为 CSV；API 与 data 类型都支持。
func (s *Service) ExportSold(ctx context.Context, userID, cardID int64) (Export, error) {
	// err 保存用户校验错误，用户非法时拒绝导出。
	if err := s.validateUser(userID); err != nil {
		return Export{}, err
	}
	// card、err 保存通过归属校验的卡密组及校验错误。
	card, err := s.ownedCard(ctx, userID, cardID)
	if err != nil {
		return Export{}, err
	}
	// records、listErr 保存卡密组的全部售出记录，按售出先后排列。
	records, listErr := s.repository.AllSaleRecords(ctx, userID, cardID)
	if listErr != nil {
		return Export{}, listErr
	}
	// body、writeErr 保存 CSV 内容及写入错误。
	body, writeErr := buildSoldCSV(records)
	if writeErr != nil {
		return Export{}, writeErr
	}
	return Export{Filename: exportFilename(card.Name, "已售", "csv"), ContentType: "text/csv; charset=utf-8", Body: body}, nil
}

// SaleRecordsByOrder 返回某账号某订单已发出的卡密；调用方必须已确认订单属于 userID。
func (s *Service) SaleRecordsByOrder(ctx context.Context, userID int64, cookieID, orderID string) ([]SaleRecord, error) {
	// err 保存用户校验错误，用户非法时拒绝查询。
	if err := s.validateUser(userID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cookieID) == "" || strings.TrimSpace(orderID) == "" {
		return nil, &ValidationError{Message: "账号和订单号不能为空"}
	}
	return s.repository.SaleRecordsByOrder(ctx, userID, cookieID, orderID)
}

// saleCSVHeader 是已售导出的列头；时间按北京时间展示。
var saleCSVHeader = []string{"卡密", "状态", "卡密组", "账号", "订单号", "商品ID", "买家ID", "售出时间(北京时间)"}

// beijingZone 是导出时间使用的固定 UTC+8 时区，避免容器默认 UTC 造成时间偏差。
var beijingZone = time.FixedZone("UTC+8", 8*3600)

// buildSoldCSV 生成带 UTF-8 BOM 的已售记录 CSV；所有文本单元格都做公式注入防护。
func buildSoldCSV(records []SaleRecord) ([]byte, error) {
	// buffer 保存 BOM 与 CSV 正文。
	var buffer bytes.Buffer
	buffer.WriteString("\xEF\xBB\xBF")
	// writer 是 CSV 编码器，写入 buffer 并负责逗号与引号转义。
	writer := csv.NewWriter(&buffer)
	// err 保存表头写入错误。
	if err := writer.Write(saleCSVHeader); err != nil {
		return nil, err
	}
	for /* record 是一条售出记录 */ _, record := range records {
		if err := writer.Write([]string{
			csvSafe(record.Content), saleStatusLabel(record.Status), csvSafe(record.CardName), csvSafe(record.CookieID),
			csvSafe(record.OrderID), csvSafe(record.ItemID), csvSafe(record.BuyerID), formatSaleTime(record),
		}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buffer.Bytes(), writer.Error()
}

// globalSaleCSVHeader 是跨卡密组台账导出的列头，覆盖溯源需要的全部字段；时间按北京时间展示。
var globalSaleCSVHeader = []string{"卡密", "状态", "卡密组ID", "卡密组", "类型", "账号", "订单号", "商品ID", "买家ID", "买家名称", "买家备注", "自动化运行ID", "成本(元)", "售出时间(北京时间)"}

// buildGlobalSoldCSV 生成带 UTF-8 BOM 的全局台账 CSV；所有文本单元格都做公式注入防护。
func buildGlobalSoldCSV(records []SaleRecord) ([]byte, error) {
	// buffer 保存 BOM 与 CSV 正文。
	var buffer bytes.Buffer
	buffer.WriteString("\xEF\xBB\xBF")
	// writer 是 CSV 编码器，写入 buffer 并负责逗号与引号转义。
	writer := csv.NewWriter(&buffer)
	// err 保存表头写入错误。
	if err := writer.Write(globalSaleCSVHeader); err != nil {
		return nil, err
	}
	for /* record 是一条待导出的台账记录 */ _, record := range records {
		if err := writer.Write([]string{
			csvSafe(record.Content), saleStatusLabel(record.Status), strconv.FormatInt(record.CardID, 10),
			csvSafe(record.CardName), csvSafe(record.CardType), csvSafe(record.CookieID), csvSafe(record.OrderID),
			csvSafe(record.ItemID), csvSafe(record.BuyerID), csvSafe(record.BuyerName), csvSafe(record.BuyerNote),
			strconv.FormatInt(record.RunID, 10), formatCostYuan(record.CostCents), formatSaleTime(record),
		}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buffer.Bytes(), writer.Error()
}

// formatCostYuan 把分为单位的成本转换为保留两位小数的元文本，避免浮点误差影响对账。
func formatCostYuan(cents int64) string {
	if cents < 0 {
		return "-" + formatCostYuan(-cents)
	}
	// yuan 是元整数部分，remainder 是未满一元的分数。
	yuan, remainder := cents/100, cents%100
	// centsText 是补齐两位的分部分文本，例如 5 分输出 05。
	centsText := strconv.FormatInt(remainder, 10)
	if remainder < 10 {
		centsText = "0" + centsText
	}
	return strconv.FormatInt(yuan, 10) + "." + centsText
}

// saleStatusLabel 把台账状态转换为导出中的中文标签。
func saleStatusLabel(status string) string {
	if status == SaleStatusSold {
		return "已售"
	}
	return "待核对"
}

// formatSaleTime 返回已售时间；待核对记录没有确认时间，退回扣库存时间并保持同一格式。
func formatSaleTime(record SaleRecord) string {
	// moment 是展示用的 Unix 秒。
	moment := record.SoldAt
	if moment == 0 {
		moment = record.CreatedAt
	}
	if moment == 0 {
		return ""
	}
	return time.Unix(moment, 0).In(beijingZone).Format("2006-01-02 15:04:05")
}

// csvSafe 防止电子表格把以公式前缀开头的单元格当作公式执行：前缀 `'` 强制按文本显示。
func csvSafe(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

// exportFilename 生成 "<卡密组名>-<范围>-<日期>.<扩展名>" 形式的下载文件名，并去掉路径与控制字符。
func exportFilename(name, scope, extension string) string {
	// cleaned 去掉文件名中不安全或有特殊含义的字符。
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if cleaned == "" {
		cleaned = "卡密" + strconv.FormatInt(time.Now().Unix(), 10)
	}
	return cleaned + "-" + scope + "-" + time.Now().In(beijingZone).Format("20060102") + "." + extension
}
