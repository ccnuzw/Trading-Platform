// Package simulation_test 用表驱动测试核对玉米推演的手算样例与边界验收。
package simulation_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"testing"
	"time"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
)

// samplePricingDate 是手算样例的点价日。
const samplePricingDate = "2027-03-30"

// price 构造一项示例来源的价格输入。
func price(amount, date, priceType, usage string) simmodel.PriceInput {
	return simmodel.PriceInput{
		Amount:       amount,
		BusinessDate: date,
		PriceType:    priceType,
		Usage:        usage,
		Source:       simmodel.SourceExample,
	}
}

// futureSpot 构造一项未来采购参考价：来源示例、用途假设。
func futureSpot(amount, date string) *simmodel.PriceInput {
	item := price(amount, date, simmodel.PriceTypeSpotReference, simmodel.UsageAssumption)
	return &item
}

// pricingFutures 构造一项点价日期货参考价：来源示例、用途假设。
func pricingFutures(amount string) *simmodel.PriceInput {
	item := price(amount, samplePricingDate, simmodel.PriceTypeFuturesReference, simmodel.UsageAssumption)
	return &item
}

// sampleState 是手算样例的初始状态：销售 10,000 吨、基差 +30、已采 3,000 吨成本 2,350。
func sampleState() simmodel.InitialState {
	return simmodel.InitialState{
		StartDate:           "2027-03-01",
		PricingStartDate:    "2027-03-01",
		PricingDeadline:     "2027-03-30",
		DeliveryDeadline:    "2027-04-30",
		SaleTons:            10000,
		ContractBasis:       "30.00",
		PurchasedTons:       3000,
		PurchasedUnitCost:   "2350.00",
		SpotStart:           price("2380.00", "2027-03-01", simmodel.PriceTypeSpotReference, simmodel.UsageReference),
		FuturesStart:        price("2300.00", "2027-03-01", simmodel.PriceTypeFuturesReference, simmodel.UsageReference),
		FuturesContractCode: "C2705",
		ContractMultiplier:  10,
	}
}

// risingScenario 是上涨情景：点价日采购价 2,470、点价日期货价 2,450。
func risingScenario() simmodel.Scenario {
	return simmodel.Scenario{
		ID:               "rise",
		Name:             "上涨",
		PricingDate:      "2027-03-30",
		FutureSpotPrices: map[string]*simmodel.PriceInput{"2027-03-30": futureSpot("2470.00", "2027-03-30")},
		PricingFutures:   pricingFutures("2450.00"),
	}
}

// fallingScenario 是下跌情景：点价日采购价 2,290、点价日期货价 2,150。
func fallingScenario() simmodel.Scenario {
	return simmodel.Scenario{
		ID:               "fall",
		Name:             "下跌",
		PricingDate:      "2027-03-30",
		FutureSpotPrices: map[string]*simmodel.PriceInput{"2027-03-30": futureSpot("2290.00", "2027-03-30")},
		PricingFutures:   pricingFutures("2150.00"),
	}
}

// strategyA 是方案 A：起点采购 7,000 吨、不套保。
func strategyA() simmodel.Strategy {
	return simmodel.Strategy{
		ID:              "A",
		Name:            "立即采购",
		PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}},
	}
}

// strategyB 是方案 B：起点与点价日各 3,500 吨、目标套保 3,500 吨。
func strategyB() simmodel.Strategy {
	return simmodel.Strategy{
		ID:   "B",
		Name: "分批采购",
		PurchaseBatches: []simmodel.PurchaseBatch{
			{Date: "2027-03-01", Tons: 3500},
			{Date: "2027-03-30", Tons: 3500},
		},
		TargetHedgeTons: 3500,
	}
}

// handCalculatedCase 是一条测试用例。
type handCalculatedCase struct {
	name          string
	scenario      simmodel.Scenario
	strategy      simmodel.Strategy
	saleUnitPrice string
	saleRevenue   string
	purchasedCost string
	plannedCost   string
	totalCost     string
	hedgePnL      string
	grossProfit   string
	hedgeLots     int
	uncoveredTons int
}

// handCalculatedCases 返回本组测试用例。
func handCalculatedCases() []handCalculatedCase {
	return []handCalculatedCase{
		{
			name:          "上涨情景方案A",
			scenario:      risingScenario(),
			strategy:      strategyA(),
			saleUnitPrice: "2480.00",
			saleRevenue:   "24800000.00",
			purchasedCost: "7050000.00",
			plannedCost:   "16660000.00",
			totalCost:     "23710000.00",
			hedgePnL:      "0.00",
			grossProfit:   "1090000.00",
			hedgeLots:     0,
			uncoveredTons: 10000,
		},
		{
			name:          "上涨情景方案B",
			scenario:      risingScenario(),
			strategy:      strategyB(),
			saleUnitPrice: "2480.00",
			saleRevenue:   "24800000.00",
			purchasedCost: "7050000.00",
			plannedCost:   "16975000.00",
			totalCost:     "24025000.00",
			hedgePnL:      "-525000.00",
			grossProfit:   "250000.00",
			hedgeLots:     350,
			uncoveredTons: 6500,
		},
		{
			name:          "下跌情景方案A",
			scenario:      fallingScenario(),
			strategy:      strategyA(),
			saleUnitPrice: "2180.00",
			saleRevenue:   "21800000.00",
			purchasedCost: "7050000.00",
			plannedCost:   "16660000.00",
			totalCost:     "23710000.00",
			hedgePnL:      "0.00",
			grossProfit:   "-1910000.00",
			hedgeLots:     0,
			uncoveredTons: 10000,
		},
		{
			name:          "下跌情景方案B",
			scenario:      fallingScenario(),
			strategy:      strategyB(),
			saleUnitPrice: "2180.00",
			saleRevenue:   "21800000.00",
			purchasedCost: "7050000.00",
			plannedCost:   "16345000.00",
			totalCost:     "23395000.00",
			hedgePnL:      "525000.00",
			grossProfit:   "-1070000.00",
			hedgeLots:     350,
			uncoveredTons: 6500,
		},
	}
}

// TestEvaluate_HandCalculatedSample 逐项核对手算样例的金额、手数与未覆盖吨数。
func TestEvaluate_HandCalculatedSample(t *testing.T) {
	for _, tt := range handCalculatedCases() {
		t.Run(tt.name, func(t *testing.T) {
			result := simulation.Evaluate(sampleState(), tt.scenario, tt.strategy)
			if result.Status != simmodel.StatusValid {
				t.Fatalf("期望有效结果，实际状态 %s：%+v", result.Status, result.Issues)
			}
			breakdown := result.Amounts.Model()
			assertAmount(t, "销售单价", breakdown.SaleUnitPrice, tt.saleUnitPrice)
			assertAmount(t, "销售收入", breakdown.SaleRevenue, tt.saleRevenue)
			assertAmount(t, "已采成本", breakdown.PurchasedCost, tt.purchasedCost)
			assertAmount(t, "新增采购成本", breakdown.PlannedPurchaseCost, tt.plannedCost)
			assertAmount(t, "总采购成本", breakdown.TotalPurchaseCost, tt.totalCost)
			assertAmount(t, "套保损益", breakdown.HedgePnL, tt.hedgePnL)
			assertAmount(t, "预计毛利", breakdown.GrossProfit, tt.grossProfit)
			if breakdown.HedgeLots != tt.hedgeLots {
				t.Fatalf("套保手数应为 %d，实际 %d", tt.hedgeLots, breakdown.HedgeLots)
			}
			if breakdown.UncoveredTons != tt.uncoveredTons {
				t.Fatalf("未覆盖吨数应为 %d，实际 %d", tt.uncoveredTons, breakdown.UncoveredTons)
			}
		})
	}
}

// boundaryCase 是一条测试用例。
type boundaryCase struct {
	name        string
	mutate      func(state *simmodel.InitialState, scenario *simmodel.Scenario, strategy *simmodel.Strategy)
	scenario    simmodel.Scenario
	strategy    simmodel.Strategy
	wantStatus  string
	wantReason  string
	wantField   string
	wantDate    string
	wantGross   string
	wantLots    int
	wantUncover int
}

// boundaryCases 返回本组测试用例。
func boundaryCases() []boundaryCase {
	cases := make([]boundaryCase, 0)
	cases = append(cases, boundaryBasicCases()...)
	cases = append(cases, boundaryContractCases()...)
	cases = append(cases, boundaryPriceCases()...)
	return cases
}

// boundaryBasicCases 是一组测试用例。
func boundaryBasicCases() []boundaryCase {
	return []boundaryCase{
		{
			name: "套保目标改为3505吨仍是350手",
			mutate: func(_ *simmodel.InitialState, _ *simmodel.Scenario, strategy *simmodel.Strategy) {
				strategy.TargetHedgeTons = 3505
			},
			wantStatus:  simmodel.StatusValid,
			wantGross:   "250000.00",
			wantLots:    350,
			wantUncover: 6500,
		},
		{
			name: "上涨情景缺少点价日采购价时方案B不可算",
			mutate: func(_ *simmodel.InitialState, scenario *simmodel.Scenario, _ *simmodel.Strategy) {
				scenario.FutureSpotPrices = map[string]*simmodel.PriceInput{"2027-03-30": nil}
			},
			wantStatus: simmodel.StatusMissingOrInvalidInput,
			wantReason: simmodel.ReasonMissingPrice,
			wantField:  simmodel.FieldFutureSpotPrices,
			wantDate:   "2027-03-30",
		},
		{
			name: "采购日超出交付截止日违反约束",
			mutate: func(_ *simmodel.InitialState, _ *simmodel.Scenario, strategy *simmodel.Strategy) {
				strategy.PurchaseBatches = []simmodel.PurchaseBatch{
					{Date: "2027-03-01", Tons: 3500},
					{Date: "2027-05-10", Tons: 3500},
				}
			},
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPurchaseDateOutOfRange,
			wantField:  simmodel.FieldPurchaseBatches,
			wantDate:   "2027-05-10",
		},
		{
			name: "点价日超出点价截止日违反约束",
			mutate: func(_ *simmodel.InitialState, scenario *simmodel.Scenario, _ *simmodel.Strategy) {
				scenario.PricingDate = "2027-04-15"
			},
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPricingDateOutOfWindow,
			wantField:  simmodel.FieldPricingDate,
			wantDate:   "2027-04-15",
		},
		{
			name: "点价日早于起始日违反约束",
			mutate: func(state *simmodel.InitialState, scenario *simmodel.Scenario, _ *simmodel.Strategy) {
				state.StartDate = "2027-03-10"
				scenario.PricingDate = "2027-03-05"
			},
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPricingDateOutOfWindow,
			wantField:  simmodel.FieldPricingDate,
			wantDate:   "2027-03-05",
		},
	}
}

