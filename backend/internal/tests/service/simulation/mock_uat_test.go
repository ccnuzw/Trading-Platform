package simulation_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
)

type mockUATExpected struct {
	ScenarioID          string `json:"scenario_id"`
	StrategyID          string `json:"strategy_id"`
	Status              string `json:"status"`
	SaleRevenue         string `json:"sale_revenue"`
	PurchasedCost       string `json:"purchased_cost"`
	PlannedPurchaseCost string `json:"planned_purchase_cost"`
	TotalPurchaseCost   string `json:"total_purchase_cost"`
	HedgePnL            string `json:"hedge_pnl"`
	GrossProfit         string `json:"gross_profit"`
	HedgeLots           int    `json:"hedge_lots"`
	UncoveredTons       int    `json:"uncovered_tons"`
	Reason              string `json:"reason"`
	Field               string `json:"field"`
	Date                string `json:"date"`
}

type mockUATOrder struct {
	MockID   string              `json:"mock_id"`
	Request  simmodel.RunRequest `json:"request"`
	Expected []mockUATExpected   `json:"expected"`
}

type mockUATFixture struct {
	Notice string         `json:"notice"`
	Orders []mockUATOrder `json:"orders"`
}

// TestService_Run_MockUATFixtures verifies only explicitly marked, test-only mock order cases.
func TestService_Run_MockUATFixtures(t *testing.T) {
	data, err := os.ReadFile("testdata/mock-corn-orders.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture mockUATFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Notice == "" || len(fixture.Orders) != 3 {
		t.Fatalf("mock fixture must be explicitly marked and contain three cases: %+v", fixture)
	}
	assertMockUATFixtureContract(t, fixture)
	service := simulation.NewService()
	for _, order := range fixture.Orders {
		t.Run(order.MockID, func(t *testing.T) {
			assertMockUATOrder(t, service, order)
		})
	}
}

func assertMockUATFixtureContract(t *testing.T, fixture mockUATFixture) {
	t.Helper()
	const notice = "MOCK / 非真实业务数据。仅用于 corn_basis_sale_v1 规则回归与模拟 UAT；不得用于生产、默认示例或业务口径确认。"
	if fixture.Notice != notice {
		t.Fatalf("mock fixture notice changed: %q", fixture.Notice)
	}

	want := map[string][]mockUATExpected{
		"MOCK-CORN-01": {
			{ScenarioID: "mock-rise", StrategyID: "mock-no-hedge", Status: simmodel.StatusValid, SaleRevenue: "2340000.00", PurchasedCost: "440000.00", PlannedPurchaseCost: "1820000.00", TotalPurchaseCost: "2260000.00", HedgePnL: "0.00", GrossProfit: "80000.00", HedgeLots: 0, UncoveredTons: 1000},
			{ScenarioID: "mock-rise", StrategyID: "mock-partial-hedge", Status: simmodel.StatusValid, SaleRevenue: "2340000.00", PurchasedCost: "440000.00", PlannedPurchaseCost: "1820000.00", TotalPurchaseCost: "2260000.00", HedgePnL: "-6000.00", GrossProfit: "74000.00", HedgeLots: 30, UncoveredTons: 700},
		},
		"MOCK-CORN-02": {
			{ScenarioID: "mock-same-day", StrategyID: "mock-fully-hedged", Status: simmodel.StatusValid, SaleRevenue: "2556000.00", PurchasedCost: "2520000.00", PlannedPurchaseCost: "0.00", TotalPurchaseCost: "2520000.00", HedgePnL: "0.00", GrossProfit: "36000.00", HedgeLots: 120, UncoveredTons: 0},
			{ScenarioID: "mock-same-day", StrategyID: "mock-fractional-lot", Status: simmodel.StatusValid, SaleRevenue: "2556000.00", PurchasedCost: "2520000.00", PlannedPurchaseCost: "0.00", TotalPurchaseCost: "2520000.00", HedgePnL: "0.00", GrossProfit: "36000.00", HedgeLots: 119, UncoveredTons: 10},
		},
		"MOCK-CORN-03": {
			{ScenarioID: "mock-missing", StrategyID: "mock-missing-price", Status: simmodel.StatusMissingOrInvalidInput, Reason: simmodel.ReasonMissingPrice, Field: simmodel.FieldFutureSpotPrices, Date: "2031-03-15"},
			{ScenarioID: "mock-missing", StrategyID: "mock-late-purchase", Status: simmodel.StatusConstraintViolation, Reason: simmodel.ReasonPurchaseDateOutOfRange, Field: simmodel.FieldPurchaseBatches, Date: "2031-03-21"},
		},
	}
	if len(fixture.Orders) != len(want) {
		t.Fatalf("mock fixture order count=%d want=%d", len(fixture.Orders), len(want))
	}
	seen := make(map[string]bool, len(want))
	for _, order := range fixture.Orders {
		expected, ok := want[order.MockID]
		if !ok || seen[order.MockID] {
			t.Fatalf("unexpected or duplicate mock fixture order %q", order.MockID)
		}
		seen[order.MockID] = true
		assertMockUATInputContract(t, order)
		if len(order.Expected) != len(expected) {
			t.Fatalf("%s expected combination count=%d want=%d", order.MockID, len(order.Expected), len(expected))
		}
		for i := range expected {
			if order.Expected[i] != expected[i] {
				t.Fatalf("%s expected[%d] changed: got=%+v want=%+v", order.MockID, i, order.Expected[i], expected[i])
			}
		}
	}
	if len(seen) != len(want) {
		t.Fatalf("mock fixture contains %d unique orders; want %d", len(seen), len(want))
	}
}

