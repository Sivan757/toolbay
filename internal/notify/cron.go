package notify

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

const (
	DefaultTimezone      = "Asia/Shanghai"
	MissedRunGraceWindow = 5 * time.Minute
	DefaultTickSeconds   = 15
	MinTickSeconds       = 5
	MaxTickSeconds       = 60
)

var monthNames = map[string]int{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4,
	"MAY": 5, "JUN": 6, "JUL": 7, "AUG": 8,
	"SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

var dowNames = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3,
	"THU": 4, "FRI": 5, "SAT": 6,
}

// CronSchedule represents a parsed standard 5-field cron expression (minute hour dom month dow).
type CronSchedule struct {
	raw     string
	minute  uint64 // bits 0..59
	hour    uint32 // bits 0..23
	dom     uint32 // bits 1..31
	month   uint16 // bits 1..12
	dow     uint8  // bits 0..6 (0 = Sunday, 1 = Monday .. 6 = Saturday)
	domWild bool
	dowWild bool
}

// LoadTimezone validates an IANA timezone name (defaulting empty to Asia/Shanghai).
func LoadTimezone(raw string) (*time.Location, string, error) {
	tz := strings.TrimSpace(raw)
	if tz == "" {
		tz = DefaultTimezone
	}
	if strings.EqualFold(tz, "local") {
		return nil, "", fmt.Errorf("%w: timezone must be an explicit IANA name (e.g. Asia/Shanghai or UTC)", ErrValidation)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, "", fmt.Errorf("%w: invalid timezone %q: %v", ErrValidation, tz, err)
	}
	return loc, tz, nil
}

// ParseCron parses a standard 5-field cron expression: "minute hour dom month dow".
func ParseCron(expr string) (*CronSchedule, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: cron_expr is required", ErrValidation)
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 5 {
		return nil, fmt.Errorf("%w: cron_expr must have exactly 5 fields (minute hour dom month dow), got %d", ErrValidation, len(fields))
	}

	minMask, _, err := parseCronField(fields[0], 0, 59, nil, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid cron minute field %q: %v", ErrValidation, fields[0], err)
	}
	hourMask, _, err := parseCronField(fields[1], 0, 23, nil, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid cron hour field %q: %v", ErrValidation, fields[1], err)
	}
	domMask, domWild, err := parseCronField(fields[2], 1, 31, nil, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid cron day-of-month field %q: %v", ErrValidation, fields[2], err)
	}
	monthMask, _, err := parseCronField(fields[3], 1, 12, monthNames, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid cron month field %q: %v", ErrValidation, fields[3], err)
	}
	dowMask, dowWild, err := parseCronField(fields[4], 0, 7, dowNames, true)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid cron day-of-week field %q: %v", ErrValidation, fields[4], err)
	}

	return &CronSchedule{
		raw:     strings.Join(fields, " "),
		minute:  minMask,
		hour:    uint32(hourMask),
		dom:     uint32(domMask),
		month:   uint16(monthMask),
		dow:     uint8(dowMask),
		domWild: domWild,
		dowWild: dowWild,
	}, nil
}

// ValidateCronExpression parses and validates both the 5-field cron expression and IANA timezone,
// ensuring at least one future firing time exists (rejecting impossible dates such as Feb 31).
func ValidateCronExpression(expr, tz string) (*CronSchedule, *time.Location, string, error) {
	sched, err := ParseCron(expr)
	if err != nil {
		return nil, nil, "", err
	}
	loc, normTZ, err := LoadTimezone(tz)
	if err != nil {
		return nil, nil, "", err
	}
	if sched.Next(time.Now().UTC(), loc).IsZero() {
		return nil, nil, "", fmt.Errorf("%w: cron_expr %q never fires on any valid calendar date", ErrValidation, expr)
	}
	return sched, loc, normTZ, nil
}