// boundaryContractCases 是一组测试用例。
func boundaryContractCases() []boundaryCase {
	return []boundaryCase{
		{
			name: "采购总量与待采数量不一致",
			mutate: func(_ *simmodel.InitialState, _ *simmodel.Scenario, strategy *simmodel.Strategy) {
				strategy.PurchaseBatches = []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 6000}}
			},
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPurchaseTotalMismatch,
			wantField:  simmodel.FieldPurchaseBatches,
		},
		{
			name: "单批采购量非正",
			mutate: func(_ *simmodel.InitialState, _ *simmodel.Scenario, strategy *simmodel.Strategy) {
				strategy.PurchaseBatches = []simmodel.PurchaseBatch{
					{Date: "2027-03-01", Tons: 7000},
					{Date: "2027-03-30", Tons: 0},
				}
			},
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPurchaseTonsNotPositive,
			wantField:  simmodel.FieldPurchaseBatches,
			wantDate:   "2027-03-30",
		},
		{
			name: "目标套保吨数超出销售吨数",
			mutate: func(_ *simmodel.InitialState, _ *simmodel.Scenario, strategy *simmodel.Strategy) {
				strategy.TargetHedgeTons = 10001
			},
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonTargetHedgeOutOfRange,
			wantField:  simmodel.FieldTargetHedgeTons,
		},
		{
			name: "既违反约束又缺价时先报告约束",
			mutate: func(_ *simmodel.InitialState, scenario *simmodel.Scenario, strategy *simmodel.Strategy) {
				scenario.FutureSpotPrices = nil
				strategy.PurchaseBatches = []simmodel.PurchaseBatch{
					{Date: "2027-03-01", Tons: 3500},
					{Date: "2027-05-10", Tons: 3500},
				}
			},
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPurchaseDateOutOfRange,
			wantField:  simmodel.FieldPurchaseBatches,
			wantDate:   "2027-05-10",
		},
		{
			name: "销售单价非正时不可计算",
			mutate: func(state *simmodel.InitialState, _ *simmodel.Scenario, _ *simmodel.Strategy) {
				state.ContractBasis = "-2500.00"
			},
			scenario:   fallingScenario(),
			strategy:   strategyA(),
			wantStatus: simmodel.StatusMissingOrInvalidInput,
			wantReason: simmodel.ReasonNonPositiveSalePrice,
			wantField:  simmodel.FieldPricingFutures,
			wantDate:   "2027-03-30",
		},
	}
}

// boundaryPriceCases 是一组测试用例。
func boundaryPriceCases() []boundaryCase {
	return []boundaryCase{
		{
			name: "点价日期货价缺失时不可计算",
			mutate: func(_ *simmodel.InitialState, scenario *simmodel.Scenario, _ *simmodel.Strategy) {
				scenario.PricingFutures = nil
			},
			wantStatus: simmodel.StatusMissingOrInvalidInput,
			wantReason: simmodel.ReasonMissingPrice,
			wantField:  simmodel.FieldPricingFutures,
			wantDate:   "2027-03-30",
		},
		{
			name: "点价日期货价无效时不可计算",
			mutate: func(_ *simmodel.InitialState, scenario *simmodel.Scenario, _ *simmodel.Strategy) {
				scenario.PricingFutures = pricingFutures("0")
			},
			wantStatus: simmodel.StatusMissingOrInvalidInput,
			wantReason: simmodel.ReasonInvalidPrice,
			wantField:  simmodel.FieldPricingFutures,
			wantDate:   "2027-03-30",
		},
		{
			name: "已采量等于销售量时允许空采购批次",
			mutate: func(state *simmodel.InitialState, _ *simmodel.Scenario, strategy *simmodel.Strategy) {
				state.PurchasedTons = 10000
				strategy.PurchaseBatches = nil
				strategy.TargetHedgeTons = 0
			},
			strategy:    simmodel.Strategy{ID: "empty", Name: "不新增采购"},
			wantStatus:  simmodel.StatusValid,
			wantGross:   "1300000.00",
			wantLots:    0,
			wantUncover: 10000,
		},
		{
			name: "同日起点与点价时套保损益为零",
			mutate: func(_ *simmodel.InitialState, scenario *simmodel.Scenario, strategy *simmodel.Strategy) {
				scenario.PricingDate = "2027-03-01"
				scenario.PricingFutures = nil
				strategy.PurchaseBatches = []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}}
				strategy.TargetHedgeTons = 3500
			},
			strategy: simmodel.Strategy{
				ID:              "hedge",
				PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}},
				TargetHedgeTons: 3500,
			},
			// 点价日等于起点时改用 futures_start = 2,300 点价，销售单价 2,330。
			wantStatus:  simmodel.StatusValid,
			wantGross:   "-410000.00",
			wantLots:    350,
			wantUncover: 6500,
		}}
}

// TestEvaluate_Boundaries 覆盖手算样例列出的边界验收与三层失败语义。
func TestEvaluate_Boundaries(t *testing.T) {
	for _, tt := range boundaryCases() {
		t.Run(tt.name, func(t *testing.T) {
			state, scenario, strategy := boundaryInput(tt)
			assertBoundaryResult(t, simulation.Evaluate(state, scenario, strategy), tt)
		})
	}
}

// boundaryInput 按用例准备一份初始状态、情景与方案。
func boundaryInput(tt boundaryCase) (simmodel.InitialState, simmodel.Scenario, simmodel.Strategy) {
	state, scenario, strategy := sampleState(), risingScenario(), strategyB()
	if tt.scenario.ID != "" {
		scenario = tt.scenario
	}
	if tt.strategy.ID != "" {
		strategy = tt.strategy
	}
	if tt.mutate != nil {
		tt.mutate(&state, &scenario, &strategy)
	}
	return state, scenario, strategy
}

// assertBoundaryResult 断言无效项的问题明细或有效项的金额与覆盖吨数。
func assertBoundaryResult(t *testing.T, result simulation.EvalResult, tt boundaryCase) {
	t.Helper()
	if result.Status != tt.wantStatus {
		t.Fatalf("状态应为 %s，实际 %s：%+v", tt.wantStatus, result.Status, result.Issues)
	}
	if tt.wantStatus != simmodel.StatusValid {
		assertIssue(t, result.Issues, tt.wantReason, tt.wantField, tt.wantDate)
		if result.Amounts != nil {
			t.Fatal("无效项不应带金额明细")
		}
		return
	}
	breakdown := result.Amounts.Model()
	assertAmount(t, "预计毛利", breakdown.GrossProfit, tt.wantGross)
	if breakdown.HedgeLots != tt.wantLots {
		t.Fatalf("套保手数应为 %d，实际 %d", tt.wantLots, breakdown.HedgeLots)
	}
	if breakdown.UncoveredTons != tt.wantUncover {
		t.Fatalf("未覆盖吨数应为 %d，实际 %d", tt.wantUncover, breakdown.UncoveredTons)
	}
}

// TestEvaluate_AmountOverflow 覆盖金额溢出：宁可报不可计算，也不返回回绕后的数字。
func TestEvaluate_AmountOverflow(t *testing.T) {
	state := sampleState()
	state.SaleTons = 9_000_000_000_000_000_000
	state.PurchasedTons = 0
	state.PurchasedUnitCost = ""
	strategy := simmodel.Strategy{
		ID:              "huge",
		PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: state.SaleTons}},
	}
	result := simulation.Evaluate(state, risingScenario(), strategy)
	if result.Status != simmodel.StatusMissingOrInvalidInput {
		t.Fatalf("状态应为 %s，实际 %s", simmodel.StatusMissingOrInvalidInput, result.Status)
	}
	assertIssue(t, result.Issues, simmodel.ReasonAmountOutOfRange, simmodel.FieldSaleTons, "")
}

// TestEvaluate_InvalidMultiplier 覆盖直接调用时乘数非正：不 panic，按不可计算处理。
func TestEvaluate_InvalidMultiplier(t *testing.T) {
	state := sampleState()
	state.ContractMultiplier = 0
	result := simulation.Evaluate(state, risingScenario(), strategyB())
	if result.Status != simmodel.StatusMissingOrInvalidInput {
		t.Fatalf("状态应为 %s，实际 %s", simmodel.StatusMissingOrInvalidInput, result.Status)
	}
	assertIssue(t, result.Issues, simmodel.ReasonInvalidContractMultiplier, simmodel.FieldContractMultiplier, "")
}

