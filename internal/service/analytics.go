package service

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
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
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	maxCustomEventsPerSlugDay  = 50
	maxPropCombosPerSlugDay    = 200
	overflowPropHash           = "__other__"
	maxPendingVisitorsPerFlush = 20000
	maxPendingCountersPerFlush = 10000
)

var (
	shanghaiTZ     = time.FixedZone("CST", 8*3600)
	eventNameRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,47}$`)
	propKeyRegex   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,31}$`)
)

// AnalyticsTotals aggregates metrics across the queried window.
type AnalyticsTotals struct {
	Views        int `json:"views"`
	UV           int `json:"uv"`
	Interactions int `json:"interactions"`
	DataWrites   int `json:"data_writes"`
	CustomEvents int `json:"custom_events"`
}

// DailyAnalyticsPoint captures per-day metrics.
type DailyAnalyticsPoint struct {
	Day          string `json:"day"`
	Views        int    `json:"views"`
	UV           int    `json:"uv"`
	Interactions int    `json:"interactions"`
}

// VersionAnalyticsSummary captures per-version metrics and feedback counts.
type VersionAnalyticsSummary struct {
	Version           int `json:"version"`
	Views             int `json:"views"`
	UV                int `json:"uv"`
	Interactions      int `json:"interactions"`
	FeedbackCount     int `json:"feedback_count"`
	OpenFeedbackCount int `json:"open_feedback_count"`
}

// EventCountDTO aggregates counts for an event name.
type EventCountDTO struct {
	EventName string `json:"event_name"`
	Count     int    `json:"count"`
}

// ToolAnalyticsQuery controls filtering and grouping for tool analytics queries.
type ToolAnalyticsQuery struct {
	Days    int
	Event   string
	GroupBy []string
	Limit   int
}

// EventBreakdownDTO captures event counts grouped by structured event property dimensions.
type EventBreakdownDTO struct {
	EventName  string            `json:"event_name"`
	Dimensions map[string]string `json:"dimensions"`
	Count      int               `json:"count"`
}

// ToolAnalyticsResponse is returned by GET /api/toolbay/tools/{slug}/analytics.
type ToolAnalyticsResponse struct {
	Slug              string                    `json:"slug"`
	Days              int                       `json:"days"`
	Event             string                    `json:"event,omitempty"`
	GroupBy           []string                  `json:"group_by,omitempty"`
	AvailablePropKeys []string                  `json:"available_prop_keys,omitempty"`
	Totals            AnalyticsTotals           `json:"totals"`
	Daily             []DailyAnalyticsPoint     `json:"daily"`
	Versions          []VersionAnalyticsSummary `json:"versions"`
	Events            []EventCountDTO           `json:"events"`
	Breakdown         []EventBreakdownDTO       `json:"breakdown,omitempty"`
}

// OverviewTotals summarizes all manageable tools for a creator.
type OverviewTotals struct {
	ToolCount     int `json:"tool_count"`
	PublicCount   int `json:"public_count"`
	PrivateCount  int `json:"private_count"`
	PasscodeCount int `json:"passcode_count"`
	Views         int `json:"views"`
	UV            int `json:"uv"`
	Interactions  int `json:"interactions"`
	OpenFeedback  int `json:"open_feedback"`
}

// ConsoleOverviewResponse is returned by GET /api/toolbay/console/overview.
type ConsoleOverviewResponse struct {
	Days           int            `json:"days"`
	Totals         OverviewTotals `json:"totals"`
	Quota          QuotaSummary   `json:"quota"`
	Tools          []ToolDTO      `json:"tools"`
	RecentFeedback []FeedbackDTO  `json:"recent_feedback"`
}

// ValidateEventName verifies that eventName is allowed for custom tracking.
func ValidateEventName(eventName string) error {
	trimmed := strings.TrimSpace(eventName)
	if trimmed == "" || !eventNameRegex.MatchString(trimmed) {
		return fmt.Errorf("%w: 事件名称格式无效（仅支持 1-48 位字母、数字及 _.:-）", ErrValidation)
	}
	if strings.EqualFold(trimmed, "view") {
		return fmt.Errorf("%w: 事件名称不能使用保留字 view", ErrValidation)
	}
	return nil
}

