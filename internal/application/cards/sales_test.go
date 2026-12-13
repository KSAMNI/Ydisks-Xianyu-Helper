package cards

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestServiceListAndGetFillSoldCount 验证列表和详情都从售出台账填充已售数量，台账读取失败不被吞掉。
func TestServiceListAndGetFillSoldCount(t *testing.T) {
	// repository 是被测服务依赖的内存仓储替身。
	repository := &cardRepositoryStub{cards: []Card{{ID: 3, UserID: 7}, {ID: 4, UserID: 7}}, card: Card{ID: 3, UserID: 7},
		saleCounts: map[int64]int64{3: 5}}
	// service 是被测卡密应用服务。
	service := NewService(repository)
	// ctx 是测试使用的根上下文。
	ctx := context.Background()

	// cards 保存被测服务返回的卡密组列表；err 保存被测调用返回的错误，用于断言成功或期望的失败。
	cards, err := service.List(ctx, 7)
	if err != nil || cards[0].SoldCount != 5 || cards[1].SoldCount != 0 || repository.saleUserID != 7 {
		t.Fatalf("cards=%+v err=%v", cards, err)
	}
	// card 保存被测卡密组数据；err 保存被测调用返回的错误，用于断言成功或期望的失败。
	card, err := service.Get(ctx, 7, 3)
	if err != nil || card.SoldCount != 5 {
		t.Fatalf("card=%+v err=%v", card, err)
	}
	// countErr 模拟台账统计读取失败。
	countErr := errors.New("db down")
	repository.saleCountsErr = countErr
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.List(ctx, 7); !errors.Is(err, countErr) {
		t.Fatalf("List 应返回台账错误: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.Get(ctx, 7, 3); !errors.Is(err, countErr) {
		t.Fatalf("Get 应返回台账错误: %v", err)
	}
}

// TestServiceListSaleRecords 验证归属校验、状态校验、分页规范化和仓储错误透传。
func TestServiceListSaleRecords(t *testing.T) {
	// repository 是被测服务依赖的内存仓储替身。
	repository := &cardRepositoryStub{card: Card{ID: 8, UserID: 7}, salePage: SalePage{Total: 3, Records: []SaleRecord{{ID: 1}}}}
	// service 是被测卡密应用服务。
	service := NewService(repository)
	// ctx 是测试使用的根上下文。
	ctx := context.Background()

	// err 保存被测调用返回的错误，用于断言成功或期望的失败；page 保存被测分页查询的返回结果。
	page, err := service.ListSaleRecords(ctx, 7, 8, SaleListInput{Status: SaleStatusSold, Search: "  o1 ", Page: 3, PageSize: 10})
	if err != nil || page.Total != 3 || page.Page != 3 || page.PageSize != 10 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	// q 保存传给仓储的已规范化分页查询。
	if q := repository.saleQuery; q.CardID != 8 || q.Status != SaleStatusSold || q.Search != "o1" || q.Limit != 10 || q.Offset != 20 {
		t.Fatalf("查询条件应被规范化: %+v", q)
	}
	// 非法页码和超限页大小回落到默认值。
	if page, _ := service.ListSaleRecords(ctx, 7, 8, SaleListInput{Page: -1, PageSize: 0}); page.Page != 1 || page.PageSize != DefaultSalePageSize {
		t.Fatalf("默认分页错误: %+v", page)
	}
	// page 保存被测分页查询的返回结果。
	if page, _ := service.ListSaleRecords(ctx, 7, 8, SaleListInput{PageSize: 5000}); page.PageSize != MaxSalePageSize {
		t.Fatalf("最大分页错误: %+v", page)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ListSaleRecords(ctx, 7, 8, SaleListInput{Status: "bogus"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("非法状态应为校验错误: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ListSaleRecords(ctx, 9, 8, SaleListInput{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("越权应被拒绝: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ListSaleRecords(ctx, 0, 8, SaleListInput{}); !errors.Is(err, ErrInvalidUser) {
		t.Fatalf("无效用户: %v", err)
	}
	repository.saleErr = errors.New("db down")
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ListSaleRecords(ctx, 7, 8, SaleListInput{}); !errors.Is(err, repository.saleErr) {
		t.Fatalf("仓储错误应透传: %v", err)
	}
}

// TestServiceExportUnsold 验证未售导出去空行、统一换行，且仅 data 类型可导出。
func TestServiceExportUnsold(t *testing.T) {
	// repository 是被测服务依赖的内存仓储替身。
	repository := &cardRepositoryStub{card: Card{ID: 8, UserID: 7, Type: "data", Name: "组/A", DataContent: "k1\r\n\r\n k2 \nk3\n"}}
	// service 是被测卡密应用服务。
	service := NewService(repository)
	// ctx 是测试使用的根上下文。
	ctx := context.Background()

	// err 保存被测调用返回的错误，用于断言成功或期望的失败；export 保存被测导出生成的文件内容。
	export, err := service.ExportUnsold(ctx, 7, 8)
	if err != nil || string(export.Body) != "k1\nk2\nk3\n" || !strings.HasPrefix(export.ContentType, "text/plain") {
		t.Fatalf("export=%+v err=%v", export, err)
	}
	if !strings.HasPrefix(export.Filename, "组_A-未售-") || !strings.HasSuffix(export.Filename, ".txt") {
		t.Fatalf("文件名应去掉路径字符: %q", export.Filename)
	}
	repository.card.Type = "text"
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ExportUnsold(ctx, 7, 8); !errors.Is(err, ErrNotDataType) {
		t.Fatalf("非 data 类型应拒绝: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ExportUnsold(ctx, 9, 8); !errors.Is(err, ErrForbidden) {
		t.Fatalf("越权应拒绝: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ExportUnsold(ctx, 0, 8); !errors.Is(err, ErrInvalidUser) {
		t.Fatalf("无效用户: %v", err)
	}
}

// TestServiceExportSold 验证已售 CSV 的 BOM、列头、状态标签、北京时间和公式注入防护。
func TestServiceExportSold(t *testing.T) {
	// repository 是被测服务依赖的内存仓储替身。
	repository := &cardRepositoryStub{card: Card{ID: 8, UserID: 7, Type: "data", Name: ""}, saleRecords: []SaleRecord{
		{Content: "=cmd|x", Status: SaleStatusSold, CardName: "组A", CookieID: "c1", OrderID: "o1", ItemID: "i1", BuyerID: "b,1", SoldAt: 1700000000},
		{Content: "plain", Status: SaleStatusReserved, CreatedAt: 1700000000},
		{Content: "empty-time", Status: SaleStatusReserved},
	}}
	// service 是被测卡密应用服务。
	service := NewService(repository)
	// ctx 是测试使用的根上下文。
	ctx := context.Background()

	// err 保存被测调用返回的错误，用于断言成功或期望的失败；export 保存被测导出生成的文件内容。
	export, err := service.ExportSold(ctx, 7, 8)
	if err != nil || !strings.HasPrefix(export.ContentType, "text/csv") || !strings.HasSuffix(export.Filename, ".csv") {
		t.Fatalf("export=%+v err=%v", export, err)
	}
	// body 保存导出文件或响应的正文。
	body := string(export.Body)
	if !strings.HasPrefix(body, "\xEF\xBB\xBF卡密,状态,卡密组") {
		t.Fatalf("应带 BOM 与列头: %q", body)
	}
	for /* want 是 CSV 中必须出现的片段 */ _, want := range []string{
		"'=cmd|x,已售,组A,c1,o1,i1,\"b,1\",2023-11-15 06:13:20", "plain,待核对,,,,,,2023-11-15 06:13:20", "empty-time,待核对,,,,,,\n",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("CSV 缺少 %q:\n%s", want, body)
		}
	}
	repository.saleErr = errors.New("db down")
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ExportSold(ctx, 7, 8); !errors.Is(err, repository.saleErr) {
		t.Fatalf("仓储错误应透传: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ExportSold(ctx, 9, 8); !errors.Is(err, ErrForbidden) {
		t.Fatalf("越权应拒绝: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.ExportSold(ctx, 0, 8); !errors.Is(err, ErrInvalidUser) {
		t.Fatalf("无效用户: %v", err)
	}
}

// TestCSVSafeAndFilename 验证公式前缀覆盖全部危险字符，且空名称回退为带时间戳的默认名。
func TestCSVSafeAndFilename(t *testing.T) {
	for /* value 是各类以危险字符开头的单元格 */ _, value := range []string{"=1", "+1", "-1", "@a", "\tx", "\rx"} {
		if got := csvSafe(value); got != "'"+value {
			t.Fatalf("csvSafe(%q)=%q", value, got)
		}
	}
	if csvSafe("") != "" || csvSafe("abc") != "abc" {
		t.Fatal("普通单元格不得改变")
	}
	// name 是当前表驱动场景的卡密组名称。
	if name := exportFilename("  ", "已售", "csv"); !strings.HasPrefix(name, "卡密") || !strings.HasSuffix(name, ".csv") {
		t.Fatalf("空名称应回退: %q", name)
	}
	// name 是当前表驱动场景的卡密组名称。
	if name := exportFilename("a\x01b:c", "未售", "txt"); !strings.HasPrefix(name, "a_b_c-未售-") {
		t.Fatalf("控制与路径字符应被替换: %q", name)
	}
}

// TestServiceSaleRecordsByOrder 验证订单维度查询的参数校验和仓储透传。
func TestServiceSaleRecordsByOrder(t *testing.T) {
	// repository 是被测服务依赖的内存仓储替身。
	repository := &cardRepositoryStub{saleRecords: []SaleRecord{{ID: 1, Content: "K"}}}
	// service 是被测卡密应用服务。
	service := NewService(repository)
	// ctx 是测试使用的根上下文。
	ctx := context.Background()

	// err 保存被测调用返回的错误，用于断言成功或期望的失败；records 保存读取到的台账记录，用于断言数量、状态与内容。
	records, err := service.SaleRecordsByOrder(ctx, 7, "c1", "o1")
	if err != nil || len(records) != 1 || repository.saleUserID != 7 || repository.saleOrderCookie != "c1" || repository.saleOrderID != "o1" {
		t.Fatalf("records=%+v err=%v repo=%+v", records, err, repository)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.SaleRecordsByOrder(ctx, 7, " ", "o1"); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("空账号应为校验错误: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.SaleRecordsByOrder(ctx, 7, "c1", ""); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("空订单号应为校验错误: %v", err)
	}
	// err 保存被测调用返回的错误，用于断言成功或期望的失败。
	if _, err := service.SaleRecordsByOrder(ctx, 0, "c1", "o1"); !errors.Is(err, ErrInvalidUser) {
		t.Fatalf("无效用户: %v", err)
	}
}

// TestServiceListAllSaleRecords 验证跨卡密组台账分页的校验、规范化与仓储透传。
func TestServiceListAllSaleRecords(t *testing.T) {
	// repository 是被测服务依赖的内存仓储替身。
	repository := &cardRepositoryStub{salePage: SalePage{Total: 4, Records: []SaleRecord{{ID: 9}}}}
	// service 是被测卡密应用服务。
	service := NewService(repository)
	// ctx 是测试使用的根上下文。
	ctx := context.Background()

	// page、err 保存被测全局分页查询的结果与错误。
	page, err := service.ListAllSaleRecords(ctx, 7, GlobalSaleListInput{
		CookieID: " c1 ", Status: SaleStatusSold, OrderID: " o1 ", BuyerID: " b1 ",
		Search: " k1 ", StartAt: 10, EndAt: 20, Page: 2, PageSize: 10,
	})
	if err != nil || page.Total != 4 || page.Page != 2 || page.PageSize != 10 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	// q 保存传给仓储的已规范化查询条件，CardID 为零表示跨卡密组。
	if q := repository.saleQuery; q.CardID != 0 || q.CookieID != "c1" || q.Status != SaleStatusSold || q.OrderID != "o1" ||
		q.BuyerID != "b1" || q.Search != "k1" || q.StartAt != 10 || q.EndAt != 20 || q.Limit != 10 || q.Offset != 10 {
		t.Fatalf("查询条件应被规范化: %+v", q)
	}
	if repository.saleUserID != 7 {
		t.Fatalf("必须带用户隔离: %d", repository.saleUserID)
	}
	// 非法页码、超限页大小、负数区间端点回落到默认值。
	if page, _ := service.ListAllSaleRecords(ctx, 7, GlobalSaleListInput{Page: -3, PageSize: 5000, CardID: -5, StartAt: -1, EndAt: -2}); page.Page != 1 ||
		page.PageSize != MaxSalePageSize || repository.saleQuery.CardID != 0 || repository.saleQuery.StartAt != 0 || repository.saleQuery.EndAt != 0 {
		t.Fatalf("规范化错误: %+v q=%+v", page, repository.saleQuery)
	}
	// 校验分支：无效用户、非法状态、非法时间范围。
	if _, invalidErr := service.ListAllSaleRecords(ctx, 0, GlobalSaleListInput{}); !errors.Is(invalidErr, ErrInvalidUser) {
		t.Fatalf("无效用户: %v", invalidErr)
	}
	// statusErr 保存非法状态校验结果，必须在调用仓储前拒绝。
	if _, statusErr := service.ListAllSaleRecords(ctx, 7, GlobalSaleListInput{Status: "bogus"}); !errors.As(statusErr, new(*ValidationError)) {
		t.Fatalf("非法状态应为校验错误: %v", statusErr)
	}
	// rangeErr 保存倒置时间区间校验结果，避免执行不合理查询。
	if _, rangeErr := service.ListAllSaleRecords(ctx, 7, GlobalSaleListInput{StartAt: 20, EndAt: 10}); !errors.As(rangeErr, new(*ValidationError)) {
		t.Fatalf("时间范围倒置应为校验错误: %v", rangeErr)
	}
	repository.saleErr = errors.New("db down")
	// repoErr 保存列表读取失败，必须保留仓储错误供调用方处理。
	if _, repoErr := service.ListAllSaleRecords(ctx, 7, GlobalSaleListInput{}); !errors.Is(repoErr, repository.saleErr) {
		t.Fatalf("仓储错误应透传: %v", repoErr)
	}
}

// TestServiceExportAllSold 验证跨卡密组导出的 BOM、列头、成本格式、公式注入防护与文件名范围。
func TestServiceExportAllSold(t *testing.T) {
	// repository 是被测服务依赖的内存仓储替身，返回 sold 与 reserved 各一条记录。
	repository := &cardRepositoryStub{saleRecords: []SaleRecord{
		{ID: 2, CardID: 8, CardName: "组A", CardType: "api", Content: "=cmd|x", Status: SaleStatusSold, RunID: 42,
			CookieID: "c1", OrderID: "o1", ItemID: "i1", BuyerID: "b1", BuyerName: "小明", BuyerNote: "月结, 老客户",
			CostCents: 250, SoldAt: 1700000000},
		{ID: 1, Status: SaleStatusReserved, Content: "plain", CreatedAt: 1700000000},
	}}
	// service 是被测卡密应用服务。
	service := NewService(repository)
	// ctx 是测试使用的根上下文。
	ctx := context.Background()

	// export、err 保存被测导出的文件内容与错误。
	export, err := service.ExportAllSold(ctx, 7, GlobalSaleListInput{Search: " k1 "})
	if err != nil || !strings.HasPrefix(export.ContentType, "text/csv") || !strings.HasPrefix(export.Filename, "全部卡密-已售-") ||
		!strings.HasSuffix(export.Filename, ".csv") {
		t.Fatalf("export=%+v err=%v", export, err)
	}
	// body 保存导出正文，用于断言 BOM、列头、成本与时间格式。
	body := string(export.Body)
	if !strings.HasPrefix(body, "\xEF\xBB\xBF卡密,状态,卡密组ID,卡密组,类型,账号,订单号,商品ID,买家ID,买家名称,买家备注,自动化运行ID,成本(元),售出时间(北京时间)") {
		t.Fatalf("应带 BOM 与完整列头: %q", body)
	}
	for /* want 是 CSV 中必须出现的片段 */ _, want := range []string{
		"'=cmd|x,已售,8,组A,api,c1,o1,i1,b1,小明,\"月结, 老客户\",42,2.50,2023-11-15 06:13:20",
		"plain,待核对,0,,,,,,,,,0,0.00,2023-11-15 06:13:20",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("CSV 缺少 %q:\n%s", want, body)
		}
	}
	// 导出不分页，但筛选条件仍要透传给仓储。
	if q := repository.saleQuery; q.Search != "k1" || repository.saleUserID != 7 {
		t.Fatalf("导出筛选条件错误: %+v user=%d", q, repository.saleUserID)
	}
	// 限定卡密组时文件名带卡密组标识。
	if scoped, scopedErr := service.ExportAllSold(ctx, 7, GlobalSaleListInput{CardID: 8}); scopedErr != nil ||
		!strings.HasPrefix(scoped.Filename, "全部卡密-已售-卡密组8-") {
		t.Fatalf("文件名范围错误: %+v err=%v", scoped, scopedErr)
	}
	// 校验与仓储错误分支。
	if _, invalidErr := service.ExportAllSold(ctx, 0, GlobalSaleListInput{}); !errors.Is(invalidErr, ErrInvalidUser) {
		t.Fatalf("无效用户: %v", invalidErr)
	}
	// statusErr 保存导出状态校验结果，非法筛选不得生成文件。
	if _, statusErr := service.ExportAllSold(ctx, 7, GlobalSaleListInput{Status: "bogus"}); !errors.As(statusErr, new(*ValidationError)) {
		t.Fatalf("非法状态应为校验错误: %v", statusErr)
	}
	repository.saleErr = errors.New("db down")
	// repoErr 保存导出读取失败，不能把故障伪装成空文件。
	if _, repoErr := service.ExportAllSold(ctx, 7, GlobalSaleListInput{}); !errors.Is(repoErr, repository.saleErr) {
		t.Fatalf("仓储错误应透传: %v", repoErr)
	}
}

// TestFormatCostYuan 验证成本按整数分换算为两位小数的元文本，覆盖负值与零值分支。
func TestFormatCostYuan(t *testing.T) {
	// cases 是表驱动的成本换算场景，want 是期望的元文本。
	cases := []struct {
		cents int64
		want  string
	}{
		{0, "0.00"}, {5, "0.05"}, {250, "2.50"}, {12345, "123.45"}, {-250, "-2.50"},
	}
	// item 是当前遍历的换算场景。
	for _, item := range cases {
		// got 是当前成本的实际元文本，与精确的整数分换算预期比较。
		if got := formatCostYuan(item.cents); got != item.want {
			t.Fatalf("formatCostYuan(%d)=%q want %q", item.cents, got, item.want)
		}
	}
}
