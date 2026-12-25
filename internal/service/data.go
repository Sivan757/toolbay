package service

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	MaxRowsPerTool = 2000
	MaxKVPerTool   = 200
)

var safeIdentifierRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

// KVEntry represents a key-value entry scoped to a tool.
type KVEntry struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Value     any    `json:"value"`
	UpdatedBy string `json:"updated_by"`
	Updated   string `json:"updated"`
}

// TableSummary describes a virtual table and its row count.
type TableSummary struct {
	Name     string `json:"name"`
	RowCount int    `json:"row_count"`
}

// RowDTO represents one structured row in a tool's online table.
type RowDTO struct {
	ID        string         `json:"id"`
	TableName string         `json:"table_name"`
	Data      map[string]any `json:"data"`
	CreatedBy string         `json:"created_by"`
	Created   string         `json:"created"`
	Updated   string         `json:"updated"`
}

// DataSummary bundles table summaries and KV entries for the Studio Data Hub.
type DataSummary struct {
	Tables []TableSummary `json:"tables"`
	KV     []KVEntry      `json:"kv"`
}

// RowQueryOptions specifies filtering, search, sorting, and pagination for QueryRows.
type RowQueryOptions struct {
	Where  map[string]string
	Query  string
	Sort   string
	Limit  int
	Offset int
}

// UpdateRowOptions specifies patch/replace data and optimistic concurrency / preconditions.
type UpdateRowOptions struct {
	Patch           map[string]any
	Replace         bool
	ExpectedUpdated string
	Expect          map[string]any
}

func validateName(raw, kind string) (string, error) {
	s := strings.TrimSpace(raw)
	if !safeIdentifierRegex.MatchString(s) {
		return "", fmt.Errorf("%w: invalid %s name: must be 1-80 chars of letters, digits, _ or -", ErrValidation, kind)
	}
	return s, nil
}

// GetDataSummary returns all tables and KV entries for a tool.
func (s *RuntimeDataService) GetDataSummary(slug string) (*DataSummary, error) {
	tables, err := s.ListTables(slug)
	if err != nil {
		return nil, err
	}
	kv, err := s.ListKV(slug)
	if err != nil {
		return nil, err
	}
	return &DataSummary{Tables: tables, KV: kv}, nil
}

// ListKV returns all KV pairs for a tool.
func (s *RuntimeDataService) ListKV(slug string) ([]KVEntry, error) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	records, err := s.app.FindRecordsByFilter(schema.ColKV, "tool_slug = {:slug}", "key", 500, 0, dbx.Params{"slug": norm})
	if err != nil {
		return nil, err
	}
	out := make([]KVEntry, 0, len(records))
	for _, r := range records {
		var val any
		_ = r.UnmarshalJSONField("value", &val)
		out = append(out, KVEntry{
			ID:        r.Id,
			Key:       r.GetString("key"),
			Value:     val,
			UpdatedBy: r.GetString("updated_by"),
			Updated:   r.GetDateTime("updated").String(),
		})
	}
	return out, nil
}

// GetKV reads one key from a tool's KV store.
func (s *RuntimeDataService) GetKV(slug, key string) (*KVEntry, error) {
	k, err := validateName(key, "key")
	if err != nil {
		return nil, err
	}
	norm := strings.ToLower(strings.TrimSpace(slug))
	rec := &core.Record{}
	if err := s.app.RecordQuery(schema.ColKV).AndWhere(dbx.HashExp{"tool_slug": norm, "key": k}).Limit(1).One(rec); err != nil {
		return nil, err
	}
	var val any
	_ = rec.UnmarshalJSONField("value", &val)
	return &KVEntry{
		ID:        rec.Id,
		Key:       rec.GetString("key"),
		Value:     val,
		UpdatedBy: rec.GetString("updated_by"),
		Updated:   rec.GetDateTime("updated").String(),
	}, nil
}

