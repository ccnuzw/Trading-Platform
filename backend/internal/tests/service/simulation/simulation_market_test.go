package simulation_test

import (
	"context"
	"testing"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
)

// providerSpot 构造供应商现货报价价格项。
func providerSpot(amount, date, usage string) *simmodel.PriceInput {
	return &simmodel.PriceInput{
		Amount:          amount,
		BusinessDate:    date,
		PriceType:       simmodel.PriceTypeSpotQuote,
		Usage:           usage,
		Source:          simmodel.SourceProvider,
		DataSourceID:    "local-corn",
		ProviderQuoteID: "q-spot-" + date,
		Instrument:      "corn",
		Region:          "吉林",
		QuoteBasis:      "含税到厂",
		Currency:        simmodel.CurrencyCNY,
		Unit:            simmodel.UnitYuanPerTon,
		ObservedAt:      date + "T14:30:00+08:00",
		AvailableAt:     date + "T14:35:00+08:00",
		ReceivedAt:      date + "T14:36:00+08:00",
		Revision:        "spot-" + date + "-r1",
	}
}

// providerFutures 构造供应商期货收盘价价格项。
func providerFutures(amount, date, usage string) *simmodel.PriceInput {
	return &simmodel.PriceInput{
		Amount:          amount,
		BusinessDate:    date,
		PriceType:       simmodel.PriceTypeFuturesClose,
		Usage:           usage,
		Source:          simmodel.SourceProvider,
		DataSourceID:    "local-corn",
		ProviderQuoteID: "q-close-" + date,
		Instrument:      "C2705",
		Currency:        simmodel.CurrencyCNY,
		Unit:            simmodel.UnitYuanPerTon,
		ObservedAt:      date + "T15:00:00+08:00",
		AvailableAt:     date + "T15:05:00+08:00",
		ReceivedAt:      date + "T15:06:00+08:00",
		Revision:        "close-" + date + "-r1",
	}
}

// mixedSourceRequest 构造混合来源样例：起点价格为供应商报价，点价日期货价保留示例与人工。
func mixedSourceRequest() simmodel.RunRequest {
	req := runRequest()
	state := sampleState()
	state.SpotStart = *providerSpot("2380.00", "2027-03-01", simmodel.UsageReference)
	state.FuturesStart = *providerFutures("2300.00", "2027-03-01", simmodel.UsageReference)
	req.InitialState = state

	rise := risingScenario()
	rise.FutureSpotPrices["2027-03-30"] = providerSpot("2470.00", "2027-03-30", simmodel.UsageAssumption)
	req.Scenarios[0] = rise

	fall := fallingScenario()
	fall.FutureSpotPrices["2027-03-30"] = providerSpot("2290.00", "2027-03-30", simmodel.UsageAssumption)
	fall.PricingFutures = &simmodel.PriceInput{
		Amount:       "2150.00",
		BusinessDate: "2027-03-30",
		PriceType:    simmodel.PriceTypeFuturesReference,
		Usage:        simmodel.UsageAssumption,
		Source:       simmodel.SourceManual,
	}
	req.Scenarios[1] = fall
	return req
}

// TestService_Run_MixedSourcesAndReplay 核对混合来源计算、快照保留元数据与原快照复算一致。
func TestService_Run_MixedSourcesAndReplay(t *testing.T) {
	svc := simulation.NewService()
	req := mixedSourceRequest()
	result, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("混合来源运行不应失败: %v", err)
	}
	riseA := entryOf(t, result, "rise", "A")
	riseB := entryOf(t, result, "rise", "B")
	if riseA.Breakdown == nil || riseA.Breakdown.GrossProfit != "1090000.00" {
		t.Fatalf("方案 A 上涨情景毛利应为 1090000.00，实际 %+v", riseA.Breakdown)
	}
	if riseB.Breakdown == nil || riseB.Breakdown.GrossProfit != "250000.00" {
		t.Fatalf("方案 B 上涨情景毛利应为 250000.00，实际 %+v", riseB.Breakdown)
	}

	snapshot := result.Snapshot
	if snapshot.Input.InitialState.SpotStart.Source != simmodel.SourceProvider {
		t.Fatalf("快照应保留供应商来源，实际 %+v", snapshot.Input.InitialState.SpotStart)
	}
	if snapshot.Input.InitialState.SpotStart.Revision != "spot-2027-03-01-r1" ||
		snapshot.Input.InitialState.SpotStart.DataSourceID != "local-corn" {
		t.Fatalf("快照应保留修订与来源标识，实际 %+v", snapshot.Input.InitialState.SpotStart)
	}
	if snapshot.Input.Scenarios[1].PricingFutures.Source != simmodel.SourceManual {
		t.Fatalf("同一运行应可混用人工假设，实际 %+v", snapshot.Input.Scenarios[1].PricingFutures)
	}

	replayReq := snapshot.Input
	replay, err := svc.Run(context.Background(), replayReq)
	if err != nil {
		t.Fatalf("按原快照复算不应失败: %v", err)
	}
	if replay.RunID == result.RunID {
		t.Fatalf("原快照复算应生成新的运行标识，实际均为 %s", result.RunID)
	}
	if replay.SnapshotID != result.SnapshotID {
		t.Fatalf("原快照与规则版本复算应得到相同快照指纹，实际 %s vs %s", replay.SnapshotID, result.SnapshotID)
	}
	replayB := entryOf(t, replay, "rise", "B")
	if replayB.Breakdown == nil || replayB.Breakdown.GrossProfit != "250000.00" {
		t.Fatalf("复算方案 B 毛利应保持一致，实际 %+v", replayB.Breakdown)
	}
}

