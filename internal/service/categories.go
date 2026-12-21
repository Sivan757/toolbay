package service

import "github.com/Sivan757/toolbay/internal/schema"

const (
	CategoryEfficiency  = schema.CategoryEfficiency
	CategoryCollab      = schema.CategoryCollab
	CategoryCreative    = schema.CategoryCreative
	CategoryInteractive = schema.CategoryInteractive
	CategoryOfficial    = schema.CategoryOfficial
	CategoryOther       = schema.CategoryOther
	CategoryLegal       = schema.CategoryLegal
	DefaultCategory     = schema.DefaultCategory
)

// CanonicalCategories returns the ordered list of 5 canonical 2-character categories.
func CanonicalCategories() []string {
	return schema.CanonicalCategories()
}

// NormalizeCategory maps known legacy/English aliases to their canonical category name.
func NormalizeCategory(raw string) string {
	return schema.NormalizeCategory(raw)
}

// IsCanonicalCategory reports whether raw (after normalization) is one of the 5 canonical categories.
func IsCanonicalCategory(raw string) bool {
	return schema.IsCanonicalCategory(raw)
}

// CategoryFilterBucket returns the Explore filter pill bucket for a tool category.
func CategoryFilterBucket(raw string) string {
	return schema.CategoryFilterBucket(raw)
}

// CategoryOrderIndex returns the canonical sort position for filter pills.
func CategoryOrderIndex(cat string) int {
	return schema.CategoryOrderIndex(cat)
}