// SetKV upserts one key in a tool's KV store.
func (s *RuntimeDataService) SetKV(slug, key string, value any, actor string) (*KVEntry, error) {
	k, err := validateName(key, "key")
	if err != nil {
		return nil, err
	}
	norm := strings.ToLower(strings.TrimSpace(slug))
	rec := &core.Record{}
	err = s.app.RecordQuery(schema.ColKV).AndWhere(dbx.HashExp{"tool_slug": norm, "key": k}).Limit(1).One(rec)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		kvCount, countErr := s.app.CountRecords(schema.ColKV, dbx.HashExp{"tool_slug": norm})
		if countErr != nil {
			return nil, countErr
		}
		if kvCount >= MaxKVPerTool {
			return nil, fmt.Errorf("%w: 该工具的键值配置已达到上限（最多 %d 个）", ErrValidation, MaxKVPerTool)
		}
		col, colErr := s.app.FindCollectionByNameOrId(schema.ColKV)
		if colErr != nil {
			return nil, colErr
		}
		rec = core.NewRecord(col)
		if toolRec, tErr := s.svc.FindToolRecordCached(norm); tErr == nil && toolRec != nil {
			rec.Set("tool_id", toolRec.Id)
		}
		rec.Set("tool_slug", norm)
		rec.Set("key", k)
	}
	rec.Set("value", value)
	if actor != "" {
		rec.Set("updated_by", actor)
	}
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	entry := &KVEntry{
		ID:        rec.Id,
		Key:       rec.GetString("key"),
		Value:     value,
		UpdatedBy: rec.GetString("updated_by"),
		Updated:   rec.GetDateTime("updated").String(),
	}
	s.svc.PublishDomainEventBySlug(norm, "kv.updated", map[string]any{
		"key":   k,
		"entry": entry,
	})
	return entry, nil
}

// DeleteKV deletes a KV entry.
func (s *RuntimeDataService) DeleteKV(slug, key string) error {
	k, err := validateName(key, "key")
	if err != nil {
		return err
	}
	norm := strings.ToLower(strings.TrimSpace(slug))
	rec := &core.Record{}
	if err := s.app.RecordQuery(schema.ColKV).AndWhere(dbx.HashExp{"tool_slug": norm, "key": k}).Limit(1).One(rec); err != nil {
		return err
	}
	return s.app.Delete(rec)
}

// ListTables aggregates distinct table names and counts for a tool.
func (s *RuntimeDataService) ListTables(slug string) ([]TableSummary, error) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	var rows []struct {
		TableName string `db:"table_name"`
		Cnt       int    `db:"cnt"`
	}
	if err := s.app.DB().NewQuery(
		"SELECT table_name, COUNT(*) AS cnt FROM " + schema.ColRows + " WHERE tool_slug = {:slug} GROUP BY table_name ORDER BY table_name ASC",
	).Bind(dbx.Params{"slug": norm}).All(&rows); err != nil {
		return nil, err
	}
	out := make([]TableSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, TableSummary{Name: r.TableName, RowCount: r.Cnt})
	}
	return out, nil
}

// ListRows returns rows in a tool's virtual table ordered newest first.
func (s *RuntimeDataService) ListRows(slug, tableName string, limit int) ([]RowDTO, error) {
	tbl, err := validateName(tableName, "table")
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	norm := strings.ToLower(strings.TrimSpace(slug))
	records, err := s.app.FindRecordsByFilter(
		schema.ColRows,
		"tool_slug = {:slug} && table_name = {:tbl}",
		"-created",
		limit,
		0,
		dbx.Params{"slug": norm, "tbl": tbl},
	)
	if err != nil {
		return nil, err
	}
	out := make([]RowDTO, 0, len(records))
	for _, r := range records {
		out = append(out, recordToRowDTO(r))
	}
	return out, nil
}

// QueryRows filters, searches, sorts, and paginates rows in a tool's virtual table.
// Filtering, sorting, and pagination are pushed down to SQLite via parameterized json_extract queries
// so memory usage stays O(limit) even on tables with 50,000+ rows.
func (s *RuntimeDataService) QueryRows(slug, tableName string, opts RowQueryOptions) ([]RowDTO, int, error) {
	tbl, err := validateName(tableName, "table")
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrValidation, err)
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 500 {
		limit = 500
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}

	norm := strings.ToLower(strings.TrimSpace(slug))
	return s.queryRowsSQL(norm, tbl, opts, limit, offset)
}

func (s *RuntimeDataService) lockSlug(norm string) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(norm))
	s.rowOpLocks[h.Sum32()%rowLockStripes].Lock()
}

func (s *RuntimeDataService) unlockSlug(norm string) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(norm))
	s.rowOpLocks[h.Sum32()%rowLockStripes].Unlock()
}

