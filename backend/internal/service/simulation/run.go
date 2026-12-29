package simulation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
)

// Run 评估全部情景与候选方案，返回排名、对照毛利差、跨情景范围与切换点。
//
// 首期同步执行：输入随请求提交、结果随响应返回，不落库（D5）。所有金额来自同一批
// 计算结果，排名、对照差、汇总与切换点不会各自算出不同版本的数字。
func (s *Service) Run(ctx context.Context, req simmodel.RunRequest) (*simmodel.RunResult, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	// 1. 请求级校验、方案去重与引用解析
	plan, err := prepareRun(req)
	if err != nil {
		return nil, err
	}
	// 2. 逐情景评估、排名与对照差
	computations, err := evaluateRun(ctx, plan)
	if err != nil {
		return nil, err
	}
	// 3. 汇总跨情景范围、切换点与快照
	result := &simmodel.RunResult{
		Snapshot:          buildSnapshot(plan),
		ScenarioResults:   make([]simmodel.ScenarioResult, 0, len(computations)),
		StrategySummaries: buildSummaries(plan, computations),
	}
	for _, computation := range computations {
		result.ScenarioResults = append(result.ScenarioResults, computation.result)
	}
	if plan.switchPlan != nil {
		result.SwitchPointResult = analyzeSwitchPoint(plan)
	}
	snapshotID, err := snapshotID(result.Snapshot)
	if err != nil {
		return nil, err
	}
	runID, err := newRunID()
	if err != nil {
		return nil, err
	}
	result.SnapshotID = snapshotID
	result.RunID = runID
	return result, nil
}

// runPlan 是校验与规范化后的运行输入。
type runPlan struct {
	request     simmodel.RunRequest
	state       simmodel.InitialState
	effective   []normalizedStrategy
	aliases     map[string]string
	baselineIdx int
	switchPlan  *switchPlan
}

// normalizedStrategy 是去重后的方案：合并同日采购、按日期排序，并带实际套保手数。
type normalizedStrategy struct {
	strategy simmodel.Strategy
	lots     int
}

// switchPlan 是解析引用与区间后的切换点参数。
type switchPlan struct {
	scenarioIndex int
	request       simmodel.SwitchPointRequest
	strategyA     int
	strategyB     int
	lowerPrice    int64
	upperPrice    int64
}

// prepareRun 完成请求级校验、方案去重与引用解析。
func prepareRun(req simmodel.RunRequest) (*runPlan, error) {
	// 1. 版本、初始状态、情景与方案，以及预算
	ruleVersion, err := validateRunRequest(req)
	if err != nil {
		return nil, err
	}
	// 2. 方案按实际动作去重：相同动作只算一次，别名解析到代表方案
	effective, aliases := dedupeStrategies(req.Strategies, req.InitialState.ContractMultiplier)
	req.InitialState = normalizeInitialState(req.InitialState)
	plan := &runPlan{
		request:     req,
		state:       req.InitialState,
		effective:   effective,
		aliases:     aliases,
		baselineIdx: -1,
	}
	plan.request.RuleVersion = ruleVersion
	if ruleVersion == simmodel.RuleVersionCornBasisSaleV1 {
		plan.request.InitialState = req.InitialState
		plan.state = req.InitialState
	} else {
		plan.request.InitialState = normalizeInitialState(plan.request.InitialState)
		plan.state = plan.request.InitialState
		for index := range plan.request.Scenarios {
			if plan.request.Scenarios[index].PricingMethod == "" {
				plan.request.Scenarios[index].PricingMethod = simmodel.PricingMethodCustomerTrade
			}
		}
	}
	if err := plan.resolveBaseline(); err != nil {
		return nil, err
	}
	if err := plan.resolveSwitchPoint(); err != nil {
		return nil, err
	}
	return plan, nil
}

