package service

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

const maxCustomEventsPerSlugDay = 50

var (
	shanghaiTZ     = time.FixedZone("CST", 8*3600)
	eventNameRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,47}$`)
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

// ToolAnalyticsResponse is returned by GET /api/toolbay/tools/{slug}/analytics.
type ToolAnalyticsResponse struct {
	Slug     string                    `json:"slug"`
	Days     int                       `json:"days"`
	Totals   AnalyticsTotals           `json:"totals"`
	Daily    []DailyAnalyticsPoint     `json:"daily"`
	Versions []VersionAnalyticsSummary `json:"versions"`
	Events   []EventCountDTO           `json:"events"`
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
		return errors.New("事件名称格式无效（仅支持 1-48 位字母、数字及 _.:-）")
	}
	if strings.EqualFold(trimmed, "view") {
		return errors.New("事件名称不能使用保留字 view")
	}
	return nil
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

type analyticsBuffer struct {
	counters     map[analyticsCounterKey]int
	visitors     map[analyticsVisitorKey]struct{}
	customEvents map[analyticsSlugDayKey]map[string]struct{}
}

func newAnalyticsBuffer() *analyticsBuffer {
	return &analyticsBuffer{
		counters:     make(map[analyticsCounterKey]int),
		visitors:     make(map[analyticsVisitorKey]struct{}),
		customEvents: make(map[analyticsSlugDayKey]map[string]struct{}),
	}
}

func (s *Service) ensureAnalyticsBufferLocked() {
	if s.analyticsBuf == nil {
		s.analyticsBuf = newAnalyticsBuffer()
	}
}

// PendingAnalyticsCount returns the number of aggregated counter and visitor entries waiting to be flushed.
func (s *Service) PendingAnalyticsCount() int {
	s.analyticsBufMu.Lock()
	defer s.analyticsBufMu.Unlock()
	if s.analyticsBuf == nil {
		return 0
	}
	return len(s.analyticsBuf.counters) + len(s.analyticsBuf.visitors)
}

// RecordPageViewAsync buffers a page view and unique visitor in memory for batched persistence.
func (s *Service) RecordPageViewAsync(slug string, version int, visitorHash string) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	if norm == "" {
		return
	}
	day := TodayShanghai()

	s.analyticsBufMu.Lock()
	defer s.analyticsBufMu.Unlock()
	s.ensureAnalyticsBufferLocked()

	s.analyticsBuf.counters[analyticsCounterKey{
		slug:      norm,
		version:   version,
		day:       day,
		eventName: "view",
	}]++
	if visitorHash != "" {
		s.analyticsBuf.visitors[analyticsVisitorKey{
			slug:        norm,
			version:     version,
			day:         day,
			visitorHash: visitorHash,
		}] = struct{}{}
	}
}

// RecordEventAsync buffers an interaction event (e.g. data_write or custom event) in memory for batched persistence.
func (s *Service) RecordEventAsync(slug string, version int, eventName string) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	ev := strings.TrimSpace(eventName)
	if norm == "" || ValidateEventName(ev) != nil {
		return
	}
	day := TodayShanghai()

	s.analyticsBufMu.Lock()
	defer s.analyticsBufMu.Unlock()
	s.ensureAnalyticsBufferLocked()

	if ev != "data_write" {
		sdKey := analyticsSlugDayKey{slug: norm, day: day}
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
}

// FlushAnalytics atomically swaps the pending in-memory analytics buffer and writes aggregated deltas to SQLite.
func (s *Service) FlushAnalytics() error {
	if s.app == nil || !s.app.IsBootstrapped() {
		return nil
	}

	s.analyticsBufMu.Lock()
	if s.analyticsBuf == nil || (len(s.analyticsBuf.counters) == 0 && len(s.analyticsBuf.visitors) == 0) {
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

		existingCustomBySlugDay := make(map[analyticsSlugDayKey]map[string]struct{})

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
			rec.Set("tool_slug", vk.slug)
			rec.Set("version", vk.version)
			rec.Set("day", vk.day)
			rec.Set("visitor_hash", vk.visitorHash)
			if err := txApp.Save(rec); err != nil {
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

func (s *Service) toolSummary(slug string, days int) toolWindowSummary {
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

func (s *Service) versionStatsMap(slug string) (viewsByVer map[int]int, openFeedbackByVer map[int]int) {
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
func (s *Service) GetToolAnalytics(slug string, days int) (*ToolAnalyticsResponse, error) {
	_ = s.FlushAnalytics()

	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	days, dayList, startDay := dateRangeShanghai(days)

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

	return &ToolAnalyticsResponse{
		Slug:     normSlug,
		Days:     days,
		Totals:   totals,
		Daily:    daily,
		Versions: versions,
		Events:   events,
	}, nil
}

// GetConsoleOverview aggregates creator console metrics across all manageable tools.
func (s *Service) GetConsoleOverview(actor *auth.Actor, days int) (*ConsoleOverviewResponse, error) {
	if actor == nil {
		return nil, fmt.Errorf("%w: authentication required", ErrForbidden)
	}
	_ = s.FlushAnalytics()
	_, _ = s.EnsureUserProfile(actor, "")
	quota, _ := s.ResolveUserQuota(actor)
	days, _, startDay := dateRangeShanghai(days)

	var (
		records []*core.Record
		err     error
	)
	if actor.IsAdmin {
		records, err = s.app.FindRecordsByFilter(schema.ColTools, "", "-updated", 200, 0)
	} else {
		records, err = s.app.FindRecordsByFilter(schema.ColTools, "owner_id = {:uid}", "-updated", 200, 0, dbx.Params{"uid": actor.ID})
	}
	if err != nil {
		return nil, err
	}

	tools := make([]ToolDTO, 0, len(records))
	toolNames := make(map[string]string, len(records))
	var totals OverviewTotals
	uniqVisitors := make(map[string]struct{})

	for _, rec := range records {
		dto := s.recordToToolDTO(rec, true, actor.IsAdmin)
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