// Next returns the earliest activation time strictly after `after` in the given timezone.
// Returns the zero time if no match exists within the next 5 years.
func (s *CronSchedule) Next(after time.Time, loc *time.Location) time.Time {
	if s == nil {
		return time.Time{}
	}
	if loc == nil {
		loc = time.UTC
	}

	base := after.In(loc)
	// Advance strictly past `after` to the next whole minute boundary in wall-clock time.
	var cand time.Time
	if base.Second() > 0 || base.Nanosecond() > 0 {
		rem := time.Minute - time.Duration(base.Second())*time.Second - time.Duration(base.Nanosecond())
		cand = base.Add(rem)
	} else {
		cand = base.Add(time.Minute)
	}

	maxYear := base.Year() + 5
	for cand.Year() <= maxYear {
		// 1. Month match
		if s.month&(1<<uint(cand.Month())) == 0 {
			next := time.Date(cand.Year(), cand.Month()+1, 1, 0, 0, 0, 0, loc)
			if !next.After(cand) {
				next = cand.Add(24 * time.Hour)
			}
			cand = next
			continue
		}

		// 2. Day match (POSIX/Vixie DOM/DOW rule)
		if !s.matchesDay(cand) {
			next := time.Date(cand.Year(), cand.Month(), cand.Day()+1, 0, 0, 0, 0, loc)
			if !next.After(cand) {
				next = cand.Add(time.Hour)
			}
			cand = next
			continue
		}

		// 3. Hour match
		if s.hour&(1<<uint(cand.Hour())) == 0 {
			next := time.Date(cand.Year(), cand.Month(), cand.Day(), cand.Hour()+1, 0, 0, 0, loc)
			if !next.After(cand) {
				next = cand.Add(time.Hour)
			}
			cand = next
			continue
		}

		// 4. Minute match
		curMin := cand.Minute()
		if s.minute&(1<<uint(curMin)) == 0 {
			nextMin := nextSetBit(s.minute, curMin+1, 59)
			if nextMin >= 0 {
				cand = cand.Add(time.Duration(nextMin-curMin) * time.Minute)
			} else {
				next := time.Date(cand.Year(), cand.Month(), cand.Day(), cand.Hour()+1, 0, 0, 0, loc)
				if !next.After(cand) {
					next = cand.Add(time.Duration(60-curMin) * time.Minute)
				}
				cand = next
			}
			continue
		}

		if cand.After(after) {
			return cand
		}
		cand = cand.Add(time.Minute)
	}
	return time.Time{}
}

func (s *CronSchedule) matchesDay(t time.Time) bool {
	domMatch := s.dom&(1<<uint(t.Day())) != 0
	dowMatch := s.dow&(1<<uint(t.Weekday())) != 0
	if !s.domWild && !s.dowWild {
		return domMatch || dowMatch
	}
	return domMatch && dowMatch
}

func nextSetBit(mask uint64, start, maxVal int) int {
	for i := start; i <= maxVal; i++ {
		if mask&(1<<uint(i)) != 0 {
			return i
		}
	}
	return -1
}

func parseCronField(field string, minVal, maxVal int, names map[string]int, foldSevenToZero bool) (uint64, bool, error) {
	if field == "" {
		return 0, false, fmt.Errorf("empty field")
	}
	// Track standard cron wildcard semantics for DOM/DOW interaction.
	isWild := field == "*" || field == "?"
	if field == "?" {
		field = "*"
	}

	var mask uint64
	parts := strings.Split(field, ",")
	for _, part := range parts {
		if part == "" {
			return 0, false, fmt.Errorf("empty list element")
		}
		var rangePart string
		step := 1
		if slashIdx := strings.IndexByte(part, '/'); slashIdx >= 0 {
			if strings.Count(part, "/") > 1 {
				return 0, false, fmt.Errorf("multiple '/' in %q", part)
			}
			rangePart = part[:slashIdx]
			stepStr := part[slashIdx+1:]
			if stepStr == "" {
				return 0, false, fmt.Errorf("missing step in %q", part)
			}
			parsedStep, err := strconv.Atoi(stepStr)
			if err != nil || parsedStep <= 0 {
				return 0, false, fmt.Errorf("invalid step %q", stepStr)
			}
			step = parsedStep
		} else {
			rangePart = part
		}

		var start, end int
		if rangePart == "*" {
			start = minVal
			if foldSevenToZero {
				end = 6
			} else {
				end = maxVal
			}
		} else if dashIdx := strings.IndexByte(rangePart, '-'); dashIdx >= 0 {
			if strings.Count(rangePart, "-") > 1 {
				return 0, false, fmt.Errorf("multiple '-' in %q", rangePart)
			}
			var err error
			start, err = parseCronAtom(rangePart[:dashIdx], minVal, maxVal, names)
			if err != nil {
				return 0, false, err
			}
			end, err = parseCronAtom(rangePart[dashIdx+1:], minVal, maxVal, names)
			if err != nil {
				return 0, false, err
			}
			if start > end {
				return 0, false, fmt.Errorf("range start %d > end %d in %q", start, end, rangePart)
			}
		} else {
			var err error
			start, err = parseCronAtom(rangePart, minVal, maxVal, names)
			if err != nil {
				return 0, false, err
			}
			if strings.Contains(part, "/") {
				if foldSevenToZero {
					end = 6
					if start == 7 {
						start = 0
					}
				} else {
					end = maxVal
				}
			} else {
				end = start
			}
		}

		for v := start; v <= end; v += step {
			bitVal := v
			if foldSevenToZero && bitVal == 7 {
				bitVal = 0
			}
			mask |= 1 << uint(bitVal)
		}
	}

	if mask == 0 {
		return 0, false, fmt.Errorf("empty value set")
	}
	return mask, isWild, nil
}

func parseCronAtom(raw string, minVal, maxVal int, names map[string]int) (int, error) {
	if raw == "" {
		return 0, fmt.Errorf("empty value")
	}
	if names != nil {
		if v, ok := names[strings.ToUpper(raw)]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q", raw)
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("value %d out of range [%d..%d]", v, minVal, maxVal)
	}
	return v, nil
}
