package service

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/Sivan757/toolbay/internal/schema"
)

// safeJSONFieldPathRegex restricts JSON field paths to ASCII identifiers separated by dots (max 8 segments).
// Because every segment is strictly [A-Za-z_][A-Za-z0-9_]*, interpolating '$.<path>' into SQLite json_extract
// is guaranteed injection-free while still allowing SQLite expression indexes to match the literal path.
var safeJSONFieldPathRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}(\.[A-Za-z_][A-Za-z0-9_]{0,63}){0,7}$`)

type compiledRowQuery struct {
	whereSQL string
	orderSQL string
	params   dbx.Params
}

// validateJSONFieldPath verifies that a user-supplied JSON field path is safe for SQLite json_extract.
func validateJSONFieldPath(field string) (string, error) {
	clean := strings.TrimSpace(field)
	if !safeJSONFieldPathRegex.MatchString(clean) {
		return "", fmt.Errorf("%w: invalid field path %q", ErrValidation, field)
	}
	return "$." + clean, nil
}

// compileRowSort translates sort expressions (-created, created, -updated, updated, or [-]data.<field>) to safe SQL.
func compileRowSort(rawSort string) (string, error) {
	sortExpr := strings.TrimSpace(rawSort)
	if sortExpr == "" {
		return "created DESC, id DESC", nil
	}
	switch sortExpr {
	case "-created":
		return "created DESC, id DESC", nil
	case "created", "+created":
		return "created ASC, id ASC", nil
	case "-updated":
		return "updated DESC, id DESC", nil
	case "updated", "+updated":
		return "updated ASC, id ASC", nil
	}
	dir := "ASC"
	fieldExpr := sortExpr
	if strings.HasPrefix(fieldExpr, "-") {
		dir = "DESC"
		fieldExpr = strings.TrimPrefix(fieldExpr, "-")
	} else if strings.HasPrefix(fieldExpr, "+") {
		fieldExpr = strings.TrimPrefix(fieldExpr, "+")
	}
	if strings.HasPrefix(fieldExpr, "data.") {
		jsonPath, err := validateJSONFieldPath(strings.TrimPrefix(fieldExpr, "data."))
		if err != nil {
			return "", fmt.Errorf("%w: invalid sort %q", ErrValidation, rawSort)
		}
		return fmt.Sprintf("json_extract(data, '%s') %s, id %s", jsonPath, dir, dir), nil
	}
	return "", fmt.Errorf("%w: invalid sort %q (supported: -created, created, -updated, updated, [-]data.<field>)", ErrValidation, rawSort)
}

// compileRowQuery compiles RowQueryOptions into parameterized SQLite WHERE and ORDER BY clauses
// using json_extract(data, '$.field') pushdown so filtering, sorting, and pagination run inside SQLite.
func compileRowQuery(slug, tableName string, opts RowQueryOptions) (*compiledRowQuery, error) {
	orderSQL, err := compileRowSort(opts.Sort)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{
		"slug": slug,
		"tbl":  tableName,
	}
	clauses := []string{"tool_slug = {:slug}", "table_name = {:tbl}"}

	// Sort map keys deterministically so generated SQL is stable and index-friendly.
	if len(opts.Where) > 0 {
		keys := make([]string, 0, len(opts.Where))
		for k := range opts.Where {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			jsonPath, pErr := validateJSONFieldPath(k)
			if pErr != nil {
				return nil, pErr
			}
			want := opts.Where[k]
			valParam := fmt.Sprintf("w%d", i)
			if want == "null" {
				clauses = append(clauses, fmt.Sprintf("json_type(data, '%s') = 'null'", jsonPath))
				continue
			}
			if strings.EqualFold(want, "true") {
				params[valParam] = want
				clauses = append(clauses, fmt.Sprintf("(json_type(data, '%s') = 'true' OR (json_type(data, '%s') = 'text' AND json_extract(data, '%s') = {:%s}))", jsonPath, jsonPath, jsonPath, valParam))
				continue
			}
			if strings.EqualFold(want, "false") {
				params[valParam] = want
				clauses = append(clauses, fmt.Sprintf("(json_type(data, '%s') = 'false' OR (json_type(data, '%s') = 'text' AND json_extract(data, '%s') = {:%s}))", jsonPath, jsonPath, jsonPath, valParam))
				continue
			}
			if num, nErr := strconv.ParseFloat(want, 64); nErr == nil && !math.IsNaN(num) && !math.IsInf(num, 0) {
				numParam := fmt.Sprintf("wn%d", i)
				params[numParam] = num
				params[valParam] = want
				clauses = append(clauses, fmt.Sprintf("((json_type(data, '%s') IN ('integer','real') AND json_extract(data, '%s') = {:%s}) OR (json_type(data, '%s') = 'text' AND json_extract(data, '%s') = {:%s}))", jsonPath, jsonPath, numParam, jsonPath, jsonPath, valParam))
				continue
			}
			params[valParam] = want
			clauses = append(clauses, fmt.Sprintf("json_extract(data, '%s') = {:%s} AND json_type(data, '%s') = 'text'", jsonPath, valParam, jsonPath))
		}
	}

	if q := strings.ToLower(strings.TrimSpace(opts.Query)); q != "" {
		escaped := escapeSQLiteLike(q)
		params["q"] = "%" + escaped + "%"
		clauses = append(clauses, "(lower(id) LIKE {:q} ESCAPE '\\' OR lower(CAST(data AS TEXT)) LIKE {:q} ESCAPE '\\')")
	}

	return &compiledRowQuery{
		whereSQL: strings.Join(clauses, " AND "),
		orderSQL: orderSQL,
		params:   params,
	}, nil
}

func escapeSQLiteLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}

type rawSQLRow struct {
	ID        string `db:"id"`
	TableName string `db:"table_name"`
	Data      string `db:"data"`
	CreatedBy string `db:"created_by"`
	Created   string `db:"created"`
	Updated   string `db:"updated"`
}

func (s *RuntimeDataService) queryRowsSQL(slug, tableName string, opts RowQueryOptions, limit, offset int) ([]RowDTO, int, error) {
	compiled, err := compileRowQuery(slug, tableName, opts)
	if err != nil {
		return nil, 0, err
	}

	// Fetch limit+1 rows first so single-page and final-page reads skip the extra COUNT(*) scan.
	pageParams := make(dbx.Params, len(compiled.params)+2)
	for k, v := range compiled.params {
		pageParams[k] = v
	}
	pageParams["limit"] = limit + 1
	pageParams["offset"] = offset

	pageSQL := fmt.Sprintf(
		"SELECT id, table_name, CAST(data AS TEXT) AS data, created_by, created, updated FROM %s WHERE %s ORDER BY %s LIMIT {:limit} OFFSET {:offset}",
		schema.ColRows, compiled.whereSQL, compiled.orderSQL,
	)
	var rawRows []rawSQLRow
	if err := s.app.DB().NewQuery(pageSQL).Bind(pageParams).All(&rawRows); err != nil {
		return nil, 0, err
	}

	var total int
	hasMore := len(rawRows) > limit
	if hasMore {
		rawRows = rawRows[:limit]
	}
	if hasMore || (len(rawRows) == 0 && offset > 0) {
		countSQL := "SELECT COUNT(*) FROM " + schema.ColRows + " WHERE " + compiled.whereSQL
		if err := s.app.DB().NewQuery(countSQL).Bind(compiled.params).Row(&total); err != nil {
			return nil, 0, err
		}
	} else {
		total = offset + len(rawRows)
	}

	if len(rawRows) == 0 {
		return []RowDTO{}, total, nil
	}

	out := make([]RowDTO, 0, len(rawRows))
	for _, r := range rawRows {
		data := make(map[string]any)
		if r.Data != "" {
			_ = json.Unmarshal([]byte(r.Data), &data)
		}
		out = append(out, RowDTO{
			ID:        r.ID,
			TableName: r.TableName,
			Data:      data,
			CreatedBy: r.CreatedBy,
			Created:   r.Created,
			Updated:   r.Updated,
		})
	}
	return out, total, nil
}