// TestService_Run_ProviderPriceValidation 核对供应商价格字段校验与来源类型匹配。
func TestService_Run_ProviderPriceValidation(t *testing.T) {
	cases := []struct {
		name   string
		change func(req *simmodel.RunRequest)
	}{
		{"缺少来源标识", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.DataSourceID = "" }},
		{"缺少合约标识", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.Instrument = "" }},
		{"币种不支持", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.Currency = "USD" }},
		{"单位不支持", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.Unit = "分/千克" }},
		{"现货缺少地区", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.Region = "" }},
		{"现货缺少口径", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.QuoteBasis = "" }},
		{"缺少观测时间", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.ObservedAt = "" }},
		{"缺少接收时间", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.ReceivedAt = "" }},
		{"可得时间格式错误", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.AvailableAt = "2027-03-01 14:35" }},
		{"供应商现货价格类型错误", func(req *simmodel.RunRequest) {
			req.InitialState.SpotStart.PriceType = simmodel.PriceTypeSpotReference
		}},
		{"供应商期货价格类型错误", func(req *simmodel.RunRequest) {
			req.InitialState.FuturesStart.PriceType = simmodel.PriceTypeFuturesReference
		}},
		{"人工价格使用供应商类型", func(req *simmodel.RunRequest) {
			req.InitialState.SpotStart = simmodel.PriceInput{
				Amount: "2380.00", BusinessDate: "2027-03-01",
				PriceType: simmodel.PriceTypeSpotQuote, Usage: simmodel.UsageReference, Source: simmodel.SourceManual,
			}
		}},
		{"来源不在允许集合", func(req *simmodel.RunRequest) { req.InitialState.SpotStart.Source = "broker" }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			req := mixedSourceRequest()
			tt.change(&req)
			_, err := simulation.NewService().Run(context.Background(), req)
			wantErrCode(t, err, errcode.ErrBadRequest.Code)
		})
	}
}

// TestService_ExpandScenarios_ClearsProviderMetadata 核对情景展开改写价格时清空供应商元数据。
func TestService_ExpandScenarios_ClearsProviderMetadata(t *testing.T) {
	base := risingScenario()
	base.FutureSpotPrices["2027-03-30"] = providerSpot("2470.00", "2027-03-30", simmodel.UsageAssumption)
	base.FutureSpotPrices["2027-03-15"] = providerSpot("2400.00", "2027-03-15", simmodel.UsageAssumption)
	base.PricingFutures = providerFutures("2450.00", "2027-03-30", simmodel.UsageAssumption)
	req := simmodel.ScenarioExpandRequest{
		SchemaVersion: simmodel.SchemaVersion,
		CaseType:      simmodel.CaseTypeCornBasisSale,
		InitialState:  sampleState(),
		BaseScenario:  base,
		Variations: []simmodel.ScenarioVariation{{
			Name: "上涨 50",
			Changes: []simmodel.ScenarioChange{
				{Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "50.00"},
				{Field: simmodel.ChangeFieldPricingFutures, Date: "2027-03-30", Delta: "50.00"},
			},
		}},
	}
	result, err := simulation.NewService().ExpandScenarios(context.Background(), req)
	if err != nil {
		t.Fatalf("情景展开不应失败: %v", err)
	}
	scenario := result.Scenarios[0]
	changedSpot := scenario.FutureSpotPrices["2027-03-30"]
	if changedSpot.Source != simmodel.SourceManual || changedSpot.PriceType != simmodel.PriceTypeSpotReference {
		t.Fatalf("修改后的采购价应成为人工参考类型假设，实际 %+v", changedSpot)
	}
	if changedSpot.DataSourceID != "" || changedSpot.Revision != "" || changedSpot.ObservedAt != "" {
		t.Fatalf("修改后的采购价不应保留供应商元数据，实际 %+v", changedSpot)
	}
	if scenario.PricingFutures.Source != simmodel.SourceManual ||
		scenario.PricingFutures.PriceType != simmodel.PriceTypeFuturesReference ||
		scenario.PricingFutures.Revision != "" {
		t.Fatalf("修改后的点价日期货价应清空供应商元数据，实际 %+v", scenario.PricingFutures)
	}
	untouched := scenario.FutureSpotPrices["2027-03-15"]
	if untouched.Source != simmodel.SourceProvider || untouched.Revision != "spot-2027-03-15-r1" {
		t.Fatalf("未修改的采购价应沿用供应商来源与元数据，实际 %+v", untouched)
	}
}