// getOrLoadRowCount returns the cached row count for norm, querying SQLite once on cache miss.
// Caller must hold the striped slug lock for norm.
func (s *RuntimeDataService) getOrLoadRowCount(norm string) (int, error) {
	s.rowCountsMu.Lock()
	if s.rowCounts != nil {
		if cnt, ok := s.rowCounts[norm]; ok {
			s.rowCountsMu.Unlock()
			return cnt, nil
		}
	}
	s.rowCountsMu.Unlock()

	cnt, err := s.app.CountRecords(schema.ColRows, dbx.HashExp{"tool_slug": norm})
	if err != nil {
		return 0, err
	}
	intCnt := int(cnt)
	s.rowCountsMu.Lock()
	if s.rowCounts == nil {
		s.rowCounts = make(map[string]int)
	}
	s.rowCounts[norm] = intCnt
	s.rowCountsMu.Unlock()
	return intCnt, nil
}

// adjustRowCount updates the cached row count for norm if already populated.
func (s *RuntimeDataService) adjustRowCount(norm string, delta int) {
	s.rowCountsMu.Lock()
	if s.rowCounts != nil {
		if cnt, ok := s.rowCounts[norm]; ok {
			next := cnt + delta
			if next < 0 {
				next = 0
			}
			s.rowCounts[norm] = next
		}
	}
	s.rowCountsMu.Unlock()
}

// InvalidateRowCount removes the cached row count for slug so the next AddRow refreshes from SQLite.
func (s *RuntimeDataService) InvalidateRowCount(slug string) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	s.rowCountsMu.Lock()
	if s.rowCounts != nil {
		delete(s.rowCounts, norm)
	}
	s.rowCountsMu.Unlock()
}

// AddRow inserts a new row into a tool's virtual table.
func (s *RuntimeDataService) AddRow(slug, tableName string, data map[string]any, actor string) (*RowDTO, error) {
	tbl, err := validateName(tableName, "table")
	if err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]any{}
	}
	norm := strings.ToLower(strings.TrimSpace(slug))

	s.lockSlug(norm)
	rowCount, err := s.getOrLoadRowCount(norm)
	if err != nil {
		s.unlockSlug(norm)
		return nil, err
	}
	if rowCount >= MaxRowsPerTool {
		s.unlockSlug(norm)
		return nil, fmt.Errorf("%w: 该工具的数据行已达到上限（最多 %d 行）", ErrValidation, MaxRowsPerTool)
	}
	col, err := s.app.FindCollectionByNameOrId(schema.ColRows)
	if err != nil {
		s.unlockSlug(norm)
		return nil, err
	}
	rec := core.NewRecord(col)
	if toolRec, tErr := s.svc.FindToolRecordCached(norm); tErr == nil && toolRec != nil {
		rec.Set("tool_id", toolRec.Id)
	}
	rec.Set("tool_slug", norm)
	rec.Set("table_name", tbl)
	rec.Set("data", data)
	if actor != "" {
		rec.Set("created_by", actor)
	}
	if err := s.app.Save(rec); err != nil {
		s.unlockSlug(norm)
		return nil, err
	}
	s.adjustRowCount(norm, 1)
	dto := recordToRowDTO(rec)
	s.unlockSlug(norm)

	s.svc.PublishDomainEventBySlug(norm, "row.created", map[string]any{
		"table": tbl,
		"row":   dto,
	})
	return &dto, nil
}

// UpdateRow merges or replaces a row's data map.
func (s *RuntimeDataService) UpdateRow(slug, tableName, rowID string, patch map[string]any, replace bool) (*RowDTO, error) {
	return s.UpdateRowWithOptions(slug, tableName, rowID, UpdateRowOptions{
		Patch:   patch,
		Replace: replace,
	})
}

