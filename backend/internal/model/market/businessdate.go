package market

import "time"

// 业务日期口径：显式业务日期优先，未提供时按东八区从查询时点推导。
// 查询服务与适配器共用同一规则，保证缓存键与适配器解析的业务日期一致。
const businessDateLayout = "2006-01-02"

// BusinessLocation 返回业务日期使用的东八区固定时区。
func BusinessLocation() *time.Location {
	return time.FixedZone("CST", 8*60*60)
}

// BusinessDate 按东八区把查询时点换算为 YYYY-MM-DD 业务日期；零值返回空串。
func BusinessDate(asOf time.Time) string {
	if asOf.IsZero() {
		return ""
	}
	return asOf.In(BusinessLocation()).Format(businessDateLayout)
}

// ResolveBusinessDate 返回业务日期：显式业务日期优先，未提供时按东八区从查询时点推导。
func ResolveBusinessDate(explicit string, asOf time.Time) string {
	if explicit != "" {
		return explicit
	}
	return BusinessDate(asOf)
}
