package domain

const (
	DailyScheduledRunLimit = 2
	DailyTestRunLimit      = 2
)

type DailyUsageMetric struct {
	Used      int  `json:"used"`
	Limit     *int `json:"limit,omitempty"`
	Remaining *int `json:"remaining,omitempty"`
	Unlimited bool `json:"unlimited"`
}

type DailyUsage struct {
	LocalDate    string           `json:"local_date"`
	DailyTargets DailyUsageMetric `json:"daily_targets"`
	Scheduled    DailyUsageMetric `json:"scheduled_runs"`
	Tests        DailyUsageMetric `json:"test_runs"`
}

func LimitedUsage(used, limit int) DailyUsageMetric {
	remaining := limit - used
	if remaining < 0 {
		remaining = 0
	}
	return DailyUsageMetric{Used: used, Limit: &limit, Remaining: &remaining}
}
