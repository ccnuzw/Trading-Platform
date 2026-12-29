package simulation

import (
	"context"

	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
)

// currentRuleVersion 是服务端当前执行的规则版本。
const currentRuleVersion = "corn_basis_sale_v2"

// 同步接口的规模上限。
//
// 首期一次推演同步返回，全部计算在请求内完成：上限按「单次请求仍能在一秒内返回、
// 响应体仍在百 KB 级」定标。超限时整次返回限制提示，由用户缩小输入，而不是悄悄截断
// ——截断会让「最优方案」的比较语义失真（第 5 节「生成与去重」）。
const (
	// MaxCandidateStrategies 是候选生成一次展开的方案数量上限。
	MaxCandidateStrategies = 200
	// MaxScenarioExpansions 是情景展开一次生成的情景数量上限。
	MaxScenarioExpansions = 100
	// MaxScenarioChanges 是情景展开一次应用的增减项数量上限。
	MaxScenarioChanges = 1000
	// MaxStrategyBatches 是单个方案允许的采购批次数量上限。
	MaxStrategyBatches = 20
	// MaxScenarioPriceEntries 是一次运行允许携带的未来现货价格项总数。
	MaxScenarioPriceEntries = 5000
	// MaxRunEvaluations 是一次运行评估的情景 × 候选组合数量上限。
	MaxRunEvaluations = 2000
)

// Service 提供推演领域的候选生成、情景展开与运行比较。
//
// 本服务没有任何外部依赖：首期一次推演同步执行，输入随请求提交、结果随响应返回，
// 不需要持久化（D5）。依赖为空也让同一份规则可以被工作台和后续的 Agent 复用。
type Service struct{}

// NewService 构造推演服务。
func NewService() *Service {
	return &Service{}
}

// checkContext 响应请求取消与超时。
//
// 客户端已经断开时继续算完没有意义：结果没人收，白占 CPU（A8）。
func checkContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return errcode.ErrSimulationCanceled.WithCause(err)
	}
	return nil
}
