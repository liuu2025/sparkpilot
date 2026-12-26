package domain

type MethodCounts struct {
	Fast           int `json:"fast_scan"`
	Fallback       int `json:"precise_fallback"`
	DirectOpen     int `json:"direct_open,omitempty"`
	ScrollFallback int `json:"scroll_click_fallback,omitempty"`
	NotStarted     int `json:"not_started"`
}

// FinalMethod assigns a target to one path even if it passed both paths.
func FinalMethod(target Target) string {
	if target.LocateMethod != "" {
		return target.LocateMethod
	}
	if target.LocateAttempts > 1 || (!target.FastScanSeen && target.LocateAttempts > 0) {
		return "precise_fallback"
	}
	if target.FastScanSeen {
		return "fast_scan"
	}
	return ""
}

func CountMethods(targets []Target) MethodCounts {
	var result MethodCounts
	for _, target := range targets {
		if target.Status == TargetSkippedDailyLimit {
			continue
		}
		switch FinalMethod(target) {
		case "fast_scan":
			result.Fast++
		case "precise_fallback":
			result.Fallback++
		case "direct_open":
			result.DirectOpen++
		case "scroll_click_fallback":
			result.ScrollFallback++
		default:
			result.NotStarted++
		}
	}
	return result
}

type RunSummary struct {
	Total          int `json:"total"`
	Completed      int `json:"completed"`
	Recovered      int `json:"recovered"`
	WithErrors     int `json:"with_errors"`
	Active         int `json:"active"`
	Selected       int `json:"selected"`
	Success        int `json:"success"`
	Failed         int `json:"failed"`
	Unknown        int `json:"unknown"`
	DryVerified    int `json:"dry_verified"`
	DryFailed      int `json:"dry_failed"`
	Fast           int `json:"fast_scan"`
	Fallback       int `json:"precise_fallback"`
	DirectOpen     int `json:"direct_open,omitempty"`
	ScrollFallback int `json:"scroll_click_fallback,omitempty"`
}

type TargetPage struct {
	Targets []Target `json:"targets"`
	Total   int      `json:"total"`
	Limit   int      `json:"limit"`
	Offset  int      `json:"offset"`
}

func TargetGroup(target Target) string {
	switch target.Status {
	case TargetSent, TargetDryRunVerified:
		return "success"
	case TargetSendUnknown:
		return "unknown"
	case TargetSkippedDailyLimit:
		return "skipped"
	default:
		if target.Status.Terminal() {
			return "failed"
		}
		return "pending"
	}
}
