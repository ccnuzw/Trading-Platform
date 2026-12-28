package simulation

import (
	"context"
	"fmt"
	"sort"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
)

// GenerateCandidates 按采购日期、分批与套保档位展开候选方案，并按实际动作去重。
//
// 档位不合法属于整次拒绝：候选集是用户接下来要编辑和比较的基础，给出一半的档位
// 会让人以为那就是全部可选方案（第 5 节「生成与去重」）。
func (s *Service) GenerateCandidates(ctx context.Context, req simmodel.CandidateRequest) (*simmodel.CandidateResult, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	// 1. 请求级校验：版本、初始状态与档位
	if err := validateHeader(req.SchemaVersion, req.CaseType); err != nil {
		return nil, err
	}
	if err := validateInitialState(req.InitialState); err != nil {
		return nil, err
	}
	dates, err := validatePurchaseDates(req.InitialState, req.PurchaseDates)
	if err != nil {
		return nil, err
	}
	if err := validateHedgeOptions(req.HedgeTonsOptions, req.InitialState.SaleTons); err != nil {
		return nil, err
	}
	if err := validateSplit(req.Split, req.InitialState); err != nil {
		return nil, err
	}
	// 2. 预算：展开数量超限时整次返回限制提示
	generated := candidateExpansionCount(dates, req.Split, req.HedgeTonsOptions)
	if generated > MaxCandidateStrategies {
		return nil, budgetExceeded("本次展开 %d 个候选方案，超过上限 %d，请减少采购日期或档位后重试",
			generated, MaxCandidateStrategies)
	}
	// 3. 展开与去重：相同动作只保留首次出现的方案
	candidates := buildCandidates(req.InitialState, dates, req.Split, req.HedgeTonsOptions)
	kept, aliases := dedupeCandidates(candidates, req.InitialState.ContractMultiplier)
	return &simmodel.CandidateResult{
		Strategies: kept,
		Scope:      buildCandidateScope(req, dates, len(candidates), len(kept), len(aliases)),
		Dedup:      aliases,
	}, nil
}

// validatePurchaseDates 校验并排序单日采购日期；同一日期只生成一次。
func validatePurchaseDates(state simmodel.InitialState, dates []string) ([]string, error) {
	if len(dates) == 0 {
		return nil, badRequest("purchase_dates 不能为空")
	}
	sorted := make([]string, 0, len(dates))
	seen := make(map[string]struct{}, len(dates))
	for _, date := range dates {
		if !validDate(date) {
			return nil, badRequest("purchase_dates 中的 %s 不是合法的 YYYY-MM-DD 日期", date)
		}
		if date < state.StartDate || date > state.DeliveryDeadline {
			return nil, badRequest("purchase_dates 中的 %s 超出 %s 至 %s", date, state.StartDate, state.DeliveryDeadline)
		}
		if _, ok := seen[date]; ok {
			continue
		}
		seen[date] = struct{}{}
		sorted = append(sorted, date)
	}
	sort.Strings(sorted)
	return sorted, nil
}

// validateHedgeOptions 校验套保档位：每个档位须在 0 至销售吨数之间。
func validateHedgeOptions(options []int, saleTons int) error {
	if len(options) == 0 {
		return badRequest("hedge_tons_options 不能为空")
	}
	for _, tons := range options {
		if tons < 0 || tons > saleTons {
			return badRequest("hedge_tons_options 中的 %d 超出 0 至 %d 的范围", tons, saleTons)
		}
	}
	return nil
}

// validateSplit 校验分批采购的日期与首批吨数档位。
//
// 首批吨数不含端点：等于 0 就是延后采购，等于待采数量就是单日采购，都已被其他档位覆盖。
func validateSplit(split *simmodel.CandidateSplit, state simmodel.InitialState) error {
	if split == nil {
		return nil
	}
	if !validDate(split.EarlyDate) || !validDate(split.LateDate) {
		return badRequest("split 的 early_date 与 late_date 必须是合法的 YYYY-MM-DD 日期")
	}
	if split.EarlyDate >= split.LateDate {
		return badRequest("split.early_date 必须早于 split.late_date")
	}
	if split.EarlyDate < state.StartDate || split.LateDate > state.DeliveryDeadline {
		return badRequest("分批采购日期必须在 %s 至 %s 之间", state.StartDate, state.DeliveryDeadline)
	}
	remaining := state.SaleTons - state.PurchasedTons
	if remaining <= 0 {
		return badRequest("待采数量为 0 时只有空采购安排，不能生成分批方案")
	}
	if len(split.EarlyTonsOptions) == 0 {
		return badRequest("split.early_tons_options 不能为空")
	}
	for _, tons := range split.EarlyTonsOptions {
		if tons <= 0 || tons >= remaining {
			return badRequest("split.early_tons_options 中的 %d 必须在 0 与待采数量 %d 之间（不含端点）", tons, remaining)
		}
	}
	return nil
}

