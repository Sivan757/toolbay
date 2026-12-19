package service

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/schema"
)

// FeedbackDTO represents a user feedback entry submitted for a tool.
type FeedbackDTO struct {
	ID       string `json:"id"`
	ToolSlug string `json:"tool_slug"`
	ToolName string `json:"tool_name,omitempty"`
	Version  int    `json:"version"`
	Kind     string `json:"kind"`
	Rating   int    `json:"rating"`
	Content  string `json:"content"`
	Contact  string `json:"contact"`
	Status   string `json:"status"`
	Created  string `json:"created"`
}

// FeedbackCounts summarizes open and resolved feedback counts.
type FeedbackCounts struct {
	Total    int `json:"total"`
	Open     int `json:"open"`
	Resolved int `json:"resolved"`
}

// CreateFeedbackInput captures a feedback submission from the sandbox runtime.
type CreateFeedbackInput struct {
	Kind    string `json:"kind"`
	Rating  int    `json:"rating"`
	Content string `json:"content"`
	Contact string `json:"contact"`
	Version int    `json:"version"`
}

// CreateFeedback validates and stores user feedback for a tool.
func (s *RuntimeDataService) CreateFeedback(slug string, in CreateFeedbackInput) (*FeedbackDTO, error) {
	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")

	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "other"
	}
	switch kind {
	case "bug", "idea", "praise", "other":
	default:
		return nil, fmt.Errorf("%w: 反馈类型无效，仅支持 bug / idea / praise / other", ErrValidation)
	}

	content := strings.TrimSpace(in.Content)
	if content == "" {
		return nil, fmt.Errorf("%w: 请填写反馈内容", ErrValidation)
	}
	if utf8.RuneCountInString(content) > 2000 {
		return nil, fmt.Errorf("%w: 反馈内容不能超过 2000 个字符", ErrValidation)
	}

	contact := strings.TrimSpace(in.Contact)
	if utf8.RuneCountInString(contact) > 160 {
		return nil, fmt.Errorf("%w: 联系方式不能超过 160 个字符", ErrValidation)
	}

	rating := in.Rating
	if rating < 0 || rating > 5 {
		return nil, fmt.Errorf("%w: 评分需在 0 到 5 之间", ErrValidation)
	}

	version := in.Version
	if version <= 0 {
		version = toolRec.GetInt("active_version")
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColFeedback)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("tool_id", toolRec.Id)
	rec.Set("tool_slug", normSlug)
	rec.Set("version", version)
	rec.Set("kind", kind)
	rec.Set("rating", rating)
	rec.Set("content", content)
	rec.Set("contact", contact)
	rec.Set("status", "open")
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}

	dto := recordToFeedbackDTO(rec)
	dto.ToolName = toolRec.GetString("name")
	s.svc.PublishDomainEvent(toolRec.Id, normSlug, "feedback.created", map[string]any{
		"feedback": dto,
	})
	return &dto, nil
}

// ListFeedback returns feedback items and status counts for a tool.
func (s *RuntimeDataService) ListFeedback(slug string, version int, status string) ([]FeedbackDTO, FeedbackCounts, error) {
	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, FeedbackCounts{}, err
	}
	normSlug := toolRec.GetString("slug")
	toolName := toolRec.GetString("name")

	filter := "tool_slug = {:slug}"
	params := dbx.Params{"slug": normSlug}
	if version > 0 {
		filter += " && version = {:ver}"
		params["ver"] = version
	}

	records, err := s.app.FindRecordsByFilter(schema.ColFeedback, filter, "-created", 1000, 0, params)
	if err != nil {
		return nil, FeedbackCounts{}, err
	}

	normStatus := strings.ToLower(strings.TrimSpace(status))
	var counts FeedbackCounts
	items := []FeedbackDTO{}
	for _, r := range records {
		st := r.GetString("status")
		counts.Total++
		if st == "resolved" {
			counts.Resolved++
		} else {
			counts.Open++
		}
		if normStatus != "" && normStatus != "all" && st != normStatus {
			continue
		}
		dto := recordToFeedbackDTO(r)
		dto.ToolName = toolName
		items = append(items, dto)
	}
	return items, counts, nil
}

// UpdateFeedbackStatus updates a feedback record's status ("open" or "resolved").
func (s *RuntimeDataService) UpdateFeedbackStatus(slug, id, status string) (*FeedbackDTO, error) {
	normStatus := strings.ToLower(strings.TrimSpace(status))
	if normStatus != "open" && normStatus != "resolved" {
		return nil, fmt.Errorf("%w: status must be 'open' or 'resolved'", ErrValidation)
	}
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColFeedback,
		"id = {:id} && tool_slug = {:slug}",
		dbx.Params{"id": id, "slug": normSlug},
	)
	if err != nil {
		return nil, err
	}
	rec.Set("status", normStatus)
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := recordToFeedbackDTO(rec)
	if toolRec, tErr := s.svc.FindToolRecord(normSlug); tErr == nil {
		dto.ToolName = toolRec.GetString("name")
	}
	return &dto, nil
}

// DeleteFeedback removes a feedback record scoped to slug.
func (s *RuntimeDataService) DeleteFeedback(slug, id string) error {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColFeedback,
		"id = {:id} && tool_slug = {:slug}",
		dbx.Params{"id": id, "slug": normSlug},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return err
	}
	return s.app.Delete(rec)
}

func recordToFeedbackDTO(r *core.Record) FeedbackDTO {
	return FeedbackDTO{
		ID:       r.Id,
		ToolSlug: r.GetString("tool_slug"),
		Version:  r.GetInt("version"),
		Kind:     r.GetString("kind"),
		Rating:   r.GetInt("rating"),
		Content:  r.GetString("content"),
		Contact:  r.GetString("contact"),
		Status:   r.GetString("status"),
		Created:  r.GetDateTime("created").String(),
	}
}