// validateRunRequest 校验运行请求的形状与预算，返回补齐后的规则版本。
func validateRunRequest(req simmodel.RunRequest) (string, error) {
	if err := validateHeader(req.SchemaVersion, req.CaseType); err != nil {
		return "", err
	}
	ruleVersion, err := resolveRuleVersion(req.RuleVersion)
	if err != nil {
		return "", err
	}
	if err := validateInitialState(req.InitialState); err != nil {
		return "", err
	}
	// 情景与方案其中一组为空时没有可比较的内容，属于整次拒绝。
	if len(req.Scenarios) == 0 {
		return "", badRequest("至少需要一个情景")
	}
	priceEntries := 0
	for _, scenario := range req.Scenarios {
		priceEntries += len(scenario.FutureSpotPrices)
		if priceEntries > MaxScenarioPriceEntries {
			return "", budgetExceeded("未来现货价格项共 %d 个，超过上限 %d，请减少情景价格输入", priceEntries, MaxScenarioPriceEntries)
		}
	}
	if len(req.Strategies) == 0 {
		return "", badRequest("至少需要一个候选方案")
	}
	if err := validateScenarios(req.Scenarios); err != nil {
		return "", err
	}
	if err := validateStrategies(req.Strategies); err != nil {
		return "", err
	}
	// 预算在评估前检查：超限时整次返回限制提示，不返回部分比较结果。
	if total := len(req.Scenarios) * len(req.Strategies); total > MaxRunEvaluations {
		return "", budgetExceeded("本次运行需要评估 %d 个情景与方案组合，超过上限 %d，请减少情景或方案后重试",
			total, MaxRunEvaluations)
	}
	return ruleVersion, nil
}

// validateScenarios 校验每个情景的形状，并要求标识在本次运行内唯一。
func validateScenarios(scenarios []simmodel.Scenario) error {
	ids := make([]string, 0, len(scenarios))
	for _, scenario := range scenarios {
		if err := validateScenario(scenario); err != nil {
			return err
		}
		ids = append(ids, scenario.ID)
	}
	return validateUniqueIDs("情景", ids)
}

// validateStrategies 校验每个方案的形状，并要求标识在本次运行内唯一。
func validateStrategies(strategies []simmodel.Strategy) error {
	ids := make([]string, 0, len(strategies))
	for _, strategy := range strategies {
		if err := validateStrategy(strategy); err != nil {
			return err
		}
		ids = append(ids, strategy.ID)
	}
	return validateUniqueIDs("方案", ids)
}

// dedupeStrategies 按实际动作去重，返回代表方案与别名映射。
//
// 合并同日采购后逐日吨数一致、且实际套保手数一致的方案结果必然相同，只算一次（D7）。
// 用实际手数而不是目标吨数作依据：3,500 吨与 3,505 吨在 10 吨/手时都是 350 手。
func dedupeStrategies(strategies []simmodel.Strategy, multiplier int) ([]normalizedStrategy, map[string]string) {
	effective := make([]normalizedStrategy, 0, len(strategies))
	aliases := make(map[string]string)
	representative := make(map[string]string, len(strategies))
	for _, strategy := range strategies {
		lots := strategy.TargetHedgeTons / multiplier
		key := actionKey(strategy.PurchaseBatches, lots)
		if len(strategy.HedgeActions) > 0 {
			encoded, _ := json.Marshal(strategy.HedgeActions)
			key += "#actions:" + string(encoded)
		}
		if id, ok := representative[key]; ok {
			aliases[strategy.ID] = id
			continue
		}
		representative[key] = strategy.ID
		effective = append(effective, normalizedStrategy{strategy: strategy, lots: lots})
	}
	if len(aliases) == 0 {
		aliases = nil
	}
	return effective, aliases
}

// actionKey 用合并同日后的采购动作与实际套保手数构成去重依据。
func actionKey(batches []simmodel.PurchaseBatch, lots int) string {
	var b strings.Builder
	for _, batch := range mergeBatches(batches) {
		b.WriteString(batch.date)
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(batch.tons))
		b.WriteByte(';')
	}
	b.WriteByte('#')
	b.WriteString(strconv.Itoa(lots))
	return b.String()
}

// resolveBaseline 解析对照方案。
//
// 对照先按别名解析到代表方案，因此用户选中的对照即使被去重合并也能正常比较。
func (p *runPlan) resolveBaseline() error {
	if p.request.BaselineStrategyID == "" {
		return nil
	}
	index, ok := p.resolveStrategyIndex(p.request.BaselineStrategyID)
	if !ok {
		return badRequest("baseline_strategy_id 引用了不存在的方案：%s", p.request.BaselineStrategyID)
	}
	p.baselineIdx = index
	return nil
}

// resolveStrategyIndex 把方案标识（含别名）解析成去重后方案的下标。
func (p *runPlan) resolveStrategyIndex(id string) (int, bool) {
	if representative, ok := p.aliases[id]; ok {
		id = representative
	}
	for index, item := range p.effective {
		if item.strategy.ID == id {
			return index, true
		}
	}
	return 0, false
}

