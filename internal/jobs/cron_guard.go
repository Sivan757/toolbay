package jobs

import (
	"fmt"
	"time"

	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/sandboxjs"
)

// ValidateCronMinInterval parses a 5-field cron expression and verifies that no two consecutive
// firing times (checked over the next 20 activations) are closer than minInterval.
func ValidateCronMinInterval(expr, tz string, minInterval time.Duration) (*notify.CronSchedule, *time.Location, string, error) {
	sched, loc, normTZ, err := notify.ValidateCronExpression(expr, tz)
	if err != nil {
		return nil, nil, "", err
	}
	if minInterval <= 0 {
		return sched, loc, normTZ, nil
	}

	cur := time.Now().UTC()
	prev := sched.Next(cur, loc)
	if prev.IsZero() {
		return nil, nil, "", fmt.Errorf("%w: cron_expr %q never fires on any valid calendar date", ErrValidation, expr)
	}
	for i := 0; i < 20; i++ {
		next := sched.Next(prev, loc)
		if next.IsZero() {
			break
		}
		gap := next.Sub(prev)
		if gap < minInterval {
			return nil, nil, "", fmt.Errorf(
				"%w: 定时任务触发频率过高（相邻间隔 %v，最小允许间隔 %v）",
				ErrValidation,
				gap.Round(time.Minute),
				minInterval,
			)
		}
		prev = next
	}
	return sched, loc, normTZ, nil
}

// NormalizeAllowedHosts validates and deduplicates exact hostnames (no wildcards, schemes, or paths).
func NormalizeAllowedHosts(raw []string, maxHosts int) ([]string, error) {
	out, err := sandboxjs.NormalizeAllowedHosts(raw, maxHosts)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	return out, nil
}

// ExtractCandidateHosts scans a JS script for literal http(s) hostnames to display as UI suggestions.
func ExtractCandidateHosts(script string) []string {
	return sandboxjs.ExtractCandidateHosts(script)
}