// TestEvaluate_ExplicitHedgeRollover 核对实际节点开仓、移仓平旧开新与平仓累计损益。
func TestEvaluate_ExplicitHedgeRollover(t *testing.T) {
	strategy := simmodel.Strategy{ID: "roll", PurchaseBatches: strategyA().PurchaseBatches, HedgeActions: []simmodel.HedgeAction{
		{Date: "2027-03-01", ContractCode: "C2705", Action: simmodel.HedgeActionOpen, Direction: simmodel.HedgeDirectionShort, Lots: 350, Price: price("2300.00", "2027-03-01", simmodel.PriceTypeFuturesReference, simmodel.UsageAssumption)},
		{Date: "2027-03-15", ContractCode: "C2705", Action: simmodel.HedgeActionClose, Direction: simmodel.HedgeDirectionShort, Lots: 350, Price: price("2400.00", "2027-03-15", simmodel.PriceTypeFuturesReference, simmodel.UsageAssumption)},
		{Date: "2027-03-15", ContractCode: "C2707", Action: simmodel.HedgeActionOpen, Direction: simmodel.HedgeDirectionShort, Lots: 350, Price: price("2410.00", "2027-03-15", simmodel.PriceTypeFuturesReference, simmodel.UsageAssumption)},
		{Date: "2027-03-30", ContractCode: "C2707", Action: simmodel.HedgeActionClose, Direction: simmodel.HedgeDirectionShort, Lots: 350, Price: price("2450.00", "2027-03-30", simmodel.PriceTypeFuturesReference, simmodel.UsageAssumption)},
	}}
	result := simulation.Evaluate(sampleState(), risingScenario(), strategy)
	if result.Status != simmodel.StatusValid {
		t.Fatalf("移仓应可计算: %+v", result.Issues)
	}
	b := result.Amounts.Model()
	assertAmount(t, "分段套保损益", b.HedgePnL, "-490000.00") // (2300-2400 + 2410-2450) × 350 × 10
	if len(b.Hedge.Actions) != 4 || b.Hedge.CoveredTons != 3500 {
		t.Fatalf("节点结果不完整: %+v", b.Hedge)
	}
}

// TestEvaluate_SubstitutePricing 核对逾期代点价采用显式官方收盘价，不读取交易日历或网络。
func TestEvaluate_SubstitutePricing(t *testing.T) {
	s := risingScenario()
	s.PricingMethod = simmodel.PricingMethodSubstitute
	s.PricingDate = "2027-03-31"
	s.PricingFutures = &simmodel.PriceInput{Amount: "2460.00", BusinessDate: "2027-03-31", PriceType: simmodel.PriceTypeFuturesClose, Usage: simmodel.UsageAssumption, Source: simmodel.SourceManual}
	result := simulation.Evaluate(sampleState(), s, strategyA())
	if result.Status != simmodel.StatusValid {
		t.Fatalf("代点价应按显式收盘价计算: %+v", result.Issues)
	}
	assertAmount(t, "代点销售单价", result.Amounts.Model().SaleUnitPrice, "2490.00")
}

// assertAmount 断言金额文本。
func assertAmount(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s 应为 %s，实际 %s", label, want, got)
	}
}

// assertIssue 断言问题明细里有指定原因、字段与日期（空字符串表示不检查）。
func assertIssue(t *testing.T, issues []simmodel.Issue, reason, field, date string) {
	t.Helper()
	for _, issue := range issues {
		if issue.Reason != reason {
			continue
		}
		if field != "" && issue.Field != field {
			continue
		}
		if date != "" && issue.Date != date {
			continue
		}
		return
	}
	t.Fatalf("问题明细缺少 reason=%s field=%s date=%s，实际：%+v", reason, field, date, issues)
}

// wantErrCode 断言业务错误码（T6：比 Code，不比错误指针）。
func wantErrCode(t *testing.T, err error, code int) {
	t.Helper()
	if code == 0 {
		if err != nil {
			t.Fatalf("期望成功，实际返回错误：%v", err)
		}
		return
	}
	var biz *errcode.Error
	if !errors.As(err, &biz) || biz.Code != code {
		t.Fatalf("期望错误码 %d，实际：%v", code, err)
	}
}

// runRequest 构造样例运行请求：两个情景、两个方案、方案 A 为对照。
func runRequest() simmodel.RunRequest {
	return simmodel.RunRequest{
		SchemaVersion:      simmodel.SchemaVersion,
		DraftRevision:      7,
		CaseType:           simmodel.CaseTypeCornBasisSale,
		InitialState:       sampleState(),
		Scenarios:          []simmodel.Scenario{risingScenario(), fallingScenario()},
		Strategies:         []simmodel.Strategy{strategyA(), strategyB()},
		BaselineStrategyID: "A",
	}
}

// entryOf 取某情景下某方案的组合结果。
func entryOf(t *testing.T, result *simmodel.RunResult, scenarioID, strategyID string) simmodel.StrategyEntry {
	t.Helper()
	for _, scenario := range result.ScenarioResults {
		if scenario.ScenarioID != scenarioID {
			continue
		}
		for _, entry := range scenario.Entries {
			if entry.StrategyID == strategyID {
				return entry
			}
		}
	}
	t.Fatalf("情景 %s 下没有方案 %s 的结果", scenarioID, strategyID)
	return simmodel.StrategyEntry{}
}

// summaryOf 取某方案的跨情景汇总。
func summaryOf(t *testing.T, result *simmodel.RunResult, strategyID string) simmodel.StrategySummary {
	t.Helper()
	for _, summary := range result.StrategySummaries {
		if summary.StrategyID == strategyID {
			return summary
		}
	}
	t.Fatalf("没有方案 %s 的汇总", strategyID)
	return simmodel.StrategySummary{}
}

// TestService_Run_HandCalculatedSample 核对排名、对照毛利差与跨情景毛利范围。
func TestService_Run_HandCalculatedSample(t *testing.T) {
	svc := simulation.NewService()
	result, err := svc.Run(context.Background(), runRequest())
	wantErrCode(t, err, 0)

	if result.RunID == "" {
		t.Fatal("运行结果应带运行标识")
	}
	if result.Snapshot.RuleVersion != simmodel.RuleVersionCornBasisSaleV2 {
		t.Fatalf("快照应记下实际规则版本，实际 %s", result.Snapshot.RuleVersion)
	}
	if len(result.Snapshot.Input.Strategies) != 2 || result.Snapshot.Input.Strategies[0].ID != "A" {
		t.Fatal("快照应保留原提交的方案标识与顺序")
	}

	// 上涨情景：A 最优，B 少 840,000 元。
	rising := result.ScenarioResults[0]
	if len(rising.BestStrategyIDs) != 1 || rising.BestStrategyIDs[0] != "A" {
		t.Fatalf("上涨情景最优应为 A，实际 %v", rising.BestStrategyIDs)
	}
	risingA := entryOf(t, result, "rise", "A")
	risingB := entryOf(t, result, "rise", "B")
	if risingA.Rank == nil || *risingA.Rank != 1 {
		t.Fatalf("上涨情景 A 应排第 1，实际 %v", risingA.Rank)
	}
	if risingB.Rank == nil || *risingB.Rank != 2 {
		t.Fatalf("上涨情景 B 应排第 2，实际 %v", risingB.Rank)
	}
	assertAmount(t, "上涨情景 A 对照差", risingA.BaselineDelta, "0.00")
	assertAmount(t, "上涨情景 B 对照差", risingB.BaselineDelta, "-840000.00")
	if risingB.BaselineStatus != simmodel.BaselineComparable {
		t.Fatalf("上涨情景 B 的对照状态应为 comparable，实际 %s", risingB.BaselineStatus)
	}

	// 下跌情景：B 最优，比对照高 840,000 元。
	falling := result.ScenarioResults[1]
	if len(falling.BestStrategyIDs) != 1 || falling.BestStrategyIDs[0] != "B" {
		t.Fatalf("下跌情景最优应为 B，实际 %v", falling.BestStrategyIDs)
	}
	fallingB := entryOf(t, result, "fall", "B")
	assertAmount(t, "下跌情景 B 对照差", fallingB.BaselineDelta, "840000.00")

	// 跨情景毛利范围。
	summaryA := summaryOf(t, result, "A")
	if summaryA.ValidScenarioCount != 2 || summaryA.ScenarioCount != 2 {
		t.Fatalf("方案 A 应覆盖 2/2 情景，实际 %d/%d", summaryA.ValidScenarioCount, summaryA.ScenarioCount)
	}
	assertAmount(t, "方案 A 最低毛利", summaryA.MinGrossProfit, "-1910000.00")
	assertAmount(t, "方案 A 最高毛利", summaryA.MaxGrossProfit, "1090000.00")
	assertAmount(t, "方案 A 毛利差额", summaryA.GrossProfitRange, "3000000.00")

	summaryB := summaryOf(t, result, "B")
	assertAmount(t, "方案 B 最低毛利", summaryB.MinGrossProfit, "-1070000.00")
	assertAmount(t, "方案 B 最高毛利", summaryB.MaxGrossProfit, "250000.00")
	assertAmount(t, "方案 B 毛利差额", summaryB.GrossProfitRange, "1320000.00")
}

// switchPointCase 是一条测试用例。
type switchPointCase struct {
	name       string
	request    func(req *simmodel.RunRequest)
	wantStatus string
	wantTie    string
	wantBelow  string
	wantAbove  string
	wantDom    string
	wantReason string
	wantField  string
}

