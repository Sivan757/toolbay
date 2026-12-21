package jobs

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Sivan757/toolbay/internal/notify"
)

var (
	// hostURLRegex extracts candidate http(s) URLs from job scripts as a UX convenience hint.
	hostURLRegex = regexp.MustCompile(`https?://([a-zA-Z0-9.-]+(?::\d+)?)`)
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
	if maxHosts <= 0 {
		maxHosts = MaxAllowedHosts
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		h := strings.ToLower(strings.TrimSpace(item))
		if h == "" {
			continue
		}
		// Allow users to paste a full URL; strip scheme/path down to host[:port] if unambiguous.
		if strings.Contains(h, "://") {
			u, err := url.Parse(h)
			if err != nil || u.Host == "" {
				return nil, fmt.Errorf("%w: invalid allowed host %q", ErrValidation, item)
			}
			h = strings.ToLower(strings.TrimSpace(u.Hostname()))
		} else {
			h = strings.TrimRight(h, "/")
			if strings.ContainsAny(h, "/?#\\ \t") {
				return nil, fmt.Errorf("%w: allowed_hosts entry %q must be a bare hostname", ErrValidation, item)
			}
			// Strip trailing port so host matching matches u.Hostname() consistently.
			if u, err := url.Parse("https://" + h); err == nil && u.Hostname() != "" {
				h = strings.ToLower(u.Hostname())
			}
		}
		if h == "" || strings.Contains(h, "*") {
			return nil, fmt.Errorf("%w: allowed_hosts entry %q cannot use wildcards", ErrValidation, item)
		}
		h = strings.TrimRight(h, ".")
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	if len(out) > maxHosts {
		return nil, fmt.Errorf("%w: allowed_hosts cannot exceed %d entries", ErrValidation, maxHosts)
	}
	sort.Strings(out)
	return out, nil
}

// ExtractCandidateHosts scans a JS script for literal http(s) hostnames to display as UI suggestions.
func ExtractCandidateHosts(script string) []string {
	matches := hostURLRegex.FindAllStringSubmatch(script, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		u, err := url.Parse("https://" + m[1])
		if err != nil {
			continue
		}
		h := strings.ToLower(strings.TrimRight(u.Hostname(), "."))
		if h == "" {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}
