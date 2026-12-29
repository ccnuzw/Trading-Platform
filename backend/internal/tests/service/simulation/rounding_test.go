package simulation_test

import (
	"context"
	"testing"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
)

// TestEvaluate_AmountRoundingToYuan verifies full-precision calculation followed by yuan rounding.
func TestEvaluate_AmountRoundingToYuan(t *testing.T) {
	state := sampleState()
	state.SaleTons = 1
	state.PurchasedTons = 1
	state.PurchasedUnitCost = "1.50"
	state.ContractBasis = "0.00"
	state.FuturesStart.Amount = "1.49"
	scenario := simmodel.Scenario{ID: "rounding", PricingDate: state.StartDate}
	strategy := simmodel.Strategy{ID: "all-purchased"}

	result := simulation.Evaluate(state, scenario, strategy)
	if result.Status != simmodel.StatusValid {
		t.Fatalf("expected valid result, got %s: %+v", result.Status, result.Issues)
	}
	breakdown := result.Amounts.Model()
	if breakdown.SaleRevenue != "1.00" || breakdown.PurchasedCost != "2.00" || breakdown.GrossProfit != "0.00" {
		t.Fatalf("amounts should be rounded after calculation: %+v", breakdown)
	}
}

// TestService_Run_NormalizesPurchaseCutoff ensures omitted cutoffs are fixed and persisted in the snapshot.
func TestService_Run_NormalizesPurchaseCutoff(t *testing.T) {
	result, err := simulation.NewService().Run(context.Background(), runRequest())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := result.Snapshot.Input.InitialState.PurchaseCutoffAt, "2027-03-01T00:00:00+08:00"; got != want {
		t.Fatalf("purchase cutoff = %q, want %q", got, want)
	}
}

// TestEvaluate_AmountRoundingDoesNotAffectComparisons checks yuan-level ranking ties.
func TestEvaluate_AmountRoundingDoesNotAffectComparisons(t *testing.T) {
	state := sampleState()
	state.SaleTons = 10
	state.PurchasedTons = 0
	state.PurchasedUnitCost = ""
	state.ContractBasis = "0.00"
	state.FuturesStart.Amount = "100.00"
	scenario := simmodel.Scenario{
		ID: "rounding", PricingDate: "2027-03-02",
		PricingFutures: func() *simmodel.PriceInput {
			price := price("100.01", "2027-03-02", simmodel.PriceTypeFuturesReference, simmodel.UsageAssumption)
			return &price
		}(),
	}
	first := simmodel.Strategy{ID: "first", PurchaseBatches: []simmodel.PurchaseBatch{{Date: state.StartDate, Tons: 10}}}
	second := simmodel.Strategy{ID: "second", PurchaseBatches: []simmodel.PurchaseBatch{{Date: state.StartDate, Tons: 10}}}
	// A one-lot hedge changes raw PnL by ten cents, while both displayed gross profits round equally.
	second.TargetHedgeTons = 10
	result, err := simulation.NewService().Run(context.Background(), simmodel.RunRequest{
		SchemaVersion: simmodel.SchemaVersion,
		CaseType:      simmodel.CaseTypeCornBasisSale,
		InitialState:  state,
		Scenarios:     []simmodel.Scenario{scenario},
		Strategies:    []simmodel.Strategy{first, second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.ScenarioResults[0].BestStrategyIDs) != 2 {
		t.Fatalf("rounded-equal results should tie: %v", result.ScenarioResults[0].BestStrategyIDs)
	}
}