// candidateExpansionCount 是展开前的候选数量，用于预算检查。
func candidateExpansionCount(dates []string, split *simmodel.CandidateSplit, hedgeOptions []int) int {
	count := len(dates) * len(hedgeOptions)
	if split != nil {
		count += len(split.EarlyTonsOptions) * len(hedgeOptions)
	}
	return count
}

// buildCandidates 按日期与档位展开候选方案：单日采购在前，分批采购在后。
func buildCandidates(state simmodel.InitialState, dates []string, split *simmodel.CandidateSplit, hedgeOptions []int) []simmodel.Strategy {
	remaining := state.SaleTons - state.PurchasedTons
	candidates := buildSingleDayCandidates(state, dates, hedgeOptions, remaining)
	if split == nil {
		return candidates
	}
	return append(candidates, buildSplitCandidates(split, hedgeOptions, remaining)...)
}

// buildSingleDayCandidates 为每个可采购日期生成买齐剩余数量的方案。
func buildSingleDayCandidates(state simmodel.InitialState, dates []string, hedgeOptions []int, remaining int) []simmodel.Strategy {
	candidates := make([]simmodel.Strategy, 0, len(dates)*len(hedgeOptions))
	for _, date := range dates {
		for _, hedge := range hedgeOptions {
			// 待采数量为 0 时采购动作只有空安排，各日期生成的是同一个动作，交给去重合并。
			batches := make([]simmodel.PurchaseBatch, 0, 1)
			if remaining > 0 {
				batches = append(batches, simmodel.PurchaseBatch{Date: date, Tons: remaining})
			}
			candidates = append(candidates, simmodel.Strategy{
				ID:              fmt.Sprintf("single-%s-hedge-%d", date, hedge),
				Name:            singleDayName(state, date, remaining, hedge),
				PurchaseBatches: batches,
				TargetHedgeTons: hedge,
			})
		}
	}
	return candidates
}

// buildSplitCandidates 为每个首批吨数档位生成分批采购方案。
func buildSplitCandidates(split *simmodel.CandidateSplit, hedgeOptions []int, remaining int) []simmodel.Strategy {
	candidates := make([]simmodel.Strategy, 0, len(split.EarlyTonsOptions)*len(hedgeOptions))
	for _, early := range split.EarlyTonsOptions {
		for _, hedge := range hedgeOptions {
			batches := []simmodel.PurchaseBatch{
				{Date: split.EarlyDate, Tons: early},
				{Date: split.LateDate, Tons: remaining - early},
			}
			candidates = append(candidates, simmodel.Strategy{
				ID: fmt.Sprintf("split-%s-%d-%s-hedge-%d", split.EarlyDate, early, split.LateDate, hedge),
				Name: fmt.Sprintf("分批采购 %d 吨（%s）+ %d 吨（%s）· 套保 %d 吨",
					early, split.EarlyDate, remaining-early, split.LateDate, hedge),
				PurchaseBatches: batches,
				TargetHedgeTons: hedge,
			})
		}
	}
	return candidates
}

// singleDayName 生成单日采购方案的名称：起点是立即采购，其余日期是延后采购。
func singleDayName(state simmodel.InitialState, date string, remaining, hedge int) string {
	if remaining == 0 {
		return fmt.Sprintf("不新增采购（%s）· 套保 %d 吨", date, hedge)
	}
	prefix := "延后采购"
	if date == state.StartDate {
		prefix = "立即采购"
	}
	return fmt.Sprintf("%s %d 吨（%s）· 套保 %d 吨", prefix, remaining, date, hedge)
}

// dedupeCandidates 按实际动作去重，保留首次出现的方案并记下别名。
func dedupeCandidates(candidates []simmodel.Strategy, multiplier int) ([]simmodel.Strategy, []simmodel.StrategyAlias) {
	kept := make([]simmodel.Strategy, 0, len(candidates))
	aliases := make([]simmodel.StrategyAlias, 0)
	representative := make(map[string]string, len(candidates))
	for _, candidate := range candidates {
		key := actionKey(candidate.PurchaseBatches, candidate.TargetHedgeTons/multiplier)
		if id, ok := representative[key]; ok {
			aliases = append(aliases, simmodel.StrategyAlias{
				StrategyID:       candidate.ID,
				RepresentativeID: id,
				Name:             candidate.Name,
			})
			continue
		}
		representative[key] = candidate.ID
		kept = append(kept, candidate)
	}
	return kept, aliases
}

// buildCandidateScope 汇总生成范围与数量，供界面说明本次生成了什么。
func buildCandidateScope(req simmodel.CandidateRequest, dates []string, generated, kept, duplicates int) simmodel.CandidateScope {
	scope := simmodel.CandidateScope{
		PurchaseDates:    dates,
		HedgeTonsOptions: req.HedgeTonsOptions,
		GeneratedCount:   generated,
		CandidateCount:   kept,
		DuplicateCount:   duplicates,
	}
	if req.Split != nil {
		scope.SplitEarlyDate = req.Split.EarlyDate
		scope.SplitLateDate = req.Split.LateDate
		scope.EarlyTonsOptions = req.Split.EarlyTonsOptions
	}
	return scope
}