// switchPointCases 返回本组测试用例。
func switchPointCases() []switchPointCase {
	return []switchPointCase{
		{
			name:       "区间内交点2230元每吨",
			wantStatus: simmodel.SwitchStatusCrossing,
			wantTie:    "2230.00",
			wantBelow:  "B",
			wantAbove:  "A",
		},
		{
			name: "区间从2230开始时报告端点持平",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.LowerPrice = "2230.00"
			},
			wantStatus: simmodel.SwitchStatusBoundaryTie,
			wantTie:    "2230.00",
			wantBelow:  "B",
			wantAbove:  "A",
		},
		{
			name: "区间缩到2300至2500时A始终占优",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.LowerPrice = "2300.00"
			},
			wantStatus: simmodel.SwitchStatusNoCrossing,
			wantDom:    "A",
		},
		{
			name: "区间上限落在交点上时报告端点持平",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.UpperPrice = "2230.00"
				req.SwitchPoint.LowerPrice = "2100.00"
			},
			wantStatus: simmodel.SwitchStatusBoundaryTie,
			wantTie:    "2230.00",
			wantBelow:  "B",
			wantAbove:  "A",
		},
		{
			name: "删去固定价格时返回所缺字段",
			request: func(req *simmodel.RunRequest) {
				req.Scenarios[0].PricingFutures = nil
			},
			wantStatus: simmodel.SwitchStatusUnavailable,
			wantReason: simmodel.ReasonMissingPrice,
			wantField:  simmodel.FieldPricingFutures,
		},
	}
}

// TestService_Run_SwitchPoint 核对切换点：交点、端点持平、始终占优、始终持平与无法计算。
func TestService_Run_SwitchPoint(t *testing.T) {
	for _, tt := range switchPointCases() {
		t.Run(tt.name, func(t *testing.T) {
			result, point := runSwitchPointCase(t, tt)
			assertSwitchPoint(t, point, tt)
			if tt.wantReason != "" {
				return
			}
			// 切换点只做试算，原情景结果继续按原输入展示。
			assertAmount(t, "原情景方案 B 毛利", entryOf(t, result, "rise", "B").Breakdown.GrossProfit, "250000.00")
		})
	}
}

// runSwitchPointCase 用上涨情景跑一次带切换点的运行。
func runSwitchPointCase(t *testing.T, tt switchPointCase) (*simmodel.RunResult, *simmodel.SwitchPointResult) {
	t.Helper()
	req := runRequest()
	req.Scenarios = []simmodel.Scenario{risingScenario()}
	req.SwitchPoint = &simmodel.SwitchPointRequest{
		ScenarioID:   "rise",
		StrategyAID:  "A",
		StrategyBID:  "B",
		PurchaseDate: "2027-03-30",
		LowerPrice:   "2100.00",
		UpperPrice:   "2500.00",
	}
	if tt.request != nil {
		tt.request(&req)
	}
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)
	if result.SwitchPointResult == nil {
		t.Fatal("应返回切换点结果")
	}
	return result, result.SwitchPointResult
}

// assertSwitchPoint 断言切换点状态、持平价、两侧占优方案与问题明细。
func assertSwitchPoint(t *testing.T, point *simmodel.SwitchPointResult, tt switchPointCase) {
	t.Helper()
	if point.Status != tt.wantStatus {
		t.Fatalf("切换点状态应为 %s，实际 %s", tt.wantStatus, point.Status)
	}
	if tt.wantTie != "" {
		assertAmount(t, "持平价", point.TiePrice, tt.wantTie)
	}
	if tt.wantBelow != "" && point.BelowStrategyID != tt.wantBelow {
		t.Fatalf("低于临界价的占优方案应为 %s，实际 %s", tt.wantBelow, point.BelowStrategyID)
	}
	if tt.wantAbove != "" && point.AboveStrategyID != tt.wantAbove {
		t.Fatalf("高于临界价的占优方案应为 %s，实际 %s", tt.wantAbove, point.AboveStrategyID)
	}
	if tt.wantDom != "" && point.DominantStrategyID != tt.wantDom {
		t.Fatalf("始终占优的方案应为 %s，实际 %s", tt.wantDom, point.DominantStrategyID)
	}
	if tt.wantReason != "" {
		assertIssue(t, point.Issues, tt.wantReason, tt.wantField, "")
	}
}

// TestService_Run_SwitchPointAdjacentPrices 覆盖交点无法用分表示时返回相邻可输入价格。
func TestService_Run_SwitchPointAdjacentPrices(t *testing.T) {
	state := sampleState()
	scenario := simmodel.Scenario{
		ID:          "rise",
		Name:        "上涨",
		PricingDate: "2027-03-30",
		FutureSpotPrices: map[string]*simmodel.PriceInput{
			"2027-03-15": futureSpot("2300.00", "2027-03-15"),
			"2027-03-20": futureSpot("2400.01", "2027-03-20"),
			"2027-03-30": futureSpot("2470.00", "2027-03-30"),
		},
		PricingFutures: pricingFutures("2450.00"),
	}
	// A 全在点价日买；B 在 03-15 与 03-20 各买 2,000 吨、其余在点价日买。
	// 毛利差 = 4,000 × p − 9,400,020，根为 2350.005 元/吨，落在 2350.00 与 2350.01 之间。
	strategyA := simmodel.Strategy{
		ID:              "A",
		PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-30", Tons: 7000}},
	}
	strategyB := simmodel.Strategy{
		ID: "B",
		PurchaseBatches: []simmodel.PurchaseBatch{
			{Date: "2027-03-15", Tons: 2000},
			{Date: "2027-03-20", Tons: 2000},
			{Date: "2027-03-30", Tons: 3000},
		},
	}
	req := simmodel.RunRequest{
		SchemaVersion: simmodel.SchemaVersion,
		CaseType:      simmodel.CaseTypeCornBasisSale,
		InitialState:  state,
		Scenarios:     []simmodel.Scenario{scenario},
		Strategies:    []simmodel.Strategy{strategyA, strategyB},
		SwitchPoint: &simmodel.SwitchPointRequest{
			ScenarioID:   "rise",
			StrategyAID:  "A",
			StrategyBID:  "B",
			PurchaseDate: "2027-03-30",
			LowerPrice:   "2300.00",
			UpperPrice:   "2400.00",
		},
	}
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)

	point := result.SwitchPointResult
	if point.Status != simmodel.SwitchStatusCrossing {
		t.Fatalf("状态应为 crossing，实际 %s", point.Status)
	}
	if point.TiePrice != "" {
		t.Fatalf("交点不能用分表示时不应给出持平价，实际 %s", point.TiePrice)
	}
	assertAmount(t, "较低可输入价格", point.AdjacentBelowPrice, "2350.00")
	assertAmount(t, "较高可输入价格", point.AdjacentAbovePrice, "2351.00")
	if point.BelowStrategyID != "A" || point.AboveStrategyID != "B" {
		t.Fatalf("2350.00 处 A 应占优、2350.01 处 B 应占优，实际 below=%s above=%s",
			point.BelowStrategyID, point.AboveStrategyID)
	}
}

// TestService_Run_SwitchPointAlwaysTied 覆盖区间内始终持平。
func TestService_Run_SwitchPointAlwaysTied(t *testing.T) {
	scenario := risingScenario()
	// 03-10 与起点同价：两个方案在点价日买同样吨数、其他成本也相同，毛利差恒为零。
	scenario.FutureSpotPrices["2027-03-10"] = futureSpot("2380.00", "2027-03-10")
	strategyA := simmodel.Strategy{
		ID: "A",
		PurchaseBatches: []simmodel.PurchaseBatch{
			{Date: "2027-03-01", Tons: 3500},
			{Date: "2027-03-30", Tons: 3500},
		},
	}
	strategyB := simmodel.Strategy{
		ID: "B",
		PurchaseBatches: []simmodel.PurchaseBatch{
			{Date: "2027-03-10", Tons: 3500},
			{Date: "2027-03-30", Tons: 3500},
		},
	}
	req := simmodel.RunRequest{
		SchemaVersion: simmodel.SchemaVersion,
		CaseType:      simmodel.CaseTypeCornBasisSale,
		InitialState:  sampleState(),
		Scenarios:     []simmodel.Scenario{scenario},
		Strategies:    []simmodel.Strategy{strategyA, strategyB},
		SwitchPoint: &simmodel.SwitchPointRequest{
			ScenarioID:   "rise",
			StrategyAID:  "A",
			StrategyBID:  "B",
			PurchaseDate: "2027-03-30",
			LowerPrice:   "2100.00",
			UpperPrice:   "2500.00",
		},
	}
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)
	point := result.SwitchPointResult
	if point.Status != simmodel.SwitchStatusAlwaysTied {
		t.Fatalf("状态应为 always_tied，实际 %s", point.Status)
	}
	if point.TiePrice != "" || point.DominantStrategyID != "" {
		t.Fatalf("始终持平时不应给出持平价或占优方案：%+v", point)
	}
}

// TestService_Run_SwitchPointRejects 覆盖切换点的请求级错误。
func TestService_Run_SwitchPointRejects(t *testing.T) {
	tests := []struct {
		name    string
		request func(req *simmodel.RunRequest)
		want    int
	}{
		{
			name: "情景引用不存在",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.ScenarioID = "missing"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "方案引用不存在",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.StrategyBID = "missing"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "两个方案指向同一动作",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.StrategyBID = "A"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "采购日未被任一方案使用",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.PurchaseDate = "2027-04-01"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "采购日为起点",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.PurchaseDate = "2027-03-01"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "下限不小于上限",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.LowerPrice = "2500.00"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "区间端点非正",
			request: func(req *simmodel.RunRequest) {
				req.SwitchPoint.LowerPrice = "0"
			},
			want: errcode.ErrBadRequest.Code,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := runRequest()
			req.Scenarios = []simmodel.Scenario{risingScenario()}
			req.SwitchPoint = &simmodel.SwitchPointRequest{
				ScenarioID:   "rise",
				StrategyAID:  "A",
				StrategyBID:  "B",
				PurchaseDate: "2027-03-30",
				LowerPrice:   "2100.00",
				UpperPrice:   "2500.00",
			}
			tt.request(&req)
			_, err := simulation.NewService().Run(context.Background(), req)
			wantErrCode(t, err, tt.want)
		})
	}
}