func assertMockUATInputContract(t *testing.T, order mockUATOrder) {
	t.Helper()
	type expectedStrategy struct {
		id      string
		target  int
		batches []simmodel.PurchaseBatch
	}
	type expectedInput struct {
		startDate, pricingStart, pricingDeadline, deliveryDeadline string
		saleTons, purchasedTons, multiplier                        int
		basis, purchasedCost, spotStart, futuresStart              string
		contractCode                                               string
		scenarioID, pricingDate, pricingFutures                    string
		futureSpotDate, futureSpotPrice                            string
		strategies                                                 []expectedStrategy
	}
	want := map[string]expectedInput{
		"MOCK-CORN-01": {
			startDate: "2031-01-10", pricingStart: "2031-01-10", pricingDeadline: "2031-01-20", deliveryDeadline: "2031-01-25",
			saleTons: 1000, purchasedTons: 200, multiplier: 10, basis: "20.00", purchasedCost: "2200.00", spotStart: "2250.00", futuresStart: "2300.00", contractCode: "MOCK-FUTURES",
			scenarioID: "mock-rise", pricingDate: "2031-01-20", pricingFutures: "2320.00", futureSpotDate: "2031-01-20", futureSpotPrice: "2300.00",
			strategies: []expectedStrategy{
				{id: "mock-no-hedge", target: 0, batches: []simmodel.PurchaseBatch{{Date: "2031-01-10", Tons: 400}, {Date: "2031-01-20", Tons: 400}}},
				{id: "mock-partial-hedge", target: 300, batches: []simmodel.PurchaseBatch{{Date: "2031-01-10", Tons: 400}, {Date: "2031-01-20", Tons: 400}}},
			},
		},
		"MOCK-CORN-02": {
			startDate: "2031-02-05", pricingStart: "2031-02-05", pricingDeadline: "2031-02-05", deliveryDeadline: "2031-02-20",
			saleTons: 1200, purchasedTons: 1200, multiplier: 10, basis: "-20.00", purchasedCost: "2100.00", spotStart: "2080.00", futuresStart: "2150.00", contractCode: "MOCK-FUTURES",
			scenarioID: "mock-same-day", pricingDate: "2031-02-05", pricingFutures: "", futureSpotDate: "", futureSpotPrice: "",
			strategies: []expectedStrategy{
				{id: "mock-fully-hedged", target: 1200, batches: []simmodel.PurchaseBatch{}},
				{id: "mock-fractional-lot", target: 1199, batches: []simmodel.PurchaseBatch{}},
			},
		},
		"MOCK-CORN-03": {
			startDate: "2031-03-01", pricingStart: "2031-03-01", pricingDeadline: "2031-03-15", deliveryDeadline: "2031-03-20",
			saleTons: 1000, purchasedTons: 200, multiplier: 10, basis: "15.00", purchasedCost: "2100.00", spotStart: "2120.00", futuresStart: "2100.00", contractCode: "MOCK-FUTURES",
			scenarioID: "mock-missing", pricingDate: "2031-03-15", pricingFutures: "2140.00", futureSpotDate: "", futureSpotPrice: "",
			strategies: []expectedStrategy{
				{id: "mock-missing-price", target: 200, batches: []simmodel.PurchaseBatch{{Date: "2031-03-15", Tons: 800}}},
				{id: "mock-late-purchase", target: 0, batches: []simmodel.PurchaseBatch{{Date: "2031-03-21", Tons: 800}}},
			},
		},
	}
	wantInput, ok := want[order.MockID]
	if !ok {
		t.Fatalf("unexpected mock fixture order %q", order.MockID)
	}
	state := order.Request.InitialState
	got := expectedInput{
		startDate: state.StartDate, pricingStart: state.PricingStartDate, pricingDeadline: state.PricingDeadline, deliveryDeadline: state.DeliveryDeadline,
		saleTons: state.SaleTons, purchasedTons: state.PurchasedTons, multiplier: state.ContractMultiplier,
		basis: state.ContractBasis, purchasedCost: state.PurchasedUnitCost, spotStart: state.SpotStart.Amount, futuresStart: state.FuturesStart.Amount, contractCode: state.FuturesContractCode,
	}
	if len(order.Request.Scenarios) != 1 {
		t.Fatalf("%s scenario count=%d want=1", order.MockID, len(order.Request.Scenarios))
	}
	scenario := order.Request.Scenarios[0]
	got.scenarioID, got.pricingDate = scenario.ID, scenario.PricingDate
	if scenario.PricingFutures != nil {
		got.pricingFutures = scenario.PricingFutures.Amount
	}
	if len(scenario.FutureSpotPrices) > 1 {
		t.Fatalf("%s has %d future spot prices; want at most one", order.MockID, len(scenario.FutureSpotPrices))
	}
	for date, price := range scenario.FutureSpotPrices {
		got.futureSpotDate = date
		if price != nil {
			got.futureSpotPrice = price.Amount
		}
	}
	for _, strategy := range order.Request.Strategies {
		got.strategies = append(got.strategies, expectedStrategy{id: strategy.ID, target: strategy.TargetHedgeTons, batches: strategy.PurchaseBatches})
	}
	if !reflect.DeepEqual(got, wantInput) {
		t.Fatalf("%s fixture input changed: got=%+v want=%+v", order.MockID, got, wantInput)
	}
}