// SanitizeEventProps normalizes structured analytics event properties:
// max 5 alphabetically first valid keys, scalar values only, trimmed and truncated to 64 runes.
func SanitizeEventProps(raw map[string]any) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	cleaned := make(map[string]string)
	keys := make([]string, 0, len(raw))
	for rawKey, rawVal := range raw {
		k := strings.TrimSpace(rawKey)
		if !propKeyRegex.MatchString(k) {
			continue
		}
		strVal, ok := scalarPropString(rawVal)
		if !ok {
			continue
		}
		strVal = strings.TrimSpace(strVal)
		if strVal == "" {
			continue
		}
		strVal = truncatePropRunes(strVal, 64)
		if _, exists := cleaned[k]; !exists {
			keys = append(keys, k)
		}
		cleaned[k] = strVal
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	if len(keys) > 5 {
		keys = keys[:5]
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		out[k] = cleaned[k]
	}
	return out
}

func scalarPropString(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	switch t := v.(type) {
	case string:
		return t, true
	case bool:
		if t {
			return "true", true
		}
		return "false", true
	case int:
		return strconv.Itoa(t), true
	case int8:
		return strconv.FormatInt(int64(t), 10), true
	case int16:
		return strconv.FormatInt(int64(t), 10), true
	case int32:
		return strconv.FormatInt(int64(t), 10), true
	case int64:
		return strconv.FormatInt(t, 10), true
	case uint:
		return strconv.FormatUint(uint64(t), 10), true
	case uint8:
		return strconv.FormatUint(uint64(t), 10), true
	case uint16:
		return strconv.FormatUint(uint64(t), 10), true
	case uint32:
		return strconv.FormatUint(uint64(t), 10), true
	case uint64:
		return strconv.FormatUint(t, 10), true
	case float32:
		f := float64(t)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', -1, 32), true
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return "", false
		}
		return strconv.FormatFloat(t, 'f', -1, 64), true
	case json.Number:
		return t.String(), true
	default:
		return "", false
	}
}

func truncatePropRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= maxRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

// TodayShanghai returns the current YYYY-MM-DD date string in Asia/Shanghai (UTC+8).
func TodayShanghai() string {
	return time.Now().In(shanghaiTZ).Format("2006-01-02")
}

func dateRangeShanghai(days int) (int, []string, string) {
	if days <= 0 {
		days = 7
	}
	if days > 90 {
		days = 90
	}
	now := time.Now().In(shanghaiTZ)
	list := make([]string, 0, days)
	for i := days - 1; i >= 0; i-- {
		list = append(list, now.AddDate(0, 0, -i).Format("2006-01-02"))
	}
	return days, list, list[0]
}

type analyticsCounterKey struct {
	slug      string
	version   int
	day       string
	eventName string
}

type analyticsVisitorKey struct {
	slug        string
	version     int
	day         string
	visitorHash string
}

type analyticsSlugDayKey struct {
	slug string
	day  string
}

type analyticsPropKey struct {
	slug      string
	version   int
	day       string
	eventName string
	propsHash string
	propsJSON string
}

type analyticsBuffer struct {
	counters     map[analyticsCounterKey]int
	visitors     map[analyticsVisitorKey]struct{}
	customEvents map[analyticsSlugDayKey]map[string]struct{}
	propCounts   map[analyticsPropKey]int
	propCombos   map[analyticsSlugDayKey]map[string]struct{}
}

func newAnalyticsBuffer() *analyticsBuffer {
	return &analyticsBuffer{
		counters:     make(map[analyticsCounterKey]int),
		visitors:     make(map[analyticsVisitorKey]struct{}),
		customEvents: make(map[analyticsSlugDayKey]map[string]struct{}),
		propCounts:   make(map[analyticsPropKey]int),
		propCombos:   make(map[analyticsSlugDayKey]map[string]struct{}),
	}
}

func (s *OpsWebhookService) ensureAnalyticsBufferLocked() {
	if s.analyticsBuf == nil {
		s.analyticsBuf = newAnalyticsBuffer()
	}
}

// PendingAnalyticsCount returns the number of aggregated counter and visitor entries waiting to be flushed.
func (s *OpsWebhookService) PendingAnalyticsCount() int {
	s.analyticsBufMu.Lock()
	defer s.analyticsBufMu.Unlock()
	if s.analyticsBuf == nil {
		return 0
	}
	return len(s.analyticsBuf.counters) + len(s.analyticsBuf.visitors) + len(s.analyticsBuf.propCounts)
}

// RecordPageViewAsync buffers a page view and unique visitor in memory for batched persistence.
func (s *OpsWebhookService) RecordPageViewAsync(slug string, version int, visitorHash string) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	if norm == "" {
		return
	}
	day := TodayShanghai()

	s.analyticsBufMu.Lock()
	defer s.analyticsBufMu.Unlock()
	s.ensureAnalyticsBufferLocked()

	counterKey := analyticsCounterKey{
		slug:      norm,
		version:   version,
		day:       day,
		eventName: "view",
	}
	if _, exists := s.analyticsBuf.counters[counterKey]; exists || len(s.analyticsBuf.counters) < maxPendingCountersPerFlush {
		s.analyticsBuf.counters[counterKey]++
	}
	if visitorHash != "" && len(s.analyticsBuf.visitors) < maxPendingVisitorsPerFlush {
		s.analyticsBuf.visitors[analyticsVisitorKey{
			slug:        norm,
			version:     version,
			day:         day,
			visitorHash: visitorHash,
		}] = struct{}{}
	}
}

