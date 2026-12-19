package notify

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	MaxDataContextKVKeys    = 5
	DefaultTableSummaryRows = 5
	MaxTableSummaryRows     = 20
	maxTableScanRows        = 2000
	maxTableSummaryRunes    = 1500
	maxTemplateTitleRunes   = 200
	maxTemplateBodyRunes    = 8000
	maxTemplateLinkText     = 80
	maxTemplateLinkURL      = 1000
)

var (
	safeIdentRegex       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)
	placeholderTokenExpr = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}`)

	zhWeekdays = [7]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

	preferredRowSummaryFields = []string{
		"name", "member", "user", "title", "dish", "item", "group", "status", "note", "amount", "count",
	}
)

// NotifyDataContext specifies optional read-only KV and table summaries attached to a rule trigger.
type NotifyDataContext struct {
	KVKeys       []string                `json:"kv_keys,omitempty"`
	TableSummary *NotifyTableSummarySpec `json:"table_summary,omitempty"`
}

// NotifyTableSummarySpec selects rows from one tool table for summary and count rendering.
type NotifyTableSummarySpec struct {
	Table string            `json:"table"`
	Where map[string]string `json:"where,omitempty"`
	Limit int               `json:"limit,omitempty"`
}

// NotifyCondition declares an optional skip predicate evaluated before delivery.
type NotifyCondition struct {
	Kind      string `json:"kind"` // "always" | "kv_equals" | "kv_contains_today_weekday" | "kv_contains_tomorrow_weekday" | "row_count_gt"
	Key       string `json:"key,omitempty"`
	Path      string `json:"path,omitempty"`
	Expected  any    `json:"expected,omitempty"`
	Threshold int    `json:"threshold,omitempty"`
}

// NotifyTemplate holds the safe placeholder message fields rendered for outbound delivery.
type NotifyTemplate struct {
	Format     string `json:"format"` // "text" | "markdown" | "card"
	Title      string `json:"title"`
	Body       string `json:"body"`
	LinkURL    string `json:"link_url,omitempty"`
	LinkText   string `json:"link_text,omitempty"`
	MentionAll bool   `json:"mention_all,omitempty"`
}

// DataContextValues stores the resolved read-only KV and table data for one rule execution.
type DataContextValues struct {
	KV           map[string]any
	TableCount   int
	TableRows    []map[string]any
	TableSummary string
}

// RenderVars supplies all whitelisted values accessible to safe {{...}} template interpolation.
type RenderVars struct {
	DeliveryID    string
	RuleID        string
	ToolID        string
	ToolSlug      string
	ToolName      string
	ToolURL       string
	TriggerSource string
	EventName     string
	EventData     map[string]any
	Now           time.Time
	Loc           *time.Location
	Data          *DataContextValues
}

// ValidateDataContext checks and normalizes optional data_context settings.
func ValidateDataContext(dc *NotifyDataContext) (*NotifyDataContext, error) {
	if dc == nil {
		return nil, nil
	}
	out := &NotifyDataContext{}
	if len(dc.KVKeys) > 0 {
		seen := make(map[string]struct{}, len(dc.KVKeys))
		for _, raw := range dc.KVKeys {
			key := strings.TrimSpace(raw)
			if key == "" {
				continue
			}
			if !safeIdentRegex.MatchString(key) {
				return nil, fmt.Errorf("%w: invalid data_context kv key %q", ErrValidation, key)
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out.KVKeys = append(out.KVKeys, key)
		}
		if len(out.KVKeys) > MaxDataContextKVKeys {
			return nil, fmt.Errorf("%w: data_context.kv_keys cannot exceed %d keys", ErrValidation, MaxDataContextKVKeys)
		}
	}
	if dc.TableSummary != nil && strings.TrimSpace(dc.TableSummary.Table) != "" {
		tbl := strings.TrimSpace(dc.TableSummary.Table)
		if !safeIdentRegex.MatchString(tbl) {
			return nil, fmt.Errorf("%w: invalid data_context table_summary.table %q", ErrValidation, tbl)
		}
		limit := dc.TableSummary.Limit
		if limit <= 0 {
			limit = DefaultTableSummaryRows
		}
		if limit > MaxTableSummaryRows {
			return nil, fmt.Errorf("%w: data_context.table_summary.limit cannot exceed %d", ErrValidation, MaxTableSummaryRows)
		}
		where := make(map[string]string, len(dc.TableSummary.Where))
		for k, v := range dc.TableSummary.Where {
			nk := strings.TrimSpace(k)
			if nk == "" {
				continue
			}
			where[nk] = strings.TrimSpace(v)
		}
		if len(where) == 0 {
			where = nil
		}
		out.TableSummary = &NotifyTableSummarySpec{
			Table: tbl,
			Where: where,
			Limit: limit,
		}
	}
	if len(out.KVKeys) == 0 && out.TableSummary == nil {
		return nil, nil
	}
	return out, nil
}

// ValidateCondition validates a declarative skip condition against rule configuration.
func ValidateCondition(cond *NotifyCondition, dc *NotifyDataContext) (*NotifyCondition, error) {
	if cond == nil {
		return nil, nil
	}
	kind := strings.ToLower(strings.TrimSpace(cond.Kind))
	if kind == "" || kind == "always" {
		return &NotifyCondition{Kind: "always"}, nil
	}
	switch kind {
	case "kv_equals", "kv_contains_today_weekday", "kv_contains_tomorrow_weekday":
		key := strings.TrimSpace(cond.Key)
		if !safeIdentRegex.MatchString(key) {
			return nil, fmt.Errorf("%w: condition %q requires a valid kv key", ErrValidation, kind)
		}
		return &NotifyCondition{
			Kind:     kind,
			Key:      key,
			Path:     strings.TrimSpace(cond.Path),
			Expected: cond.Expected,
		}, nil
	case "row_count_gt":
		if dc == nil || dc.TableSummary == nil || dc.TableSummary.Table == "" {
			return nil, fmt.Errorf("%w: condition \"row_count_gt\" requires data_context.table_summary", ErrValidation)
		}
		if cond.Threshold < 0 {
			return nil, fmt.Errorf("%w: condition threshold must be >= 0", ErrValidation)
		}
		return &NotifyCondition{
			Kind:      kind,
			Threshold: cond.Threshold,
		}, nil
	default:
		return nil, fmt.Errorf("%w: unsupported condition kind %q", ErrValidation, cond.Kind)
	}
}

// ValidateTemplate validates and normalizes a notification template.
func ValidateTemplate(tpl NotifyTemplate) (NotifyTemplate, error) {
	format := strings.ToLower(strings.TrimSpace(tpl.Format))
	if format == "" {
		format = "card"
	}
	switch format {
	case "text", "markdown", "card":
	default:
		return NotifyTemplate{}, fmt.Errorf("%w: template.format must be text, markdown, or card", ErrValidation)
	}

	title := strings.TrimSpace(tpl.Title)
	body := strings.TrimSpace(tpl.Body)
	linkURL := strings.TrimSpace(tpl.LinkURL)
	linkText := strings.TrimSpace(tpl.LinkText)

	if body == "" && title == "" {
		return NotifyTemplate{}, fmt.Errorf("%w: template.body or template.title is required", ErrValidation)
	}
	if utf8.RuneCountInString(title) > maxTemplateTitleRunes {
		return NotifyTemplate{}, fmt.Errorf("%w: template.title cannot exceed %d characters", ErrValidation, maxTemplateTitleRunes)
	}
	if utf8.RuneCountInString(body) > maxTemplateBodyRunes {
		return NotifyTemplate{}, fmt.Errorf("%w: template.body cannot exceed %d characters", ErrValidation, maxTemplateBodyRunes)
	}
	if utf8.RuneCountInString(linkText) > maxTemplateLinkText {
		return NotifyTemplate{}, fmt.Errorf("%w: template.link_text cannot exceed %d characters", ErrValidation, maxTemplateLinkText)
	}
	if len(linkURL) > maxTemplateLinkURL {
		return NotifyTemplate{}, fmt.Errorf("%w: template.link_url cannot exceed %d characters", ErrValidation, maxTemplateLinkURL)
	}
	if linkURL != "" {
		lowerLink := strings.ToLower(linkURL)
		if !strings.HasPrefix(lowerLink, "https://") && !strings.HasPrefix(lowerLink, "http://") && !strings.HasPrefix(linkURL, "{{") {
			return NotifyTemplate{}, fmt.Errorf("%w: template.link_url must start with https://, http://, or a placeholder", ErrValidation)
		}
	}

	return NotifyTemplate{
		Format:     format,
		Title:      title,
		Body:       body,
		LinkURL:    linkURL,
		LinkText:   linkText,
		MentionAll: tpl.MentionAll,
	}, nil
}

// LoadDataContext fetches read-only KV values and optional table summary for toolSlug using UTC time.
func LoadDataContext(app core.App, toolSlug string, dc *NotifyDataContext, extraKVKeys ...string) (*DataContextValues, error) {
	return LoadDataContextAt(app, toolSlug, dc, time.Now().UTC(), extraKVKeys...)
}

// LoadDataContextAt fetches read-only KV values and optional table summary for toolSlug,
// safely interpolating {{now.date}} and {{tomorrow.date}} inside table_summary.where string values
// using nowInTZ (in the rule's target timezone).
func LoadDataContextAt(app core.App, toolSlug string, dc *NotifyDataContext, nowInTZ time.Time, extraKVKeys ...string) (*DataContextValues, error) {
	res := &DataContextValues{
		KV: make(map[string]any),
	}
	if app == nil {
		return res, nil
	}
	normSlug := strings.ToLower(strings.TrimSpace(toolSlug))
	if normSlug == "" {
		return res, nil
	}
	if nowInTZ.IsZero() {
		nowInTZ = time.Now().UTC()
	}

	keysToLoad := make([]string, 0, MaxDataContextKVKeys+len(extraKVKeys))
	seen := make(map[string]struct{})
	if dc != nil {
		for _, k := range dc.KVKeys {
			k = strings.TrimSpace(k)
			if k == "" || !safeIdentRegex.MatchString(k) {
				continue
			}
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			keysToLoad = append(keysToLoad, k)
		}
	}
	for _, k := range extraKVKeys {
		k = strings.TrimSpace(k)
		if k == "" || !safeIdentRegex.MatchString(k) {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		keysToLoad = append(keysToLoad, k)
	}

	for _, key := range keysToLoad {
		rec, err := app.FindFirstRecordByFilter(
			schema.ColKV,
			"tool_slug = {:slug} && key = {:key}",
			dbx.Params{"slug": normSlug, "key": key},
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, err
		}
		var val any
		_ = rec.UnmarshalJSONField("value", &val)
		res.KV[key] = val
	}

	if dc != nil && dc.TableSummary != nil && strings.TrimSpace(dc.TableSummary.Table) != "" {
		tbl := strings.TrimSpace(dc.TableSummary.Table)
		limit := dc.TableSummary.Limit
		if limit <= 0 {
			limit = DefaultTableSummaryRows
		}
		if limit > MaxTableSummaryRows {
			limit = MaxTableSummaryRows
		}

		records, err := app.FindRecordsByFilter(
			schema.ColRows,
			"tool_slug = {:slug} && table_name = {:tbl}",
			"-created",
			maxTableScanRows,
			0,
			dbx.Params{"slug": normSlug, "tbl": tbl},
		)
		if err != nil {
			return nil, err
		}

		effectiveWhere := interpolateWhereDatePlaceholders(dc.TableSummary.Where, nowInTZ)
		matchedRows := make([]map[string]any, 0, limit)
		total := 0
		for _, rec := range records {
			rowData := make(map[string]any)
			_ = rec.UnmarshalJSONField("data", &rowData)
			if len(effectiveWhere) > 0 && !matchesRowWhere(rowData, effectiveWhere) {
				continue
			}
			total++
			if len(matchedRows) < limit {
				matchedRows = append(matchedRows, rowData)
			}
		}
		res.TableCount = total
		res.TableRows = matchedRows
		res.TableSummary = formatTableSummary(matchedRows, total)
	}

	return res, nil
}

// EvaluateCondition checks whether a rule should proceed or skip delivery.
func EvaluateCondition(cond *NotifyCondition, data *DataContextValues, now time.Time, loc *time.Location) (bool, string) {
	if cond == nil {
		return true, ""
	}
	kind := strings.ToLower(strings.TrimSpace(cond.Kind))
	if kind == "" || kind == "always" {
		return true, ""
	}
	if loc == nil {
		loc = time.UTC
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	switch kind {
	case "kv_equals":
		if data == nil {
			return false, "condition_not_met: kv_equals (missing kv context)"
		}
		rawVal, ok := data.KV[cond.Key]
		if !ok {
			return false, fmt.Sprintf("condition_not_met: kv key %q not found", cond.Key)
		}
		actual, ok := lookupDotPath(rawVal, cond.Path)
		if !ok {
			return false, fmt.Sprintf("condition_not_met: kv path %q.%q not found", cond.Key, cond.Path)
		}
		if !valuesEqual(actual, cond.Expected) {
			return false, fmt.Sprintf("condition_not_met: kv %q did not match expected value", cond.Key)
		}
		return true, ""

	case "kv_contains_today_weekday", "kv_contains_tomorrow_weekday":
		if data == nil {
			return false, fmt.Sprintf("condition_not_met: %s (missing kv context)", kind)
		}
		rawVal, ok := data.KV[cond.Key]
		if !ok {
			return false, fmt.Sprintf("condition_not_met: kv key %q not found", cond.Key)
		}
		targetVal, ok := lookupDotPath(rawVal, cond.Path)
		if !ok {
			return false, fmt.Sprintf("condition_not_met: kv path %q.%q not found", cond.Key, cond.Path)
		}
		targetTime := now.In(loc)
		dayLabel := "today"
		if kind == "kv_contains_tomorrow_weekday" {
			targetTime = targetTime.AddDate(0, 0, 1)
			dayLabel = "tomorrow"
		}
		wd := targetTime.Weekday()
		if containsWeekday(targetVal, wd) {
			return true, ""
		}
		return false, fmt.Sprintf("condition_not_met: %s (%s) not in %s", dayLabel, zhWeekdays[wd], cond.Key)

	case "row_count_gt":
		count := 0
		if data != nil {
			count = data.TableCount
		}
		if count > cond.Threshold {
			return true, ""
		}
		return false, fmt.Sprintf("condition_not_met: row_count_gt (%d <= %d)", count, cond.Threshold)

	default:
		return false, fmt.Sprintf("condition_not_met: unknown condition kind %q", cond.Kind)
	}
}

// RenderTemplate performs safe whitelisted {{var.path}} string interpolation without text/template execution.
func RenderTemplate(tpl NotifyTemplate, vars RenderVars) RenderedMessage {
	loc := vars.Loc
	if loc == nil {
		loc = time.UTC
	}
	now := vars.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	nowInTZ := now.In(loc)

	interpolate := func(src string) string {
		if !strings.Contains(src, "{{") {
			return src
		}
		return placeholderTokenExpr.ReplaceAllStringFunc(src, func(match string) string {
			sub := placeholderTokenExpr.FindStringSubmatch(match)
			if len(sub) < 2 {
				return ""
			}
			val, handled := resolveWhitelistedPlaceholder(sub[1], vars, nowInTZ)
			if !handled {
				return ""
			}
			return val
		})
	}

	linkURL := strings.TrimSpace(interpolate(tpl.LinkURL))
	if linkURL != "" {
		lower := strings.ToLower(linkURL)
		if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
			linkURL = ""
		}
	}

	ctxPayload := make(map[string]any)
	if vars.Data != nil {
		if len(vars.Data.KV) > 0 {
			ctxPayload["kv"] = vars.Data.KV
		}
		if vars.Data.TableRows != nil || vars.Data.TableSummary != "" || vars.Data.TableCount > 0 {
			ctxPayload["table"] = map[string]any{
				"count":   vars.Data.TableCount,
				"summary": vars.Data.TableSummary,
			}
		}
	}
	if len(vars.EventData) > 0 {
		ctxPayload["event"] = vars.EventData
	}

	format := strings.ToLower(strings.TrimSpace(tpl.Format))
	if format == "" {
		format = "card"
	}

	return RenderedMessage{
		DeliveryID:    vars.DeliveryID,
		RuleID:        vars.RuleID,
		ToolID:        vars.ToolID,
		ToolSlug:      vars.ToolSlug,
		ToolName:      vars.ToolName,
		TriggerSource: vars.TriggerSource,
		EventName:     vars.EventName,
		Format:        format,
		Title:         interpolate(tpl.Title),
		Body:          interpolate(tpl.Body),
		LinkURL:       linkURL,
		LinkText:      interpolate(tpl.LinkText),
		MentionAll:    tpl.MentionAll,
		Timestamp:     now.UTC(),
		Context:       ctxPayload,
		EventData:     vars.EventData,
	}
}

func resolveWhitelistedPlaceholder(expr string, vars RenderVars, nowInTZ time.Time) (string, bool) {
	switch expr {
	case "app.slug":
		return vars.ToolSlug, true
	case "app.name":
		return vars.ToolName, true
	case "app.url":
		return vars.ToolURL, true
	case "now.date":
		return nowInTZ.Format("2006-01-02"), true
	case "now.time":
		return nowInTZ.Format("15:04"), true
	case "now.weekday":
		return zhWeekdays[nowInTZ.Weekday()], true
	case "now.iso":
		return nowInTZ.Format(time.RFC3339), true
	case "tomorrow.date":
		return nowInTZ.AddDate(0, 0, 1).Format("2006-01-02"), true
	case "tomorrow.weekday":
		return zhWeekdays[nowInTZ.AddDate(0, 0, 1).Weekday()], true
	case "trigger.type":
		return vars.TriggerSource, true
	case "trigger.event":
		return vars.EventName, true
	case "table.count":
		if vars.Data == nil {
			return "0", true
		}
		return strconv.Itoa(vars.Data.TableCount), true
	case "table.summary":
		if vars.Data == nil {
			return "", true
		}
		return vars.Data.TableSummary, true
	}

	if strings.HasPrefix(expr, "kv.") {
		rest := strings.TrimPrefix(expr, "kv.")
		if rest == "" || vars.Data == nil {
			return "", true
		}
		key, subPath, _ := strings.Cut(rest, ".")
		rawVal, ok := vars.Data.KV[key]
		if !ok {
			return "", true
		}
		val, ok := lookupDotPath(rawVal, subPath)
		if !ok {
			return "", true
		}
		return formatScalarOrJSON(val), true
	}

	if strings.HasPrefix(expr, "event.") {
		rest := strings.TrimPrefix(expr, "event.")
		if rest == "" || len(vars.EventData) == 0 {
			return "", true
		}
		val, ok := lookupDotPath(vars.EventData, rest)
		if !ok {
			return "", true
		}
		return formatScalarOrJSON(val), true
	}

	return "", false
}

func lookupDotPath(root any, path string) (any, bool) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return root, true
	}
	cur := root
	for _, seg := range strings.Split(trimmed, ".") {
		if seg == "" {
			return nil, false
		}
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

func containsWeekday(val any, wd time.Weekday) bool {
	var items []any
	switch typed := val.(type) {
	case []any:
		items = typed
	case []int:
		for _, v := range typed {
			items = append(items, v)
		}
	case []float64:
		for _, v := range typed {
			items = append(items, v)
		}
	case []string:
		for _, v := range typed {
			items = append(items, v)
		}
	default:
		return false
	}

	isoNum := int(wd)
	if isoNum == 0 {
		isoNum = 7 // ISO Monday=1..Sunday=7
	}
	for _, item := range items {
		if matchesWeekdayToken(item, wd, isoNum) {
			return true
		}
	}
	return false
}

func matchesWeekdayToken(item any, wd time.Weekday, isoNum int) bool {
	switch v := item.(type) {
	case int:
		return v == isoNum || (wd == time.Sunday && v == 0)
	case int64:
		return int(v) == isoNum || (wd == time.Sunday && v == 0)
	case float64:
		if math.Trunc(v) != v {
			return false
		}
		n := int(v)
		return n == isoNum || (wd == time.Sunday && n == 0)
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return int(n) == isoNum || (wd == time.Sunday && n == 0)
		}
		return false
	case string:
		norm := strings.ToLower(strings.TrimSpace(v))
		if norm == "" {
			return false
		}
		if n, err := strconv.Atoi(norm); err == nil {
			return n == isoNum || (wd == time.Sunday && n == 0)
		}
		switch wd {
		case time.Sunday:
			return norm == "sun" || norm == "sunday" || norm == "周日" || norm == "星期日" || norm == "星期天"
		case time.Monday:
			return norm == "mon" || norm == "monday" || norm == "周一" || norm == "星期一"
		case time.Tuesday:
			return norm == "tue" || norm == "tues" || norm == "tuesday" || norm == "周二" || norm == "星期二"
		case time.Wednesday:
			return norm == "wed" || norm == "wednesday" || norm == "周三" || norm == "星期三"
		case time.Thursday:
			return norm == "thu" || norm == "thur" || norm == "thurs" || norm == "thursday" || norm == "周四" || norm == "星期四"
		case time.Friday:
			return norm == "fri" || norm == "friday" || norm == "周五" || norm == "星期五"
		case time.Saturday:
			return norm == "sat" || norm == "saturday" || norm == "周六" || norm == "星期六"
		}
	}
	return false
}

func valuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	// Compare numbers numerically (JSON decodes numbers as float64 while callers may pass int).
	if fa, okA := toFloat64(a); okA {
		if fb, okB := toFloat64(b); okB {
			return fa == fb
		}
	}
	rawA, errA := json.Marshal(a)
	rawB, errB := json.Marshal(b)
	if errA == nil && errB == nil {
		return string(rawA) == string(rawB)
	}
	return formatScalarOrJSON(a) == formatScalarOrJSON(b)
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func formatScalarOrJSON(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if math.Trunc(t) == t {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	default:
		raw, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(raw)
	}
}

func interpolateWhereDatePlaceholders(where map[string]string, nowInTZ time.Time) map[string]string {
	if len(where) == 0 {
		return nil
	}
	nowDate := nowInTZ.Format("2006-01-02")
	tomorrowDate := nowInTZ.AddDate(0, 0, 1).Format("2006-01-02")
	resolved := make(map[string]string, len(where))
	for k, v := range where {
		if !strings.Contains(v, "{{") {
			resolved[k] = v
			continue
		}
		resolved[k] = placeholderTokenExpr.ReplaceAllStringFunc(v, func(match string) string {
			sub := placeholderTokenExpr.FindStringSubmatch(match)
			if len(sub) < 2 {
				return match
			}
			switch sub[1] {
			case "now.date":
				return nowDate
			case "tomorrow.date":
				return tomorrowDate
			default:
				return match
			}
		})
	}
	return resolved
}

func matchesRowWhere(data map[string]any, where map[string]string) bool {
	for k, want := range where {
		val, ok := lookupDotPath(data, k)
		if !ok {
			return false
		}
		if strings.TrimSpace(formatScalarOrJSON(val)) != strings.TrimSpace(want) {
			return false
		}
	}
	return true
}

func formatTableSummary(rows []map[string]any, total int) string {
	if len(rows) == 0 {
		return "暂无记录"
	}
	prefOrder := make(map[string]int, len(preferredRowSummaryFields))
	for i, k := range preferredRowSummaryFields {
		prefOrder[k] = i
	}

	var lines []string
	for _, row := range rows {
		keys := make([]string, 0, len(row))
		for k, v := range row {
			if v == nil || strings.TrimSpace(formatScalarOrJSON(v)) == "" {
				continue
			}
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			pi, okI := prefOrder[strings.ToLower(keys[i])]
			pj, okJ := prefOrder[strings.ToLower(keys[j])]
			if okI && okJ {
				return pi < pj
			}
			if okI {
				return true
			}
			if okJ {
				return false
			}
			return keys[i] < keys[j]
		})

		parts := make([]string, 0, min(len(keys), 5))
		for _, k := range keys {
			if len(parts) >= 5 {
				break
			}
			sv := strings.TrimSpace(formatScalarOrJSON(row[k]))
			if sv == "" {
				continue
			}
			if utf8.RuneCountInString(sv) > 60 {
				sv = string([]rune(sv)[:60]) + "…"
			}
			parts = append(parts, fmt.Sprintf("%s: %s", k, sv))
		}
		if len(parts) > 0 {
			lines = append(lines, "- "+strings.Join(parts, " · "))
		}
	}
	if len(lines) == 0 {
		return fmt.Sprintf("共 %d 条记录", total)
	}
	if total > len(rows) {
		lines = append(lines, fmt.Sprintf("… 等共 %d 条", total))
	}
	out := strings.Join(lines, "\n")
	if utf8.RuneCountInString(out) > maxTableSummaryRunes {
		out = string([]rune(out)[:maxTableSummaryRunes]) + "…"
	}
	return out
}