// flatScenario 的点价日采购价与起点同价：两个不同动作的方案会得到相同毛利。
func flatScenario() simmodel.Scenario {
	return simmodel.Scenario{
		ID:               "flat",
		Name:             "持平",
		PricingDate:      "2027-03-30",
		FutureSpotPrices: map[string]*simmodel.PriceInput{"2027-03-30": futureSpot("2380.00", "2027-03-30")},
		PricingFutures:   pricingFutures("2450.00"),
	}
}

// TestService_Run_RanksAndTies 覆盖并列名次跳号、无有效方案与对照不可算。
func TestService_Run_RanksAndTies(t *testing.T) {
	// 方案 A 与 C 动作不同但毛利相同，D 更低。
	strategyA := simmodel.Strategy{
		ID:              "A",
		PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}},
	}
	strategyC := simmodel.Strategy{
		ID:              "C",
		PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-30", Tons: 7000}},
	}
	strategyD := simmodel.Strategy{
		ID:              "D",
		PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}},
		TargetHedgeTons: 3500,
	}
	req := simmodel.RunRequest{
		SchemaVersion:      simmodel.SchemaVersion,
		CaseType:           simmodel.CaseTypeCornBasisSale,
		InitialState:       sampleState(),
		Scenarios:          []simmodel.Scenario{flatScenario()},
		Strategies:         []simmodel.Strategy{strategyA, strategyC, strategyD},
		BaselineStrategyID: "A",
	}
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)

	scenario := result.ScenarioResults[0]
	if len(scenario.BestStrategyIDs) != 2 || scenario.BestStrategyIDs[0] != "A" || scenario.BestStrategyIDs[1] != "C" {
		t.Fatalf("并列第一应为 A 与 C，实际 %v", scenario.BestStrategyIDs)
	}
	wantRanks := []int{1, 1, 3}
	wantOrder := []string{"A", "C", "D"}
	for index, entry := range scenario.Entries {
		if entry.StrategyID != wantOrder[index] {
			t.Fatalf("第 %d 项应为 %s，实际 %s", index+1, wantOrder[index], entry.StrategyID)
		}
		if entry.Rank == nil || *entry.Rank != wantRanks[index] {
			t.Fatalf("%s 的名次应为 %d，实际 %v", entry.StrategyID, wantRanks[index], entry.Rank)
		}
	}
	// 并列后名次跳号：第三名的毛利必须低于前两名。
	if scenario.Entries[2].Breakdown.GrossProfit == scenario.Entries[0].Breakdown.GrossProfit {
		t.Fatal("第三名不应与并列第一同额")
	}
}

// TestService_Run_NoValidStrategy 覆盖一个情景没有有效候选时最优项留空。
func TestService_Run_NoValidStrategy(t *testing.T) {
	req := runRequest()
	req.Scenarios = []simmodel.Scenario{fallingScenario()}
	// 点价日期货价缺失：两个方案在该情景都无法计算。
	req.Scenarios[0].PricingFutures = nil
	req.BaselineStrategyID = "A"
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)

	scenario := result.ScenarioResults[0]
	if len(scenario.BestStrategyIDs) != 0 {
		t.Fatalf("无有效方案时最优项应为空，实际 %v", scenario.BestStrategyIDs)
	}
	if len(scenario.Entries) != 2 {
		t.Fatalf("失败组合应保留在结果中，实际 %d 项", len(scenario.Entries))
	}
	for _, entry := range scenario.Entries {
		if entry.Status != simmodel.StatusMissingOrInvalidInput {
			t.Fatalf("%s 的状态应为 %s，实际 %s", entry.StrategyID, simmodel.StatusMissingOrInvalidInput, entry.Status)
		}
		if entry.Rank != nil || entry.Breakdown != nil {
			t.Fatalf("%s 是无效项，不应带排名或金额", entry.StrategyID)
		}
		if len(entry.Issues) == 0 || entry.Issues[0].StrategyID != entry.StrategyID {
			t.Fatalf("%s 的问题明细应标明适用方案，实际 %+v", entry.StrategyID, entry.Issues)
		}
	}
	summary := summaryOf(t, result, "A")
	if summary.ValidScenarioCount != 0 || len(summary.MissingScenarioIDs) != 1 {
		t.Fatalf("方案 A 应报告缺失情景，实际 %+v", summary)
	}
	if summary.MinGrossProfit != "" || summary.GrossProfitRange != "" {
		t.Fatalf("覆盖不完整时不应给出毛利区间，实际 %+v", summary)
	}
}

// TestService_Run_BaselineUnavailable 覆盖对照缺价时其他候选仍排名、对照差留空并给原因。
func TestService_Run_BaselineUnavailable(t *testing.T) {
	req := runRequest()
	req.Scenarios = []simmodel.Scenario{risingScenario()}
	// 删掉点价日采购价：方案 A 只用起点价仍可算，方案 B 缺价不可算。
	req.Scenarios[0].FutureSpotPrices = nil
	req.BaselineStrategyID = "B"
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)

	scenario := result.ScenarioResults[0]
	if len(scenario.BestStrategyIDs) != 1 || scenario.BestStrategyIDs[0] != "A" {
		t.Fatalf("有效候选仍应排名，实际最优 %v", scenario.BestStrategyIDs)
	}
	entryA := entryOf(t, result, "rise", "A")
	if entryA.BaselineStatus != simmodel.BaselineUnavailable {
		t.Fatalf("对照不可算时状态应为 baseline_unavailable，实际 %s", entryA.BaselineStatus)
	}
	if entryA.BaselineDelta != "" {
		t.Fatalf("对照不可算时毛利差应为空，实际 %s", entryA.BaselineDelta)
	}
	assertIssue(t, entryA.BaselineIssues, simmodel.ReasonMissingPrice, simmodel.FieldFutureSpotPrices, "2027-03-30")

	summaryA := summaryOf(t, result, "A")
	assertAmount(t, "方案 A 毛利", summaryA.MinGrossProfit, "1090000.00")
	summaryB := summaryOf(t, result, "B")
	if len(summaryB.MissingScenarioIDs) != 1 || summaryB.MissingScenarioIDs[0] != "rise" {
		t.Fatalf("方案 B 应报告缺失情景 rise，实际 %+v", summaryB)
	}
}

// TestService_Run_Dedup 覆盖动作相同的方案只算一次、别名映射与别名作为对照。
func TestService_Run_Dedup(t *testing.T) {
	duplicate := simmodel.Strategy{
		ID:   "A2",
		Name: "手工重复方案",
		PurchaseBatches: []simmodel.PurchaseBatch{
			{Date: "2027-03-01", Tons: 3000},
			{Date: "2027-03-01", Tons: 4000},
		},
	}
	req := runRequest()
	req.Strategies = []simmodel.Strategy{strategyA(), strategyB(), duplicate}
	// 对照指向被合并的别名，应解析到代表方案 A。
	req.BaselineStrategyID = "A2"
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)

	if result.Snapshot.StrategyAliases["A2"] != "A" {
		t.Fatalf("别名映射应把 A2 指向 A，实际 %v", result.Snapshot.StrategyAliases)
	}
	if len(result.StrategySummaries) != 2 {
		t.Fatalf("去重后应有 2 个方案汇总，实际 %d", len(result.StrategySummaries))
	}
	if len(result.ScenarioResults[0].Entries) != 2 {
		t.Fatalf("去重后每个情景应有 2 个组合，实际 %d", len(result.ScenarioResults[0].Entries))
	}
	entryA := entryOf(t, result, "rise", "A")
	assertAmount(t, "别名对照解析后 A 的对照差", entryA.BaselineDelta, "0.00")
	entryB := entryOf(t, result, "rise", "B")
	assertAmount(t, "别名对照解析后 B 的对照差", entryB.BaselineDelta, "-840000.00")
}

// runRejectCase 是一条测试用例。
type runRejectCase struct {
	name    string
	request func(req *simmodel.RunRequest)
	want    int
}

// runRejectCases 返回本组测试用例。
func runRejectCases() []runRejectCase {
	cases := make([]runRejectCase, 0)
	cases = append(cases, runHeaderRejectCases()...)
	cases = append(cases, runStateRejectCases()...)
	cases = append(cases, runInputRejectCases()...)
	return cases
}