// RecordEventAsync buffers an interaction event (e.g. data_write or custom event) in memory for batched persistence.
func (s *OpsWebhookService) RecordEventAsync(slug string, version int, eventName string) {
	s.RecordEventWithPropsAsync(slug, version, eventName, nil)
}

// RecordEventWithPropsAsync buffers an interaction event and optional sanitized structured props for batched persistence.
func (s *OpsWebhookService) RecordEventWithPropsAsync(slug string, version int, eventName string, rawProps map[string]any) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	ev := strings.TrimSpace(eventName)
	if norm == "" || ValidateEventName(ev) != nil {
		return
	}
	day := TodayShanghai()
	sanitized := SanitizeEventProps(rawProps)

	s.analyticsBufMu.Lock()
	defer s.analyticsBufMu.Unlock()
	s.ensureAnalyticsBufferLocked()

	sdKey := analyticsSlugDayKey{slug: norm, day: day}
	if ev != "data_write" {
		distinct := s.analyticsBuf.customEvents[sdKey]
		if distinct == nil {
			distinct = make(map[string]struct{})
			s.analyticsBuf.customEvents[sdKey] = distinct
		}
		if _, exists := distinct[ev]; !exists && len(distinct) >= maxCustomEventsPerSlugDay {
			return
		}
		distinct[ev] = struct{}{}
	}

	s.analyticsBuf.counters[analyticsCounterKey{
		slug:      norm,
		version:   version,
		day:       day,
		eventName: ev,
	}]++

	if len(sanitized) > 0 {
		rawJSON, err := json.Marshal(sanitized)
		if err != nil {
			return
		}
		sum := sha256.Sum256(rawJSON)
		propsHash := hex.EncodeToString(sum[:])
		propsJSON := string(rawJSON)

		combos := s.analyticsBuf.propCombos[sdKey]
		if combos == nil {
			combos = make(map[string]struct{})
			s.analyticsBuf.propCombos[sdKey] = combos
		}
		comboID := ev + "\x00" + propsHash
		if _, exists := combos[comboID]; !exists {
			if len(combos) >= maxPropCombosPerSlugDay {
				propsHash = overflowPropHash
				propsJSON = `{"_overflow":"other"}`
			} else {
				combos[comboID] = struct{}{}
			}
		}

		s.analyticsBuf.propCounts[analyticsPropKey{
			slug:      norm,
			version:   version,
			day:       day,
			eventName: ev,
			propsHash: propsHash,
			propsJSON: propsJSON,
		}]++
	}
}