// resolveSwitchPoint 解析切换点参数：引用、采购日与价格区间。
func (p *runPlan) resolveSwitchPoint() error {
	req := p.request.SwitchPoint
	if req == nil {
		return nil
	}
	scenarioIndex, indexA, indexB, err := p.resolveSwitchRefs(*req)
	if err != nil {
		return err
	}
	lower, upper, err := validateSwitchPrices(p.state, *req)
	if err != nil {
		return err
	}
	// 采购日必须被至少一个方案使用：两侧吨数都为 0 时价格根本不影响毛利。
	if !usesPurchaseDate(p.effective[indexA].strategy, req.PurchaseDate) &&
		!usesPurchaseDate(p.effective[indexB].strategy, req.PurchaseDate) {
		return badRequest("switch_point.purchase_date %s 未被两个方案中任何一个使用，无法分析切换点", req.PurchaseDate)
	}
	p.switchPlan = &switchPlan{
		scenarioIndex: scenarioIndex,
		request:       *req,
		strategyA:     indexA,
		strategyB:     indexB,
		lowerPrice:    lower,
		upperPrice:    upper,
	}
	return nil
}

// resolveSwitchRefs 解析切换点引用的情景与两个方案。
func (p *runPlan) resolveSwitchRefs(req simmodel.SwitchPointRequest) (int, int, int, error) {
	scenarioIndex := -1
	for index, scenario := range p.request.Scenarios {
		if scenario.ID == req.ScenarioID {
			scenarioIndex = index
			break
		}
	}
	if scenarioIndex < 0 {
		return 0, 0, 0, badRequest("switch_point.scenario_id 引用了不存在的情景：%s", req.ScenarioID)
	}
	indexA, ok := p.resolveStrategyIndex(req.StrategyAID)
	if !ok {
		return 0, 0, 0, badRequest("switch_point.strategy_a_id 引用了不存在的方案：%s", req.StrategyAID)
	}
	indexB, okB := p.resolveStrategyIndex(req.StrategyBID)
	if !okB {
		return 0, 0, 0, badRequest("switch_point.strategy_b_id 引用了不存在的方案：%s", req.StrategyBID)
	}
	// 两个 ID 解析到同一代表方案时动作必然相同，没有可切换的方向。
	if indexA == indexB {
		return 0, 0, 0, badRequest("switch_point 的两个方案动作相同，请选择动作不同的两个方案")
	}
	return scenarioIndex, indexA, indexB, nil
}

// validateSwitchPrices 校验切换点的采购日与价格区间，返回整数分的区间端点。
func validateSwitchPrices(state simmodel.InitialState, req simmodel.SwitchPointRequest) (int64, int64, error) {
	if !validDate(req.PurchaseDate) {
		return 0, 0, badRequest("switch_point.purchase_date 不是合法的 YYYY-MM-DD 日期")
	}
	// 起点采购价由初始状态提供，不在切换点里变化。
	if req.PurchaseDate == state.StartDate {
		return 0, 0, badRequest("switch_point.purchase_date 不能是起点 %s，起点价格由初始状态提供", state.StartDate)
	}
	if req.PurchaseDate < state.StartDate || req.PurchaseDate > state.DeliveryDeadline {
		return 0, 0, badRequest("switch_point.purchase_date 必须在 %s 至 %s 之间", state.StartDate, state.DeliveryDeadline)
	}
	lower, err := parseCents(req.LowerPrice)
	if err != nil || lower <= 0 {
		return 0, 0, badRequest("switch_point.lower_price 必须为正数，最多两位小数")
	}
	upper, err := parseCents(req.UpperPrice)
	if err != nil || upper <= 0 {
		return 0, 0, badRequest("switch_point.upper_price 必须为正数，最多两位小数")
	}
	if lower >= upper {
		return 0, 0, badRequest("switch_point.lower_price 必须小于 upper_price")
	}
	return lower, upper, nil
}

// usesPurchaseDate 判断方案是否在该采购日有实际采购量。
func usesPurchaseDate(strategy simmodel.Strategy, date string) bool {
	for _, batch := range mergeBatches(strategy.PurchaseBatches) {
		if batch.date == date && batch.tons > 0 {
			return true
		}
	}
	return false
}

// scenarioComputation 保存一个情景的评估结果，排名与跨情景汇总共用同一批数字。
type scenarioComputation struct {
	result simmodel.ScenarioResult
	// amounts 与去重后的方案同序，无效项为 nil。
	amounts []*EvalAmounts
}

