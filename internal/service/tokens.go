package service

import (
	"errors"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/token"
)

// APITokenDTO represents a stored API token (never returns raw secret after creation).
type APITokenDTO struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	TokenPrefix string   `json:"token_prefix"`
	Scopes      []string `json:"scopes"`
	LastUsedAt  string   `json:"last_used_at"`
	Created     string   `json:"created"`
}

// CreateAPITokenResult returns the newly minted token secret once.
type CreateAPITokenResult struct {
	Token    APITokenDTO `json:"token"`
	RawToken string      `json:"raw_token"`
}

// ListAPITokens lists all configured API tokens.
func (s *Service) ListAPITokens() ([]APITokenDTO, error) {
	records, err := s.app.FindRecordsByFilter(schema.ColAPITokens, "", "-created", 200, 0)
	if err != nil {
		return nil, err
	}
	out := make([]APITokenDTO, 0, len(records))
	for _, r := range records {
		var scopes []string
		_ = r.UnmarshalJSONField("scopes", &scopes)
		if scopes == nil {
			scopes = []string{}
		}
		out = append(out, APITokenDTO{
			ID:          r.Id,
			Name:        r.GetString("name"),
			TokenPrefix: r.GetString("token_prefix"),
			Scopes:      scopes,
			LastUsedAt:  r.GetString("last_used_at"),
			Created:     r.GetDateTime("created").String(),
		})
	}
	return out, nil
}

// CreateAPIToken generates and persists a hashed API token for CLI / MCP automation.
func (s *Service) CreateAPIToken(name string, scopes []string) (*CreateAPITokenResult, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, errors.New("token name is required")
	}
	if len(scopes) == 0 {
		scopes = []string{"publish", "read", "data"}
	}

	raw, prefix, hash, err := token.GenerateAPIToken()
	if err != nil {
		return nil, err
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColAPITokens)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("name", trimmed)
	rec.Set("token_hash", hash)
	rec.Set("token_prefix", prefix)
	rec.Set("scopes", scopes)
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}

	return &CreateAPITokenResult{
		RawToken: raw,
		Token: APITokenDTO{
			ID:          rec.Id,
			Name:        rec.GetString("name"),
			TokenPrefix: rec.GetString("token_prefix"),
			Scopes:      scopes,
			LastUsedAt:  "",
			Created:     rec.GetDateTime("created").String(),
		},
	}, nil
}

// DeleteAPIToken revokes an API token by record ID.
func (s *Service) DeleteAPIToken(id string) error {
	rec, err := s.app.FindRecordById(schema.ColAPITokens, id)
	if err != nil {
		return err
	}
	return s.app.Delete(rec)
}

// ValidateAPIToken verifies a `tb_...` bearer token and updates last_used_at.
func (s *Service) ValidateAPIToken(raw string) (*core.Record, error) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "tb_") {
		return nil, errors.New("invalid token prefix")
	}
	hash := token.HashAPIToken(trimmed)
	rec, err := s.app.FindFirstRecordByFilter(schema.ColAPITokens, "token_hash = {:hash}", dbx.Params{"hash": hash})
	if err != nil {
		return nil, err
	}
	s.TouchTokenLastUsed(rec)
	return rec, nil
}