// UpdateRowWithOptions atomically checks optimistic concurrency / preconditions and updates a row.
func (s *RuntimeDataService) UpdateRowWithOptions(slug, tableName, rowID string, opts UpdateRowOptions) (*RowDTO, error) {
	tbl, err := validateName(tableName, "table")
	if err != nil {
		return nil, err
	}
	norm := strings.ToLower(strings.TrimSpace(slug))

	s.lockSlug(norm)
	rec := &core.Record{}
	err = s.app.RecordQuery(schema.ColRows).AndWhere(dbx.HashExp{"id": rowID, "tool_slug": norm, "table_name": tbl}).Limit(1).One(rec)
	if err != nil {
		s.unlockSlug(norm)
		return nil, err
	}

	if expUpdated := strings.TrimSpace(opts.ExpectedUpdated); expUpdated != "" {
		curUpdated := rec.GetDateTime("updated").String()
		if curUpdated != expUpdated {
			s.unlockSlug(norm)
			return nil, fmt.Errorf("%w: row was modified (expected updated %q, got %q)", ErrConflict, expUpdated, curUpdated)
		}
	}

	curData := make(map[string]any)
	_ = rec.UnmarshalJSONField("data", &curData)
	if curData == nil {
		curData = make(map[string]any)
	}
	if len(opts.Expect) > 0 {
		if err := verifyRowExpectations(curData, opts.Expect); err != nil {
			s.unlockSlug(norm)
			return nil, err
		}
	}

	next := make(map[string]any)
	if !opts.Replace {
		for k, v := range curData {
			next[k] = v
		}
	}
	for k, v := range opts.Patch {
		next[k] = v
	}
	rec.Set("data", next)
	if err := s.app.Save(rec); err != nil {
		s.unlockSlug(norm)
		return nil, err
	}
	dto := recordToRowDTO(rec)
	s.unlockSlug(norm)

	s.svc.PublishDomainEventBySlug(norm, "row.updated", map[string]any{
		"table": tbl,
		"row":   dto,
	})
	return &dto, nil
}

// DeleteRow deletes one row from a tool's virtual table.
func (s *RuntimeDataService) DeleteRow(slug, tableName, rowID string) error {
	return s.DeleteRowWithOptions(slug, tableName, rowID, "", nil)
}

// DeleteRowWithOptions atomically checks optional concurrency/preconditions and deletes a row.
func (s *RuntimeDataService) DeleteRowWithOptions(slug, tableName, rowID, expectedUpdated string, expect map[string]any) error {
	tbl, err := validateName(tableName, "table")
	if err != nil {
		return err
	}
	norm := strings.ToLower(strings.TrimSpace(slug))

	s.lockSlug(norm)
	rec := &core.Record{}
	err = s.app.RecordQuery(schema.ColRows).AndWhere(dbx.HashExp{"id": rowID, "tool_slug": norm, "table_name": tbl}).Limit(1).One(rec)
	if err != nil {
		s.unlockSlug(norm)
		return err
	}
	if expUpdated := strings.TrimSpace(expectedUpdated); expUpdated != "" {
		curUpdated := rec.GetDateTime("updated").String()
		if curUpdated != expUpdated {
			s.unlockSlug(norm)
			return fmt.Errorf("%w: row was modified (expected updated %q, got %q)", ErrConflict, expUpdated, curUpdated)
		}
	}
	if len(expect) > 0 {
		curData := make(map[string]any)
		_ = rec.UnmarshalJSONField("data", &curData)
		if err := verifyRowExpectations(curData, expect); err != nil {
			s.unlockSlug(norm)
			return err
		}
	}
	if err := s.app.Delete(rec); err != nil {
		s.unlockSlug(norm)
		return err
	}
	s.adjustRowCount(norm, -1)
	s.unlockSlug(norm)

	s.svc.PublishDomainEventBySlug(norm, "row.deleted", map[string]any{
		"table": tbl,
		"id":    rowID,
	})
	return nil
}

// ClearTable removes all rows from a tool's virtual table.
func (s *RuntimeDataService) ClearTable(slug, tableName string) (int, error) {
	tbl, err := validateName(tableName, "table")
	if err != nil {
		return 0, err
	}
	norm := strings.ToLower(strings.TrimSpace(slug))
	s.lockSlug(norm)
	defer s.unlockSlug(norm)
	records, err := s.app.FindRecordsByFilter(
		schema.ColRows,
		"tool_slug = {:slug} && table_name = {:tbl}",
		"",
		10000,
		0,
		dbx.Params{"slug": norm, "tbl": tbl},
	)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, r := range records {
		if err := s.app.Delete(r); err == nil {
			deleted++
		}
	}
	s.InvalidateRowCount(norm)
	return deleted, nil
}