// evaluateRun 逐情景评估全部候选方案。
func evaluateRun(ctx context.Context, plan *runPlan) ([]scenarioComputation, error) {
	computations := make([]scenarioComputation, 0, len(plan.request.Scenarios))
	for _, scenario := range plan.request.Scenarios {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		computation, err := evaluateScenario(ctx, plan, scenario)
		if err != nil {
			return nil, err
		}
		computations = append(computations, computation)
	}
	return computations, nil
}

// evaluateScenario 评估一个情景下的全部候选方案并排名。
func evaluateScenario(ctx context.Context, plan *runPlan, scenario simmodel.Scenario) (scenarioComputation, error) {
	evals := make([]EvalResult, len(plan.effective))
	for index, item := range plan.effective {
		if err := checkContext(ctx); err != nil {
			return scenarioComputation{}, err
		}
		evals[index] = Evaluate(plan.state, scenario, item.strategy)
	}
	order, ranks := rankValid(evals)
	computation := scenarioComputation{
		result: simmodel.ScenarioResult{
			ScenarioID:      scenario.ID,
			BestStrategyIDs: make([]string, 0, len(order)),
			Entries:         make([]simmodel.StrategyEntry, 0, len(evals)),
		},
		amounts: make([]*EvalAmounts, len(evals)),
	}
	// 有效项按毛利降序在前，无效项按输入顺序在后：无效项不参与排名，但必须可见。
	for _, index := range order {
		if ranks[index] == 1 {
			computation.result.BestStrategyIDs = append(computation.result.BestStrategyIDs,
				plan.effective[index].strategy.ID)
		}
		computation.result.Entries = append(computation.result.Entries, validEntry(plan, evals, index, ranks[index]))
		computation.amounts[index] = evals[index].Amounts
	}
	for index := range evals {
		if evals[index].Status == simmodel.StatusValid {
			continue
		}
		computation.result.Entries = append(computation.result.Entries,
			invalidEntry(plan.effective[index].strategy.ID, scenario.ID, evals[index]))
	}
	return computation, nil
}

// rankValid 返回有效项按预计毛利降序的下标序列与各自名次。
//
// 同额并列、按输入顺序稳定展示；并列后名次跳号（1、1、3）：两个并列第一说明没有
// 第二好的方案，报 1、1、2 会让人以为还有一个独立的次优方案。
func rankValid(evals []EvalResult) ([]int, map[int]int) {
	order := make([]int, 0, len(evals))
	for index := range evals {
		if evals[index].Status == simmodel.StatusValid {
			order = append(order, index)
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		return roundedYuan(evals[order[i]].Amounts.GrossProfit) > roundedYuan(evals[order[j]].Amounts.GrossProfit)
	})
	ranks := make(map[int]int, len(order))
	rank := 0
	for position, index := range order {
		if position == 0 || roundedYuan(evals[index].Amounts.GrossProfit) != roundedYuan(evals[order[position-1]].Amounts.GrossProfit) {
			rank = position + 1
		}
		ranks[index] = rank
	}
	return order, ranks
}

// validEntry 组装有效项，并按对照方案给出毛利差。
func validEntry(plan *runPlan, evals []EvalResult, index, rank int) simmodel.StrategyEntry {
	rankValue := rank
	entry := simmodel.StrategyEntry{
		StrategyID:     plan.effective[index].strategy.ID,
		Status:         simmodel.StatusValid,
		Rank:           &rankValue,
		Breakdown:      evals[index].Amounts.Model(),
		BaselineStatus: simmodel.BaselineNotSelected,
	}
	if plan.baselineIdx < 0 {
		return entry
	}
	// 对照在该情景内不可算时，其他候选照常排名，只有毛利差留空并给出原因。
	baseline := evals[plan.baselineIdx]
	if baseline.Status != simmodel.StatusValid {
		entry.BaselineStatus = simmodel.BaselineUnavailable
		entry.BaselineIssues = baseline.Issues
		return entry
	}
	_, ok := checkedSub(roundedYuan(evals[index].Amounts.GrossProfit), roundedYuan(baseline.Amounts.GrossProfit))
	if !ok {
		entry.BaselineStatus = simmodel.BaselineUnavailable
		entry.BaselineIssues = []simmodel.Issue{{
			Reason:  simmodel.ReasonAmountOutOfRange,
			Field:   simmodel.FieldSaleTons,
			Message: "毛利差超出可表示范围",
		}}
		return entry
	}
	entry.BaselineStatus = simmodel.BaselineComparable
	entry.BaselineDelta = formatWholeYuan(roundedYuan(evals[index].Amounts.GrossProfit) - roundedYuan(baseline.Amounts.GrossProfit))
	return entry
}