func assertMockUATOrder(t *testing.T, service *simulation.Service, order mockUATOrder) {
	t.Helper()
	if len(order.MockID) < 5 || order.MockID[:5] != "MOCK-" {
		t.Fatalf("case is not clearly marked MOCK: %q", order.MockID)
	}
	result, err := service.Run(context.Background(), order.Request)
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	wantSnapshotIDs := map[string]string{
		"MOCK-CORN-01": "snapshot_8409c21b32cb3109e8c260e83cb07781",
		"MOCK-CORN-02": "snapshot_65b35eba66d2bab8bf03a8f5c143550d",
		"MOCK-CORN-03": "snapshot_9b7aaebd04e1d1f5e36cb7d1aab34d29",
	}
	if result.RunID == "" || result.SnapshotID != wantSnapshotIDs[order.MockID] || result.Snapshot.RuleVersion != simmodel.RuleVersionCornBasisSaleV1 {
		t.Fatalf("run/snapshot identity or rule version mismatch: run=%q snapshot=%q want=%q rule=%q", result.RunID, result.SnapshotID, wantSnapshotIDs[order.MockID], result.Snapshot.RuleVersion)
	}
	for _, expected := range order.Expected {
		entry := findMockUATEntry(t, result, expected.ScenarioID, expected.StrategyID)
		assertMockUATCombination(t, entry, expected)
	}
}

func assertMockUATCombination(t *testing.T, entry simmodel.StrategyEntry, expected mockUATExpected) {
	t.Helper()
	if entry.Status != expected.Status {
		t.Fatalf("status=%s want=%s", entry.Status, expected.Status)
	}
	if expected.Status == simmodel.StatusValid {
		assertMockUATAmounts(t, entry.Breakdown, expected)
		return
	}
	if entry.Breakdown != nil {
		t.Fatalf("invalid entry must not contain amounts: %+v", entry.Breakdown)
	}
	assertMockUATIssue(t, entry.Issues, expected.Reason, expected.Field, expected.Date)
}

func assertMockUATAmounts(t *testing.T, got *simmodel.Breakdown, want mockUATExpected) {
	t.Helper()
	if got == nil {
		t.Fatal("valid entry has no breakdown")
	}
	if got.SaleRevenue != want.SaleRevenue || got.PurchasedCost != want.PurchasedCost ||
		got.PlannedPurchaseCost != want.PlannedPurchaseCost || got.TotalPurchaseCost != want.TotalPurchaseCost ||
		got.HedgePnL != want.HedgePnL || got.GrossProfit != want.GrossProfit ||
		got.HedgeLots != want.HedgeLots || got.UncoveredTons != want.UncoveredTons {
		t.Fatalf("breakdown mismatch: got=%+v expected=%+v", got, want)
	}
}

func findMockUATEntry(t *testing.T, result *simmodel.RunResult, scenarioID, strategyID string) simmodel.StrategyEntry {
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
	t.Fatalf("entry not found: scenario=%s strategy=%s", scenarioID, strategyID)
	return simmodel.StrategyEntry{}
}

func assertMockUATIssue(t *testing.T, issues []simmodel.Issue, reason, field, date string) {
	t.Helper()
	for _, issue := range issues {
		if issue.Reason == reason && issue.Field == field && issue.Date == date {
			return
		}
	}
	t.Fatalf("expected issue reason=%q field=%q date=%q; got %+v", reason, field, date, issues)
}