// ExportTableCSV serializes a tool's table to UTF-8 CSV (with BOM for Excel compatibility).
func (s *RuntimeDataService) ExportTableCSV(slug, tableName string) ([]byte, error) {
	rows, err := s.ListRows(slug, tableName, 1000)
	if err != nil {
		return nil, err
	}

	colSet := make(map[string]struct{})
	for _, r := range rows {
		for k := range r.Data {
			colSet[k] = struct{}{}
		}
	}
	cols := make([]string, 0, len(colSet))
	for k := range colSet {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	var buf bytes.Buffer
	// UTF-8 BOM so Chinese headers/cells open cleanly in Excel.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)

	header := append([]string{"id", "created", "updated"}, cols...)
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, r := range rows {
		line := make([]string, 0, len(header))
		line = append(line, r.ID, r.Created, r.Updated)
		for _, c := range cols {
			line = append(line, formatCell(r.Data[c]))
		}
		if err := w.Write(line); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportTableJSON serializes a tool's table to pretty JSON.
func (s *RuntimeDataService) ExportTableJSON(slug, tableName string) ([]byte, error) {
	rows, err := s.ListRows(slug, tableName, 1000)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(rows, "", "  ")
}

func formatCell(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64, int, int64, bool:
		return fmt.Sprint(t)
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

func recordToRowDTO(r *core.Record) RowDTO {
	data := make(map[string]any)
	_ = r.UnmarshalJSONField("data", &data)
	if data == nil {
		data = make(map[string]any)
	}
	return RowDTO{
		ID:        r.Id,
		TableName: r.GetString("table_name"),
		Data:      data,
		CreatedBy: r.GetString("created_by"),
		Created:   r.GetDateTime("created").String(),
		Updated:   r.GetDateTime("updated").String(),
	}
}

func matchRowWhere(data map[string]any, where map[string]string) bool {
	for k, want := range where {
		val, ok := data[k]
		if !ok {
			return false
		}
		if !matchScalarString(val, want) {
			return false
		}
	}
	return true
}

func matchScalarString(val any, want string) bool {
	if val == nil {
		return want == "null"
	}
	switch t := val.(type) {
	case string:
		return t == want
	case bool:
		return strconv.FormatBool(t) == strings.ToLower(want)
	case float64:
		if f, err := strconv.ParseFloat(want, 64); err == nil && t == f {
			return true
		}
		return strconv.FormatFloat(t, 'f', -1, 64) == want
	case int:
		if i, err := strconv.Atoi(want); err == nil && t == i {
			return true
		}
		return strconv.Itoa(t) == want
	case int64:
		if i, err := strconv.ParseInt(want, 10, 64); err == nil && t == i {
			return true
		}
		return strconv.FormatInt(t, 10) == want
	default:
		return fmt.Sprint(t) == want
	}
}

func matchRowQuery(row RowDTO, needleLower string) bool {
	if strings.Contains(strings.ToLower(row.ID), needleLower) {
		return true
	}
	return matchValueSubstring(row.Data, needleLower)
}

func matchValueSubstring(v any, needleLower string) bool {
	if v == nil {
		return false
	}
	switch t := v.(type) {
	case string:
		return strings.Contains(strings.ToLower(t), needleLower)
	case float64:
		return strings.Contains(strings.ToLower(strconv.FormatFloat(t, 'f', -1, 64)), needleLower)
	case int, int64, bool:
		return strings.Contains(strings.ToLower(fmt.Sprint(t)), needleLower)
	case map[string]any:
		for _, item := range t {
			if matchValueSubstring(item, needleLower) {
				return true
			}
		}
	case []any:
		for _, item := range t {
			if matchValueSubstring(item, needleLower) {
				return true
			}
		}
	}
	return false
}

func verifyRowExpectations(curData map[string]any, expect map[string]any) error {
	for k, expVal := range expect {
		curVal, ok := curData[k]
		if !valuesEqual(curVal, ok, expVal) {
			return fmt.Errorf("%w: precondition failed for field %q", ErrConflict, k)
		}
	}
	return nil
}

func valuesEqual(curVal any, curExists bool, expVal any) bool {
	if expVal == nil {
		return !curExists || curVal == nil
	}
	if !curExists || curVal == nil {
		return false
	}
	if a, okA := toFloat64(curVal); okA {
		if b, okB := toFloat64(expVal); okB {
			return a == b
		}
	}
	return reflect.DeepEqual(curVal, expVal)
}

func toFloat64(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case int32:
		return float64(t), true
	case uint:
		return float64(t), true
	case uint64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}