// invalidEntry 组装无效项：金额与排名省略，只留问题明细。
func invalidEntry(strategyID, scenarioID string, eval EvalResult) simmodel.StrategyEntry {
	detailed := make([]simmodel.Issue, 0, len(eval.Issues))
	for _, issue := range eval.Issues {
		issue.StrategyID = strategyID
		issue.ScenarioID = scenarioID
		detailed = append(detailed, issue)
	}
	return simmodel.StrategyEntry{
		StrategyID: strategyID,
		Status:     eval.Status,
		Issues:     detailed,
	}
}

// buildSummaries 汇总每个去重后方案跨情景的毛利范围。
//
// 只有全部选中情景都有有效结果时才给出区间：覆盖不全时给最低最高，会让人误以为
// 那就是该方案的全部可能结果（平台总体设计「方案生成与比较」）。
func buildSummaries(plan *runPlan, computations []scenarioComputation) []simmodel.StrategySummary {
	summaries := make([]simmodel.StrategySummary, 0, len(plan.effective))
	for index, item := range plan.effective {
		summaries = append(summaries, buildSummary(item.strategy.ID, index, computations))
	}
	return summaries
}

// buildSummary 汇总一个方案在各情景下的预计毛利。
func buildSummary(strategyID string, index int, computations []scenarioComputation) simmodel.StrategySummary {
	summary := simmodel.StrategySummary{StrategyID: strategyID, ScenarioCount: len(computations)}
	var lowest, highest int64
	missing := make([]string, 0)
	for _, computation := range computations {
		amounts := computation.amounts[index]
		if amounts == nil {
			missing = append(missing, computation.result.ScenarioID)
			continue
		}
		if summary.ValidScenarioCount == 0 || amounts.GrossProfit < lowest {
			lowest = amounts.GrossProfit
		}
		if summary.ValidScenarioCount == 0 || amounts.GrossProfit > highest {
			highest = amounts.GrossProfit
		}
		summary.ValidScenarioCount++
	}
	if len(missing) > 0 {
		summary.MissingScenarioIDs = missing
		return summary
	}
	summary.MinGrossProfit = formatWholeYuan(roundedYuan(lowest))
	summary.MaxGrossProfit = formatWholeYuan(roundedYuan(highest))
	// 区间跨度是派生数据：真溢出时宁可不给，也不显示回绕后的数字。
	if spread, ok := checkedSub(roundedYuan(highest), roundedYuan(lowest)); ok {
		summary.GrossProfitRange = formatWholeYuan(spread)
	}
	return summary
}

// buildSnapshot 组装运行快照：保留原提交的方案标识与顺序，并记下别名映射。
func buildSnapshot(plan *runPlan) simmodel.RunSnapshot {
	return simmodel.RunSnapshot{
		SchemaVersion:   plan.request.SchemaVersion,
		RuleVersion:     plan.request.RuleVersion,
		Input:           plan.request,
		StrategyAliases: plan.aliases,
	}
}

// SnapshotIDForInput 返回当前规则下规范化输入快照的确定性指纹。
//
// 该方法只校验、规范化请求并计算快照哈希，不执行情景 × 方案计算；Agent 用它核对客户端携带的已选运行快照。
func SnapshotIDForInput(input simmodel.RunRequest) (string, error) {
	plan, err := prepareRun(input)
	if err != nil {
		return "", err
	}
	return snapshotID(buildSnapshot(plan))
}

// RunIDForInput 校验输入后生成一次独立运行标识。
//
// 保留该入口兼容既有调用；运行标识不再由快照内容派生。需要校验快照一致性时使用 SnapshotIDForInput。
func RunIDForInput(input simmodel.RunRequest) (string, error) {
	if _, err := prepareRun(input); err != nil {
		return "", err
	}
	return newRunID()
}

// snapshotID 由规范化快照内容派生；相同快照与规则版本始终得到相同指纹。
func snapshotID(snapshot simmodel.RunSnapshot) (string, error) {
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return "", fmt.Errorf("序列化运行快照失败: %w", err)
	}
	sum := sha256.Sum256(payload)
	return "snapshot_" + hex.EncodeToString(sum[:16]), nil
}

// newRunID 为每次实际运行生成独立标识；运行标识不承载快照内容语义。
func newRunID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("生成运行标识失败: %w", err)
	}
	return "run_" + hex.EncodeToString(bytes[:]), nil
}