// FlushAnalytics atomically swaps the pending in-memory analytics buffer and writes aggregated deltas to SQLite.
func (s *OpsWebhookService) FlushAnalytics() error {
	if s.app == nil || !s.app.IsBootstrapped() {
		return nil
	}

	s.analyticsBufMu.Lock()
	if s.analyticsBuf == nil || (len(s.analyticsBuf.counters) == 0 && len(s.analyticsBuf.visitors) == 0 && len(s.analyticsBuf.propCounts) == 0) {
		s.analyticsBufMu.Unlock()
		return nil
	}
	pending := s.analyticsBuf
	s.analyticsBuf = newAnalyticsBuffer()
	s.analyticsBufMu.Unlock()

	s.analyticsMu.Lock()
	defer s.analyticsMu.Unlock()

	if s.app == nil || !s.app.IsBootstrapped() {
		return nil
	}

	return s.app.RunInTransaction(func(txApp core.App) error {
		dailyCol, err := txApp.FindCollectionByNameOrId(schema.ColAnalyticsDaily)
		if err != nil {
			return err
		}
		visitorsCol, err := txApp.FindCollectionByNameOrId(schema.ColAnalyticsVisitors)
		if err != nil {
			return err
		}
		propsCol, err := txApp.FindCollectionByNameOrId(schema.ColAnalyticsProps)
		if err != nil {
			return err
		}

		existingCustomBySlugDay := make(map[analyticsSlugDayKey]map[string]struct{})
		existingPropsBySlugDay := make(map[analyticsSlugDayKey]map[string]struct{})

		for ck, delta := range pending.counters {
			if delta <= 0 {
				continue
			}
			rec, err := txApp.FindFirstRecordByFilter(
				schema.ColAnalyticsDaily,
				"tool_slug = {:slug} && version = {:ver} && day = {:day} && event_name = {:ev}",
				dbx.Params{"slug": ck.slug, "ver": ck.version, "day": ck.day, "ev": ck.eventName},
			)
			if err == nil && rec != nil {
				rec.Set("count", rec.GetInt("count")+delta)
				if err := txApp.Save(rec); err != nil {
					return err
				}
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}

			if ck.eventName != "view" && ck.eventName != "data_write" {
				sdKey := analyticsSlugDayKey{slug: ck.slug, day: ck.day}
				distinct := existingCustomBySlugDay[sdKey]
				if distinct == nil {
					existing, listErr := txApp.FindRecordsByFilter(
						schema.ColAnalyticsDaily,
						"tool_slug = {:slug} && day = {:day} && event_name != 'view' && event_name != 'data_write'",
						"",
						500,
						0,
						dbx.Params{"slug": ck.slug, "day": ck.day},
					)
					if listErr != nil {
						return listErr
					}
					distinct = make(map[string]struct{}, len(existing))
					for _, r := range existing {
						distinct[r.GetString("event_name")] = struct{}{}
					}
					existingCustomBySlugDay[sdKey] = distinct
				}
				if _, exists := distinct[ck.eventName]; !exists && len(distinct) >= maxCustomEventsPerSlugDay {
					continue
				}
				distinct[ck.eventName] = struct{}{}
			}

			newRec := core.NewRecord(dailyCol)
			if tr, tErr := txApp.FindFirstRecordByFilter(schema.ColTools, "slug = {:s}", dbx.Params{"s": ck.slug}); tErr == nil && tr != nil {
				newRec.Set("tool_id", tr.Id)
			}
			newRec.Set("tool_slug", ck.slug)
			newRec.Set("version", ck.version)
			newRec.Set("day", ck.day)
			newRec.Set("event_name", ck.eventName)
			newRec.Set("count", delta)
			if err := txApp.Save(newRec); err != nil {
				return err
			}
		}

		for vk := range pending.visitors {
			_, err := txApp.FindFirstRecordByFilter(
				schema.ColAnalyticsVisitors,
				"tool_slug = {:slug} && version = {:ver} && day = {:day} && visitor_hash = {:vh}",
				dbx.Params{"slug": vk.slug, "ver": vk.version, "day": vk.day, "vh": vk.visitorHash},
			)
			if err == nil {
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			rec := core.NewRecord(visitorsCol)
			if tr, tErr := txApp.FindFirstRecordByFilter(schema.ColTools, "slug = {:s}", dbx.Params{"s": vk.slug}); tErr == nil && tr != nil {
				rec.Set("tool_id", tr.Id)
			}
			rec.Set("tool_slug", vk.slug)
			rec.Set("version", vk.version)
			rec.Set("day", vk.day)
			rec.Set("visitor_hash", vk.visitorHash)
			if err := txApp.Save(rec); err != nil {
				return err
			}
		}

		for pk, delta := range pending.propCounts {
			if delta <= 0 {
				continue
			}
			targetHash := pk.propsHash
			targetJSON := pk.propsJSON
			if targetHash != overflowPropHash {
				sdKey := analyticsSlugDayKey{slug: pk.slug, day: pk.day}
				distinct := existingPropsBySlugDay[sdKey]
				if distinct == nil {
					existing, listErr := txApp.FindRecordsByFilter(
						schema.ColAnalyticsProps,
						"tool_slug = {:slug} && day = {:day} && props_hash != {:ov}",
						"",
						500,
						0,
						dbx.Params{"slug": pk.slug, "day": pk.day, "ov": overflowPropHash},
					)
					if listErr != nil {
						return listErr
					}
					distinct = make(map[string]struct{}, len(existing))
					for _, r := range existing {
						distinct[r.GetString("event_name")+"\x00"+r.GetString("props_hash")] = struct{}{}
					}
					existingPropsBySlugDay[sdKey] = distinct
				}
				comboID := pk.eventName + "\x00" + targetHash
				if _, exists := distinct[comboID]; !exists {
					if len(distinct) >= maxPropCombosPerSlugDay {
						targetHash = overflowPropHash
						targetJSON = `{"_overflow":"other"}`
					} else {
						distinct[comboID] = struct{}{}
					}
				}
			}

			rec, err := txApp.FindFirstRecordByFilter(
				schema.ColAnalyticsProps,
				"tool_slug = {:slug} && version = {:ver} && day = {:day} && event_name = {:ev} && props_hash = {:ph}",
				dbx.Params{"slug": pk.slug, "ver": pk.version, "day": pk.day, "ev": pk.eventName, "ph": targetHash},
			)
			if err == nil && rec != nil {
				rec.Set("count", rec.GetInt("count")+delta)
				if err := txApp.Save(rec); err != nil {
					return err
				}
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}

			var propsMap map[string]string
			_ = json.Unmarshal([]byte(targetJSON), &propsMap)
			if propsMap == nil {
				propsMap = map[string]string{}
			}
			newRec := core.NewRecord(propsCol)
			if tr, tErr := txApp.FindFirstRecordByFilter(schema.ColTools, "slug = {:s}", dbx.Params{"s": pk.slug}); tErr == nil && tr != nil {
				newRec.Set("tool_id", tr.Id)
			}
			newRec.Set("tool_slug", pk.slug)
			newRec.Set("version", pk.version)
			newRec.Set("day", pk.day)
			newRec.Set("event_name", pk.eventName)
			newRec.Set("props_hash", targetHash)
			newRec.Set("props", propsMap)
			newRec.Set("count", delta)
			if err := txApp.Save(newRec); err != nil {
				return err
			}
		}

		return nil
	})
}

type toolWindowSummary struct {
	views        int
	uv           int
	interactions int
	openFeedback int
}

func (s *OpsWebhookService) toolSummary(slug string, days int) toolWindowSummary {
	var out toolWindowSummary
	_, _, startDay := dateRangeShanghai(days)

	if dailyRecs, err := s.app.FindRecordsByFilter(
		schema.ColAnalyticsDaily,
		"tool_slug = {:slug} && day >= {:start}",
		"",
		5000,
		0,
		dbx.Params{"slug": slug, "start": startDay},
	); err == nil {
		for _, r := range dailyRecs {
			c := r.GetInt("count")
			if r.GetString("event_name") == "view" {
				out.views += c
			} else {
				out.interactions += c
			}
		}
	}

	if visitorRecs, err := s.app.FindRecordsByFilter(
		schema.ColAnalyticsVisitors,
		"tool_slug = {:slug} && day >= {:start}",
		"",
		20000,
		0,
		dbx.Params{"slug": slug, "start": startDay},
	); err == nil {
		uniq := make(map[string]struct{}, len(visitorRecs))
		for _, r := range visitorRecs {
			if vh := r.GetString("visitor_hash"); vh != "" {
				uniq[vh] = struct{}{}
			}
		}
		out.uv = len(uniq)
	}

	if count, err := s.app.CountRecords(
		schema.ColFeedback,
		dbx.HashExp{"tool_slug": slug, "status": "open"},
	); err == nil {
		out.openFeedback = int(count)
	}
	return out
}

func (s *OpsWebhookService) versionStatsMap(slug string) (viewsByVer map[int]int, openFeedbackByVer map[int]int) {
	viewsByVer = make(map[int]int)
	openFeedbackByVer = make(map[int]int)

	if dailyRecs, err := s.app.FindRecordsByFilter(
		schema.ColAnalyticsDaily,
		"tool_slug = {:slug} && event_name = 'view'",
		"",
		10000,
		0,
		dbx.Params{"slug": slug},
	); err == nil {
		for _, r := range dailyRecs {
			viewsByVer[r.GetInt("version")] += r.GetInt("count")
		}
	}

	if fbRecs, err := s.app.FindRecordsByFilter(
		schema.ColFeedback,
		"tool_slug = {:slug} && status = 'open'",
		"",
		5000,
		0,
		dbx.Params{"slug": slug},
	); err == nil {
		for _, r := range fbRecs {
			openFeedbackByVer[r.GetInt("version")]++
		}
	}
	return viewsByVer, openFeedbackByVer
}

// GetToolAnalytics aggregates daily trends, per-version stats, and event breakdown for a tool.
func (s *OpsWebhookService) GetToolAnalytics(slug string, days int) (*ToolAnalyticsResponse, error) {
	return s.GetToolAnalyticsWithOptions(slug, ToolAnalyticsQuery{Days: days})
}

// GetToolAnalyticsWithOptions aggregates daily trends, per-version stats, and optional grouped property breakdowns.
func (s *OpsWebhookService) GetToolAnalyticsWithOptions(slug string, q ToolAnalyticsQuery) (*ToolAnalyticsResponse, error) {
	_ = s.FlushAnalytics()

	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	days, dayList, startDay := dateRangeShanghai(q.Days)

	dailyMap := make(map[string]*DailyAnalyticsPoint, len(dayList))
	daily := make([]DailyAnalyticsPoint, len(dayList))
	for i, d := range dayList {
		daily[i] = DailyAnalyticsPoint{Day: d}
		dailyMap[d] = &daily[i]
	}

	dailyRecs, err := s.app.FindRecordsByFilter(
		schema.ColAnalyticsDaily,
		"tool_slug = {:slug} && day >= {:start}",
		"",
		10000,
		0,
		dbx.Params{"slug": normSlug, "start": startDay},
	)
	if err != nil {
		return nil, err
	}

	visitorRecs, err := s.app.FindRecordsByFilter(
		schema.ColAnalyticsVisitors,
		"tool_slug = {:slug} && day >= {:start}",
		"",
		50000,
		0,
		dbx.Params{"slug": normSlug, "start": startDay},
	)
	if err != nil {
		return nil, err
	}

	verRecords, err := s.app.FindRecordsByFilter(
		schema.ColVersions,
		"tool_slug = {:slug}",
		"-version",
		200,
		0,
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return nil, err
	}

	fbRecords, err := s.app.FindRecordsByFilter(
		schema.ColFeedback,
		"tool_slug = {:slug}",
		"",
		5000,
		0,
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return nil, err
	}

	var totals AnalyticsTotals
	eventCounts := make(map[string]int)
	verMap := make(map[int]*VersionAnalyticsSummary, len(verRecords))
	verOrder := make([]int, 0, len(verRecords))
	for _, vr := range verRecords {
		v := vr.GetInt("version")
		verMap[v] = &VersionAnalyticsSummary{Version: v}
		verOrder = append(verOrder, v)
	}
	ensureVer := func(v int) *VersionAnalyticsSummary {
		if vs, ok := verMap[v]; ok {
			return vs
		}
		vs := &VersionAnalyticsSummary{Version: v}
		verMap[v] = vs
		verOrder = append(verOrder, v)
		return vs
	}

	for _, r := range dailyRecs {
		day := r.GetString("day")
		ev := r.GetString("event_name")
		cnt := r.GetInt("count")
		ver := r.GetInt("version")

		vs := ensureVer(ver)
		pt := dailyMap[day]

		if ev == "view" {
			totals.Views += cnt
			if pt != nil {
				pt.Views += cnt
			}
			vs.Views += cnt
			continue
		}

		totals.Interactions += cnt
		if ev == "data_write" {
			totals.DataWrites += cnt
		} else {
			totals.CustomEvents += cnt
		}
		if pt != nil {
			pt.Interactions += cnt
		}
		vs.Interactions += cnt
		eventCounts[ev] += cnt
	}

	totalVisitors := make(map[string]struct{})
	dayVisitors := make(map[string]map[string]struct{})
	verVisitors := make(map[int]map[string]struct{})
	for _, r := range visitorRecs {
		vh := r.GetString("visitor_hash")
		if vh == "" {
			continue
		}
		day := r.GetString("day")
		ver := r.GetInt("version")
		totalVisitors[vh] = struct{}{}

		if dayVisitors[day] == nil {
			dayVisitors[day] = make(map[string]struct{})
		}
		dayVisitors[day][vh] = struct{}{}

		if verVisitors[ver] == nil {
			verVisitors[ver] = make(map[string]struct{})
		}
		verVisitors[ver][vh] = struct{}{}
	}
	totals.UV = len(totalVisitors)
	for i := range daily {
		if set, ok := dayVisitors[daily[i].Day]; ok {
			daily[i].UV = len(set)
		}
	}

	for _, r := range fbRecords {
		ver := r.GetInt("version")
		vs := ensureVer(ver)
		vs.FeedbackCount++
		if r.GetString("status") == "open" {
			vs.OpenFeedbackCount++
		}
	}

	sort.Slice(verOrder, func(i, j int) bool { return verOrder[i] > verOrder[j] })
	versions := make([]VersionAnalyticsSummary, 0, len(verOrder))
	for _, v := range verOrder {
		vs := verMap[v]
		if set, ok := verVisitors[v]; ok {
			vs.UV = len(set)
		}
		versions = append(versions, *vs)
	}

	events := make([]EventCountDTO, 0, len(eventCounts))
	for name, cnt := range eventCounts {
		events = append(events, EventCountDTO{EventName: name, Count: cnt})
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].Count != events[j].Count {
			return events[i].Count > events[j].Count
		}
		return events[i].EventName < events[j].EventName
	})

	eventFilter := strings.TrimSpace(q.Event)
	propFilter := "tool_slug = {:slug} && day >= {:start}"
	propParams := dbx.Params{"slug": normSlug, "start": startDay}
	if eventFilter != "" {
		propFilter += " && event_name = {:ev}"
		propParams["ev"] = eventFilter
	}
	propRecords, err := s.app.FindRecordsByFilter(
		schema.ColAnalyticsProps,
		propFilter,
		"",
		10000,
		0,
		propParams,
	)
	if err != nil {
		return nil, err
	}

	availableKeySet := make(map[string]struct{})
	parsedProps := make([]map[string]string, len(propRecords))
	for i, pr := range propRecords {
		var pm map[string]string
		_ = pr.UnmarshalJSONField("props", &pm)
		parsedProps[i] = pm
		for k := range pm {
			if k == "_overflow" {
				continue
			}
			availableKeySet[k] = struct{}{}
		}
	}
	availablePropKeys := make([]string, 0, len(availableKeySet))
	for k := range availableKeySet {
		availablePropKeys = append(availablePropKeys, k)
	}
	sort.Strings(availablePropKeys)

	groupBy := make([]string, 0, len(q.GroupBy))
	seenGroup := make(map[string]struct{})
	for _, rawKey := range q.GroupBy {
		k := strings.TrimSpace(rawKey)
		if k == "" {
			continue
		}
		if _, dup := seenGroup[k]; dup {
			continue
		}
		seenGroup[k] = struct{}{}
		groupBy = append(groupBy, k)
	}

	var breakdown []EventBreakdownDTO
	if len(groupBy) > 0 {
		limit := q.Limit
		if limit <= 0 {
			limit = 50
		} else if limit > 200 {
			limit = 200
		}
		type aggBucket struct {
			eventName string
			dims      map[string]string
			dimTuple  string
			count     int
		}
		buckets := make(map[string]*aggBucket)
		for i, pr := range propRecords {
			evName := pr.GetString("event_name")
			pm := parsedProps[i]
			dims := make(map[string]string, len(groupBy))
			tupleParts := make([]string, len(groupBy)+1)
			tupleParts[0] = evName
			for idx, dimKey := range groupBy {
				val := pm[dimKey]
				if val == "" {
					val = "(none)"
				}
				dims[dimKey] = val
				tupleParts[idx+1] = val
			}
			bKey := strings.Join(tupleParts, "\x00")
			b := buckets[bKey]
			if b == nil {
				b = &aggBucket{
					eventName: evName,
					dims:      dims,
					dimTuple:  bKey,
				}
				buckets[bKey] = b
			}
			b.count += pr.GetInt("count")
		}
		ordered := make([]*aggBucket, 0, len(buckets))
		for _, b := range buckets {
			ordered = append(ordered, b)
		}
		sort.Slice(ordered, func(i, j int) bool {
			if ordered[i].count != ordered[j].count {
				return ordered[i].count > ordered[j].count
			}
			if ordered[i].eventName != ordered[j].eventName {
				return ordered[i].eventName < ordered[j].eventName
			}
			return ordered[i].dimTuple < ordered[j].dimTuple
		})
		if len(ordered) > limit {
			ordered = ordered[:limit]
		}
		breakdown = make([]EventBreakdownDTO, 0, len(ordered))
		for _, b := range ordered {
			breakdown = append(breakdown, EventBreakdownDTO{
				EventName:  b.eventName,
				Dimensions: b.dims,
				Count:      b.count,
			})
		}
	}

	return &ToolAnalyticsResponse{
		Slug:              normSlug,
		Days:              days,
		Event:             eventFilter,
		GroupBy:           groupBy,
		AvailablePropKeys: availablePropKeys,
		Totals:            totals,
		Daily:             daily,
		Versions:          versions,
		Events:            events,
		Breakdown:         breakdown,
	}, nil
}