// runHeaderRejectCases 是一组测试用例。
func runHeaderRejectCases() []runRejectCase {
	return []runRejectCase{
		{
			name: "输入格式版本不可用",
			request: func(req *simmodel.RunRequest) {
				req.SchemaVersion = 2
			},
			want: errcode.ErrSimulationSchemaVersionUnsupported.Code,
		},
		{
			name: "规则版本不可用",
			request: func(req *simmodel.RunRequest) {
				req.RuleVersion = "corn_basis_sale_v9"
			},
			want: errcode.ErrSimulationRuleVersionUnsupported.Code,
		},
		{
			name: "不支持的案例类型",
			request: func(req *simmodel.RunRequest) {
				req.CaseType = "soybean_basis_sale"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "情景为空",
			request: func(req *simmodel.RunRequest) {
				req.Scenarios = nil
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "候选为空",
			request: func(req *simmodel.RunRequest) {
				req.Strategies = nil
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "情景标识重复",
			request: func(req *simmodel.RunRequest) {
				req.Scenarios = []simmodel.Scenario{risingScenario(), risingScenario()}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "方案标识重复",
			request: func(req *simmodel.RunRequest) {
				req.Strategies = []simmodel.Strategy{strategyA(), strategyA()}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "销售吨数非正",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.SaleTons = 0
			},
			want: errcode.ErrBadRequest.Code,
		},
	}
}

// runStateRejectCases 是一组测试用例。
func runStateRejectCases() []runRejectCase {
	return []runRejectCase{
		{
			name: "已采数量超过销售吨数",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.PurchasedTons = 10001
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "有已采量时缺已采成本",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.PurchasedUnitCost = ""
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "点价窗口顺序颠倒",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.PricingStartDate = "2027-03-31"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "点价截止日晚于交付截止日",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.DeliveryDeadline = "2027-03-20"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "起始日晚于点价截止日",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.StartDate = "2027-04-01"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "合约乘数非正",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.ContractMultiplier = 0
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "缺合约代码",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.FuturesContractCode = ""
			},
			want: errcode.ErrBadRequest.Code,
		},
	}
}

// runInputRejectCases 是一组测试用例。
func runInputRejectCases() []runRejectCase {
	return []runRejectCase{
		{
			name: "起点采购价非正",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.SpotStart.Amount = "0"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "起点价格业务日期与起始日不一致",
			request: func(req *simmodel.RunRequest) {
				req.InitialState.SpotStart.BusinessDate = "2027-03-02"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "价格来源不合法",
			request: func(req *simmodel.RunRequest) {
				req.Scenarios[0].PricingFutures.Source = "provider"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "情景价格日期不合法",
			request: func(req *simmodel.RunRequest) {
				req.Scenarios[0].FutureSpotPrices["2027-03-30"] = futureSpot("2470.00", "2027-03-30")
				req.Scenarios[0].FutureSpotPrices["2027-13-01"] = futureSpot("2470.00", "2027-13-01")
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "对照方案引用不存在",
			request: func(req *simmodel.RunRequest) {
				req.BaselineStrategyID = "missing"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "方案批次日期格式不合法",
			request: func(req *simmodel.RunRequest) {
				req.Strategies[0].PurchaseBatches[0].Date = "2027/03/01"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "单个方案批次数超过上限",
			request: func(req *simmodel.RunRequest) {
				batches := make([]simmodel.PurchaseBatch, 0, simulation.MaxStrategyBatches+1)
				for index := 0; index <= simulation.MaxStrategyBatches; index++ {
					batches = append(batches, simmodel.PurchaseBatch{Date: "2027-03-01", Tons: 1})
				}
				req.Strategies[0].PurchaseBatches = batches
			},
			want: errcode.ErrSimulationBudgetExceeded.Code,
		}}
}

// TestService_Run_RequestRejects 覆盖运行请求的整次拒绝。
func TestService_Run_RequestRejects(t *testing.T) {
	for _, tt := range runRejectCases() {
		t.Run(tt.name, func(t *testing.T) {
			req := runRequest()
			tt.request(&req)
			_, err := simulation.NewService().Run(context.Background(), req)
			wantErrCode(t, err, tt.want)
		})
	}
}

type cancelAfterChecksContext struct {
	checks int
	after  int
}

func (c *cancelAfterChecksContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *cancelAfterChecksContext) Done() <-chan struct{}       { return nil }
func (c *cancelAfterChecksContext) Value(any) any               { return nil }
func (c *cancelAfterChecksContext) Err() error {
	c.checks++
	if c.checks > c.after {
		return context.Canceled
	}
	return nil
}

// TestService_Run_CanceledInsideStrategyLoop verifies cancellation is observed after scenario evaluation has begun.
func TestService_Run_CanceledInsideStrategyLoop(t *testing.T) {
	req := runRequest()
	req.Scenarios = []simmodel.Scenario{risingScenario()}
	req.Strategies = []simmodel.Strategy{strategyA(), strategyB()}
	req.BaselineStrategyID = ""
	req.SwitchPoint = nil
	ctx := &cancelAfterChecksContext{after: 3}
	_, err := simulation.NewService().Run(ctx, req)
	wantErrCode(t, err, errcode.ErrSimulationCanceled.Code)
	if ctx.checks < 4 {
		t.Fatalf("expected cancellation check inside strategy loop, got %d checks", ctx.checks)
	}
}

// TestService_Run_ScenarioPriceEntryBudget verifies the service-level future price payload limit and exact boundary.
func TestService_Run_ScenarioPriceEntryBudget(t *testing.T) {
	makePrices := func(count int) map[string]*simmodel.PriceInput {
		prices := make(map[string]*simmodel.PriceInput, count)
		start := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
		for index := 0; index < count; index++ {
			prices[start.AddDate(0, 0, index).Format("2006-01-02")] = nil
		}
		return prices
	}

	atLimit := runRequest()
	atLimit.Scenarios = []simmodel.Scenario{risingScenario()}
	atLimit.Scenarios[0].FutureSpotPrices = makePrices(simulation.MaxScenarioPriceEntries)
	atLimit.Strategies = []simmodel.Strategy{strategyA()}
	atLimit.BaselineStrategyID = ""
	atLimit.SwitchPoint = nil
	_, err := simulation.NewService().Run(context.Background(), atLimit)
	wantErrCode(t, err, 0)

	overLimit := atLimit
	overLimit.Scenarios = append([]simmodel.Scenario(nil), atLimit.Scenarios...)
	overLimit.Scenarios[0].FutureSpotPrices = makePrices(simulation.MaxScenarioPriceEntries + 1)
	_, err = simulation.NewService().Run(context.Background(), overLimit)
	wantErrCode(t, err, errcode.ErrSimulationBudgetExceeded.Code)
}

// TestService_Run_Budget 覆盖刚好达到组合上限、超限与请求取消。
func TestService_Run_Budget(t *testing.T) {
	svc := simulation.NewService()

	// 刚好达到上限：100 个情景 × 20 个候选 = 2,000 个组合。
	atLimit := runRequest()
	atLimit.Scenarios = make([]simmodel.Scenario, 0, 100)
	for index := 0; index < 100; index++ {
		scenario := risingScenario()
		scenario.ID = "scenario-" + strconv.Itoa(index)
		atLimit.Scenarios = append(atLimit.Scenarios, scenario)
	}
	atLimit.Strategies = make([]simmodel.Strategy, 0, 20)
	for index := 0; index < 20; index++ {
		atLimit.Strategies = append(atLimit.Strategies, simmodel.Strategy{
			ID:              "strategy-" + strconv.Itoa(index),
			PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}},
			TargetHedgeTons: index * 500,
		})
	}
	atLimit.BaselineStrategyID = ""
	result, err := svc.Run(context.Background(), atLimit)
	wantErrCode(t, err, 0)
	if len(result.ScenarioResults) != 100 {
		t.Fatalf("刚好达到上限时应全部评估，实际 %d 个情景", len(result.ScenarioResults))
	}

	// 超限：再加一个情景。
	overLimit := atLimit
	extra := risingScenario()
	extra.ID = "scenario-over"
	overLimit.Scenarios = append(append([]simmodel.Scenario{}, atLimit.Scenarios...), extra)
	_, err = svc.Run(context.Background(), overLimit)
	wantErrCode(t, err, errcode.ErrSimulationBudgetExceeded.Code)

	// 请求取消：计算前先响应取消，不做无用功。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = svc.Run(ctx, runRequest())
	wantErrCode(t, err, errcode.ErrSimulationCanceled.Code)
}

// TestService_Run_Deterministic 覆盖同一快照复算生成不同运行标识，但快照、规则与全部计算结果一致。
func TestService_Run_Deterministic(t *testing.T) {
	svc := simulation.NewService()
	first, err := svc.Run(context.Background(), runRequest())
	wantErrCode(t, err, 0)
	second, err := svc.Run(context.Background(), runRequest())
	wantErrCode(t, err, 0)

	if first.RunID == second.RunID {
		t.Fatalf("同一快照两次运行应生成不同运行标识：%s", first.RunID)
	}
	if first.SnapshotID == "" || first.SnapshotID != second.SnapshotID {
		t.Fatalf("同一快照应得到相同快照指纹：%s 与 %s", first.SnapshotID, second.SnapshotID)
	}
	if first.Snapshot.RuleVersion != second.Snapshot.RuleVersion {
		t.Fatalf("同一快照复算规则版本应一致：%s 与 %s", first.Snapshot.RuleVersion, second.Snapshot.RuleVersion)
	}
	if !reflect.DeepEqual(first.ScenarioResults, second.ScenarioResults) {
		t.Fatalf("同一快照复算的金额、状态和排序应完全一致：%+v / %+v", first.ScenarioResults, second.ScenarioResults)
	}
	if !reflect.DeepEqual(first.StrategySummaries, second.StrategySummaries) || !reflect.DeepEqual(first.SwitchPointResult, second.SwitchPointResult) {
		t.Fatalf("同一快照复算的汇总与切换点应完全一致：%+v / %+v", first, second)
	}
}

// candidateRequest 是手算样例的候选生成请求：两个采购日、首批 3,500 吨、两个套保档位。
func candidateRequest() simmodel.CandidateRequest {
	return simmodel.CandidateRequest{
		SchemaVersion:    simmodel.SchemaVersion,
		CaseType:         simmodel.CaseTypeCornBasisSale,
		InitialState:     sampleState(),
		PurchaseDates:    []string{"2027-03-30", "2027-03-01"},
		HedgeTonsOptions: []int{0, 3500},
		Split: &simmodel.CandidateSplit{
			EarlyDate:        "2027-03-01",
			LateDate:         "2027-03-30",
			EarlyTonsOptions: []int{3500},
		},
	}
}

// TestService_GenerateCandidates_Sample 核对样例生成六个候选及其动作。
func TestService_GenerateCandidates_Sample(t *testing.T) {
	result, err := simulation.NewService().GenerateCandidates(context.Background(), candidateRequest())
	wantErrCode(t, err, 0)

	if len(result.Strategies) != 6 {
		t.Fatalf("样例应生成 6 个候选，实际 %d", len(result.Strategies))
	}
	if result.Scope.GeneratedCount != 6 || result.Scope.CandidateCount != 6 || result.Scope.DuplicateCount != 0 {
		t.Fatalf("生成范围应记下 6/6/0，实际 %+v", result.Scope)
	}
	if len(result.Scope.PurchaseDates) != 2 || result.Scope.PurchaseDates[0] != "2027-03-01" {
		t.Fatalf("采购日期应排序后保留，实际 %v", result.Scope.PurchaseDates)
	}

	wantIDs := []string{
		"single-2027-03-01-hedge-0",
		"single-2027-03-01-hedge-3500",
		"single-2027-03-30-hedge-0",
		"single-2027-03-30-hedge-3500",
		"split-2027-03-01-3500-2027-03-30-hedge-0",
		"split-2027-03-01-3500-2027-03-30-hedge-3500",
	}
	for index, want := range wantIDs {
		if result.Strategies[index].ID != want {
			t.Fatalf("第 %d 个候选应为 %s，实际 %s", index+1, want, result.Strategies[index].ID)
		}
	}
	// 最后一个候选的动作就是手算样例的方案 B。
	last := result.Strategies[5]
	if len(last.PurchaseBatches) != 2 || last.PurchaseBatches[0].Tons != 3500 || last.PurchaseBatches[1].Date != "2027-03-30" {
		t.Fatalf("分批候选的动作不对：%+v", last.PurchaseBatches)
	}
	if last.TargetHedgeTons != 3500 {
		t.Fatalf("分批候选的套保档位应为 3500，实际 %d", last.TargetHedgeTons)
	}
	if result.Strategies[0].PurchaseBatches[0].Tons != 7000 || result.Strategies[0].TargetHedgeTons != 0 {
		t.Fatalf("首个候选应为立即采购 7,000 吨且不套保：%+v", result.Strategies[0])
	}
}

// TestService_GenerateCandidates_Dedup 覆盖按实际整手去重与空采购安排。
func TestService_GenerateCandidates_Dedup(t *testing.T) {
	// 3,500 与 3,505 吨在 10 吨/手时都是 350 手，只保留首次出现的方案。
	req := candidateRequest()
	req.Split = nil
	req.HedgeTonsOptions = []int{3500, 3505}
	result, err := simulation.NewService().GenerateCandidates(context.Background(), req)
	wantErrCode(t, err, 0)

	if len(result.Strategies) != 2 {
		t.Fatalf("两个采购日 × 去重后的套保档位应为 2 个候选，实际 %d", len(result.Strategies))
	}
	if result.Scope.GeneratedCount != 4 || result.Scope.DuplicateCount != 2 {
		t.Fatalf("应记下展开 4 个、去重 2 个，实际 %+v", result.Scope)
	}
	if len(result.Dedup) != 2 || result.Dedup[0].RepresentativeID != "single-2027-03-01-hedge-3500" {
		t.Fatalf("去重关联应指向首次出现的方案，实际 %+v", result.Dedup)
	}

	// 待采数量为 0 时采购动作只有空安排，各日期合并为一个候选。
	empty := candidateRequest()
	empty.Split = nil
	empty.InitialState.PurchasedTons = 10000
	emptyResult, err := simulation.NewService().GenerateCandidates(context.Background(), empty)
	wantErrCode(t, err, 0)
	if len(emptyResult.Strategies) != 2 {
		t.Fatalf("空采购安排应按套保档位保留 2 个候选，实际 %d", len(emptyResult.Strategies))
	}
	if len(emptyResult.Strategies[0].PurchaseBatches) != 0 {
		t.Fatalf("待采数量为 0 时不应有采购批次，实际 %+v", emptyResult.Strategies[0].PurchaseBatches)
	}
}

// candidateRejectCase 是一条测试用例。
type candidateRejectCase struct {
	name    string
	request func(req *simmodel.CandidateRequest)
	want    int
}

// candidateRejectCases 返回本组测试用例。
func candidateRejectCases() []candidateRejectCase {
	cases := make([]candidateRejectCase, 0)
	cases = append(cases, candidateTierRejectCases()...)
	cases = append(cases, candidateSplitRejectCases()...)
	return cases
}

// candidateTierRejectCases 是一组测试用例。
func candidateTierRejectCases() []candidateRejectCase {
	return []candidateRejectCase{
		{
			name: "采购日期为空",
			request: func(req *simmodel.CandidateRequest) {
				req.PurchaseDates = nil
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "采购日期格式不合法",
			request: func(req *simmodel.CandidateRequest) {
				req.PurchaseDates = []string{"2027/03/01"}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "采购日期超出交付截止日",
			request: func(req *simmodel.CandidateRequest) {
				req.PurchaseDates = []string{"2027-05-10"}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "套保档位为空",
			request: func(req *simmodel.CandidateRequest) {
				req.HedgeTonsOptions = nil
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "套保档位超出销售吨数",
			request: func(req *simmodel.CandidateRequest) {
				req.HedgeTonsOptions = []int{0, 10001}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "套保档位为负",
			request: func(req *simmodel.CandidateRequest) {
				req.HedgeTonsOptions = []int{-1}
			},
			want: errcode.ErrBadRequest.Code,
		},
	}
}

// candidateSplitRejectCases 是一组测试用例。
func candidateSplitRejectCases() []candidateRejectCase {
	return []candidateRejectCase{
		{
			name: "分批日期顺序颠倒",
			request: func(req *simmodel.CandidateRequest) {
				req.Split.EarlyDate = "2027-03-30"
				req.Split.LateDate = "2027-03-01"
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "分批首批吨数等于待采数量",
			request: func(req *simmodel.CandidateRequest) {
				req.Split.EarlyTonsOptions = []int{7000}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "分批首批吨数为零",
			request: func(req *simmodel.CandidateRequest) {
				req.Split.EarlyTonsOptions = []int{0}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "待采数量为零时不能分批",
			request: func(req *simmodel.CandidateRequest) {
				req.InitialState.PurchasedTons = 10000
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "输入格式版本不可用",
			request: func(req *simmodel.CandidateRequest) {
				req.SchemaVersion = 3
			},
			want: errcode.ErrSimulationSchemaVersionUnsupported.Code,
		},
		{
			name: "展开数量超限",
			request: func(req *simmodel.CandidateRequest) {
				req.PurchaseDates = marchDates(20)
				req.HedgeTonsOptions = make([]int, 0, 11)
				for index := 0; index <= 10; index++ {
					req.HedgeTonsOptions = append(req.HedgeTonsOptions, index*500)
				}
			},
			want: errcode.ErrSimulationBudgetExceeded.Code,
		}}
}

// TestService_GenerateCandidates_Rejects 覆盖候选生成的请求级错误与预算上限。
func TestService_GenerateCandidates_Rejects(t *testing.T) {
	for _, tt := range candidateRejectCases() {
		t.Run(tt.name, func(t *testing.T) {
			req := candidateRequest()
			tt.request(&req)
			_, err := simulation.NewService().GenerateCandidates(context.Background(), req)
			wantErrCode(t, err, tt.want)
		})
	}
}

// TestService_GenerateCandidates_BudgetBoundary 覆盖刚好达到展开上限与超限。
func TestService_GenerateCandidates_BudgetBoundary(t *testing.T) {
	svc := simulation.NewService()
	hedges := make([]int, 0, 10)
	for index := 0; index < 10; index++ {
		hedges = append(hedges, index*500)
	}
	// 10 个档位 × 20 个日期 = 200，刚好达到上限。
	exact := simmodel.CandidateRequest{
		SchemaVersion:    simmodel.SchemaVersion,
		CaseType:         simmodel.CaseTypeCornBasisSale,
		InitialState:     sampleState(),
		PurchaseDates:    marchDates(simulation.MaxCandidateStrategies / len(hedges)),
		HedgeTonsOptions: hedges,
	}
	result, err := svc.GenerateCandidates(context.Background(), exact)
	wantErrCode(t, err, 0)
	if result.Scope.GeneratedCount != simulation.MaxCandidateStrategies {
		t.Fatalf("应刚好达到上限 %d，实际 %d", simulation.MaxCandidateStrategies, result.Scope.GeneratedCount)
	}

	// 再多一个日期即超限。
	over := exact
	over.PurchaseDates = marchDates(simulation.MaxCandidateStrategies/len(hedges) + 1)
	_, err = svc.GenerateCandidates(context.Background(), over)
	wantErrCode(t, err, errcode.ErrSimulationBudgetExceeded.Code)
}

// marchDates 生成从 3 月 2 日起的 n 个可采购日期，避开起点（起点价由初始状态提供）。
func marchDates(n int) []string {
	dates := make([]string, 0, n)
	for day := 2; day <= 31 && len(dates) < n; day++ {
		dates = append(dates, fmt.Sprintf("2027-03-%02d", day))
	}
	for day := 1; day <= 30 && len(dates) < n; day++ {
		dates = append(dates, fmt.Sprintf("2027-04-%02d", day))
	}
	return dates
}

// TestService_ExpandScenarios 覆盖情景按增减量展开、缺价保留与来源改写。
func TestService_ExpandScenarios(t *testing.T) {
	req := simmodel.ScenarioExpandRequest{
		SchemaVersion: simmodel.SchemaVersion,
		CaseType:      simmodel.CaseTypeCornBasisSale,
		InitialState:  sampleState(),
		BaseScenario:  risingScenario(),
		Variations: []simmodel.ScenarioVariation{
			{
				Name: "上涨100",
				Changes: []simmodel.ScenarioChange{
					{Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "100.00"},
					{Field: simmodel.ChangeFieldPricingFutures, Date: "2027-03-30", Delta: "50.00"},
				},
			},
			{
				Name: "下跌100",
				Changes: []simmodel.ScenarioChange{
					{Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "-100"},
				},
			},
		},
	}
	result, err := simulation.NewService().ExpandScenarios(context.Background(), req)
	wantErrCode(t, err, 0)

	if len(result.Scenarios) != 2 || result.AppliedChanges != 3 {
		t.Fatalf("应展开 2 个情景、应用 3 项变化，实际 %d/%d", len(result.Scenarios), result.AppliedChanges)
	}
	first := result.Scenarios[0]
	if first.ID != "rise-v1" || first.Name != "上涨100" {
		t.Fatalf("展开情景的标识与名称不对：%s / %s", first.ID, first.Name)
	}
	spot := first.FutureSpotPrices["2027-03-30"]
	if spot == nil {
		t.Fatal("展开后应保留该日采购价")
	}
	assertAmount(t, "展开后的采购价", spot.Amount, "2570.00")
	if spot.Source != simmodel.SourceManual || spot.Usage != simmodel.UsageAssumption {
		t.Fatalf("改动过的价格应记为人工假设，实际 %+v", spot)
	}
	if spot.BusinessDate != "2027-03-30" || spot.PriceType != simmodel.PriceTypeSpotReference {
		t.Fatalf("展开后应沿用日期与价格类型，实际 %+v", spot)
	}
	assertAmount(t, "展开后的点价日期货价", first.PricingFutures.Amount, "2500.00")
	if first.PricingDate != "2027-03-30" {
		t.Fatalf("点价日应沿用基准，实际 %s", first.PricingDate)
	}
	assertAmount(t, "第二个情景的采购价", result.Scenarios[1].FutureSpotPrices["2027-03-30"].Amount, "2370.00")
	// 基准不能被改动。
	assertAmount(t, "基准采购价", req.BaseScenario.FutureSpotPrices["2027-03-30"].Amount, "2470.00")
	if req.BaseScenario.FutureSpotPrices["2027-03-30"].Source != simmodel.SourceExample {
		t.Fatal("展开不应改动基准情景")
	}
}

// TestService_ExpandScenarios_KeepsMissingPrice 覆盖基准缺价时展开后仍为空。
func TestService_ExpandScenarios_KeepsMissingPrice(t *testing.T) {
	req := simmodel.ScenarioExpandRequest{
		SchemaVersion: simmodel.SchemaVersion,
		CaseType:      simmodel.CaseTypeCornBasisSale,
		InitialState:  sampleState(),
		BaseScenario:  risingScenario(),
		Variations: []simmodel.ScenarioVariation{{
			Name:    "补涨",
			Changes: []simmodel.ScenarioChange{{Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-15", Delta: "50.00"}},
		}},
	}
	result, err := simulation.NewService().ExpandScenarios(context.Background(), req)
	wantErrCode(t, err, 0)
	if price := result.Scenarios[0].FutureSpotPrices["2027-03-15"]; price != nil {
		t.Fatalf("基准缺价的日期展开后应仍为空，实际 %+v", price)
	}
}

// scenarioRejectCase 是一条测试用例。
type scenarioRejectCase struct {
	name    string
	request func(req *simmodel.ScenarioExpandRequest)
	want    int
}

// scenarioRejectCases 返回本组测试用例。
func scenarioRejectCases() []scenarioRejectCase {
	cases := make([]scenarioRejectCase, 0)
	cases = append(cases, scenarioShapeRejectCases()...)
	cases = append(cases, scenarioChangeRejectCases()...)
	return cases
}

// scenarioShapeRejectCases 是一组测试用例。
func scenarioShapeRejectCases() []scenarioRejectCase {
	return []scenarioRejectCase{
		{
			name: "变化列表为空",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations = nil
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "变化情景缺名称",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations[0].Name = ""
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "同一价格项重复修改",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations[0].Changes = append(req.Variations[0].Changes, simmodel.ScenarioChange{
					Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "10.00",
				})
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "点价日期货价的日期与点价日不一致",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations[0].Changes = []simmodel.ScenarioChange{{
					Field: simmodel.ChangeFieldPricingFutures, Date: "2027-03-15", Delta: "10.00",
				}}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "未知的价格字段",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations[0].Changes = []simmodel.ScenarioChange{{
					Field: "spot_start", Date: "2027-03-01", Delta: "10.00",
				}}
			},
			want: errcode.ErrBadRequest.Code,
		},
	}
}

// scenarioChangeRejectCases 是一组测试用例。
func scenarioChangeRejectCases() []scenarioRejectCase {
	return []scenarioRejectCase{
		{
			name: "变化后价格非正",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations[0].Changes = []simmodel.ScenarioChange{{
					Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "-2470.00",
				}}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "起点价格不能作为未来采购价调整",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations[0].Changes = []simmodel.ScenarioChange{{
					Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-01", Delta: "10.00",
				}}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "变化量格式不合法",
			request: func(req *simmodel.ScenarioExpandRequest) {
				req.Variations[0].Changes = []simmodel.ScenarioChange{{
					Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "1.234",
				}}
			},
			want: errcode.ErrBadRequest.Code,
		},
		{
			name: "情景数量超限",
			request: func(req *simmodel.ScenarioExpandRequest) {
				variations := make([]simmodel.ScenarioVariation, 0, simulation.MaxScenarioExpansions+1)
				for index := 0; index <= simulation.MaxScenarioExpansions; index++ {
					variations = append(variations, simmodel.ScenarioVariation{Name: "v" + strconv.Itoa(index)})
				}
				req.Variations = variations
			},
			want: errcode.ErrSimulationBudgetExceeded.Code,
		},
		{
			name: "增减项数量超限",
			request: func(req *simmodel.ScenarioExpandRequest) {
				changes := make([]simmodel.ScenarioChange, 0, simulation.MaxScenarioChanges+1)
				for index := 0; index <= simulation.MaxScenarioChanges; index++ {
					changes = append(changes, simmodel.ScenarioChange{
						Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "1.00",
					})
				}
				req.Variations[0].Changes = changes
			},
			want: errcode.ErrSimulationBudgetExceeded.Code,
		}}
}

// TestService_ExpandScenarios_Rejects 覆盖情景展开的请求级错误与预算上限。
func TestService_ExpandScenarios_Rejects(t *testing.T) {
	for _, tt := range scenarioRejectCases() {
		t.Run(tt.name, func(t *testing.T) {
			req := simmodel.ScenarioExpandRequest{
				SchemaVersion: simmodel.SchemaVersion,
				CaseType:      simmodel.CaseTypeCornBasisSale,
				InitialState:  sampleState(),
				BaseScenario:  risingScenario(),
				Variations: []simmodel.ScenarioVariation{{
					Name:    "上涨100",
					Changes: []simmodel.ScenarioChange{{Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "100.00"}},
				}},
			}
			tt.request(&req)
			_, err := simulation.NewService().ExpandScenarios(context.Background(), req)
			wantErrCode(t, err, tt.want)
		})
	}
}

// TestService_ExpandScenarios_BudgetBoundary 覆盖情景展开刚好达到数量上限。
func TestService_ExpandScenarios_BudgetBoundary(t *testing.T) {
	variations := make([]simmodel.ScenarioVariation, 0, simulation.MaxScenarioExpansions)
	for index := 0; index < simulation.MaxScenarioExpansions; index++ {
		variations = append(variations, simmodel.ScenarioVariation{
			Name: "v" + strconv.Itoa(index),
			Changes: []simmodel.ScenarioChange{{
				Field: simmodel.ChangeFieldFutureSpot, Date: "2027-03-30", Delta: "1.00",
			}},
		})
	}
	req := simmodel.ScenarioExpandRequest{
		SchemaVersion: simmodel.SchemaVersion,
		CaseType:      simmodel.CaseTypeCornBasisSale,
		InitialState:  sampleState(),
		BaseScenario:  risingScenario(),
		Variations:    variations,
	}
	result, err := simulation.NewService().ExpandScenarios(context.Background(), req)
	wantErrCode(t, err, 0)
	if len(result.Scenarios) != simulation.MaxScenarioExpansions {
		t.Fatalf("应刚好展开 %d 个情景，实际 %d", simulation.MaxScenarioExpansions, len(result.Scenarios))
	}
}

// TestService_Run_BatchesAtLimit 覆盖单个方案的批次数刚好达到上限。
func TestService_Run_BatchesAtLimit(t *testing.T) {
	batches := make([]simmodel.PurchaseBatch, 0, simulation.MaxStrategyBatches)
	for index := 0; index < simulation.MaxStrategyBatches; index++ {
		batches = append(batches, simmodel.PurchaseBatch{Date: "2027-03-01", Tons: 350})
	}
	req := runRequest()
	req.Strategies = []simmodel.Strategy{{ID: "many", Name: "多批次", PurchaseBatches: batches}}
	req.BaselineStrategyID = ""
	result, err := simulation.NewService().Run(context.Background(), req)
	wantErrCode(t, err, 0)
	entry := result.ScenarioResults[0].Entries[0]
	if entry.Status != simmodel.StatusValid {
		t.Fatalf("刚好达到批次数上限时应可计算，实际 %s：%+v", entry.Status, entry.Issues)
	}
	// 同日批次合并后只有一行成本明细。
	if len(entry.Breakdown.PlannedPurchases) != 1 {
		t.Fatalf("同日批次应合并成一行，实际 %d 行", len(entry.Breakdown.PlannedPurchases))
	}
}