// GetConsoleOverview aggregates creator console metrics across all manageable tools.
func (s *OpsWebhookService) GetConsoleOverview(actor *auth.Actor, days int) (*ConsoleOverviewResponse, error) {
	return s.GetConsoleOverviewWithWorkspace(actor, days, "")
}

// GetConsoleOverviewWithWorkspace aggregates creator console metrics across all manageable tools,
// optionally scoped to a specific workspace ID or slug (including team workspaces where actor is a manager/developer).
func (s *OpsWebhookService) GetConsoleOverviewWithWorkspace(actor *auth.Actor, days int, workspaceRef string) (*ConsoleOverviewResponse, error) {
	if actor == nil {
		return nil, fmt.Errorf("%w: authentication required", ErrForbidden)
	}
	_ = s.FlushAnalytics()
	_, _ = s.svc.EnsureUserProfile(actor, "")
	quota, _ := s.svc.ResolveUserQuota(actor)
	days, _, startDay := dateRangeShanghai(days)

	wsRef := strings.TrimSpace(workspaceRef)
	if tokenWS := strings.TrimSpace(actor.WorkspaceID); tokenWS != "" {
		if wsRef != "" {
			wsRec, wsErr := s.svc.FindWorkspaceRecord(wsRef)
			if wsErr != nil {
				return nil, wsErr
			}
			if !actor.AllowsWorkspace(wsRec.Id) {
				return nil, ErrForbidden
			}
			wsRef = wsRec.Id
		} else {
			wsRef = tokenWS
		}
	}

	var (
		records []*core.Record
		err     error
	)
	if wsRef != "" {
		wsRec, wsErr := s.svc.FindWorkspaceRecord(wsRef)
		if wsErr != nil {
			return nil, wsErr
		}
		if !s.svc.CanViewWorkspace(actor, wsRec.Id) {
			return nil, ErrForbidden
		}
		if wsQuota, qErr := s.svc.ResolveWorkspaceQuota(wsRec.Id, actor); qErr == nil {
			quota = wsQuota
		}
		records, err = s.app.FindRecordsByFilter(schema.ColTools, "workspace_id = {:ws}", "-updated", 200, 0, dbx.Params{"ws": wsRec.Id})
	} else if actor.IsAdmin {
		records, err = s.app.FindRecordsByFilter(schema.ColTools, "", "-updated", 200, 0)
	} else {
		wsIDs := s.svc.listMemberWorkspaceIDs(actor.ID)
		if len(wsIDs) > 0 {
			params := dbx.Params{}
			parts := make([]string, 0, len(wsIDs))
			for i, wid := range wsIDs {
				key := fmt.Sprintf("ws%d", i)
				parts = append(parts, "workspace_id = {:"+key+"}")
				params[key] = wid
			}
			records, err = s.app.FindRecordsByFilter(schema.ColTools, strings.Join(parts, " || "), "-updated", 200, 0, params)
		} else {
			records = nil
		}
	}
	if err != nil {
		return nil, err
	}

	tools := make([]ToolDTO, 0, len(records))
	toolNames := make(map[string]string, len(records))
	var totals OverviewTotals
	uniqVisitors := make(map[string]struct{})

	for _, rec := range records {
		if actor.IsScopedToken() && !actor.AllowsSlug(rec.GetString("slug")) {
			continue
		}
		if strings.TrimSpace(actor.WorkspaceID) != "" && !actor.AllowsWorkspace(rec.GetString("workspace_id")) {
			continue
		}
		if !s.svc.CanManageTool(actor, rec) {
			continue
		}
		dto := s.svc.recordToToolDTO(rec, true, actor.IsAdmin)
		slug := dto.Slug
		toolNames[slug] = dto.Name

		if days != 7 {
			summary := s.toolSummary(slug, days)
			dto.Views7d = summary.views
			dto.UV7d = summary.uv
			dto.Interactions7d = summary.interactions
			dto.OpenFeedbackCount = summary.openFeedback
		}

		totals.ToolCount++
		if dto.Visibility == "private" {
			totals.PrivateCount++
		} else {
			totals.PublicCount++
		}
		if dto.HasPasscode {
			totals.PasscodeCount++
		}
		totals.Views += dto.Views7d
		totals.Interactions += dto.Interactions7d
		totals.OpenFeedback += dto.OpenFeedbackCount

		if visitorRecs, vErr := s.app.FindRecordsByFilter(
			schema.ColAnalyticsVisitors,
			"tool_slug = {:slug} && day >= {:start}",
			"",
			20000,
			0,
			dbx.Params{"slug": slug, "start": startDay},
		); vErr == nil {
			for _, vr := range visitorRecs {
				if vh := vr.GetString("visitor_hash"); vh != "" {
					uniqVisitors[vh] = struct{}{}
				}
			}
		}

		tools = append(tools, dto)
	}
	totals.UV = len(uniqVisitors)

	recentFeedback := []FeedbackDTO{}
	if len(toolNames) > 0 {
		fbRecs, fbErr := s.app.FindRecordsByFilter(schema.ColFeedback, "", "-created", 100, 0)
		if fbErr == nil {
			for _, r := range fbRecs {
				slug := r.GetString("tool_slug")
				name, ok := toolNames[slug]
				if !ok {
					continue
				}
				item := recordToFeedbackDTO(r)
				item.ToolName = name
				recentFeedback = append(recentFeedback, item)
				if len(recentFeedback) >= 20 {
					break
				}
			}
		}
	}

	return &ConsoleOverviewResponse{
		Days:           days,
		Totals:         totals,
		Quota:          quota,
		Tools:          tools,
		RecentFeedback: recentFeedback,
	}, nil
}
