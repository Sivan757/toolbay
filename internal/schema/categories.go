package schema

import "strings"

const (
	CategoryEfficiency  = "效率"
	CategoryCollab      = "协作"
	CategoryCreative    = "创意"
	CategoryInteractive = "互动"
	CategoryOfficial    = "官方"
	CategoryOther       = "其他"
	CategoryLegal       = "平台条款"
	DefaultCategory     = CategoryEfficiency
)

var canonicalCategories = []string{
	CategoryEfficiency,
	CategoryCollab,
	CategoryCreative,
	CategoryInteractive,
	CategoryOfficial,
}

var categoryAliases = map[string]string{
	// 效率
	"效率":           CategoryEfficiency,
	"效率工具":         CategoryEfficiency,
	"实用工具":         CategoryEfficiency,
	"工具":           CategoryEfficiency,
	"开发工具":         CategoryEfficiency,
	"开发":           CategoryEfficiency,
	"研发工具":         CategoryEfficiency,
	"ai创作":         CategoryEfficiency,
	"ai工具":         CategoryEfficiency,
	"ai助手":         CategoryEfficiency,
	"ai":           CategoryEfficiency,
	"办公":           CategoryEfficiency,
	"办公效率":         CategoryEfficiency,
	"生活":           CategoryEfficiency,
	"日常生活":         CategoryEfficiency,
	"学习":           CategoryEfficiency,
	"知识学习":         CategoryEfficiency,
	"数据":           CategoryEfficiency,
	"数据分析":         CategoryEfficiency,
	"自动化":          CategoryEfficiency,
	"efficiency":   CategoryEfficiency,
	"productivity": CategoryEfficiency,
	"utility":      CategoryEfficiency,
	"utilities":    CategoryEfficiency,
	"tool":         CategoryEfficiency,
	"tools":        CategoryEfficiency,
	"devtools":     CategoryEfficiency,
	"dev":          CategoryEfficiency,
	"operations":   CategoryEfficiency,
	"lifestyle":    CategoryEfficiency,
	"learning":     CategoryEfficiency,

	// 协作
	"协作":            CategoryCollab,
	"团队协作":          CategoryCollab,
	"办公协作":          CategoryCollab,
	"协作办公":          CategoryCollab,
	"协同":            CategoryCollab,
	"团队":            CategoryCollab,
	"项目管理":          CategoryCollab,
	"collab":        CategoryCollab,
	"collaboration": CategoryCollab,
	"team":          CategoryCollab,
	"workflow":      CategoryCollab,

	// 创意
	"创意":       CategoryCreative,
	"创意设计":     CategoryCreative,
	"创意灵感":     CategoryCreative,
	"音乐创作":     CategoryCreative,
	"音乐":       CategoryCreative,
	"文化旅游":     CategoryCreative,
	"文旅":       CategoryCreative,
	"旅游":       CategoryCreative,
	"设计":       CategoryCreative,
	"艺术":       CategoryCreative,
	"视觉":       CategoryCreative,
	"创作":       CategoryCreative,
	"内容创作":     CategoryCreative,
	"creative": CategoryCreative,
	"design":   CategoryCreative,
	"music":    CategoryCreative,
	"art":      CategoryCreative,
	"culture":  CategoryCreative,
	"travel":   CategoryCreative,

	// 互动
	"互动":          CategoryInteractive,
	"活动互动":        CategoryInteractive,
	"活动":          CategoryInteractive,
	"游戏":          CategoryInteractive,
	"游戏娱乐":        CategoryInteractive,
	"娱乐":          CategoryInteractive,
	"趣味":          CategoryInteractive,
	"社交":          CategoryInteractive,
	"小游戏":         CategoryInteractive,
	"互动娱乐":        CategoryInteractive,
	"interactive": CategoryInteractive,
	"game":        CategoryInteractive,
	"games":       CategoryInteractive,
	"fun":         CategoryInteractive,
	"event":       CategoryInteractive,
	"events":      CategoryInteractive,
	"social":      CategoryInteractive,

	// 官方
	"官方":       CategoryOfficial,
	"官方展示":     CategoryOfficial,
	"能力演示":     CategoryOfficial,
	"官方示例":     CategoryOfficial,
	"示例":       CategoryOfficial,
	"演示":       CategoryOfficial,
	"official": CategoryOfficial,
	"showcase": CategoryOfficial,
	"demo":     CategoryOfficial,

	// 其他 / 保留私有法务分类
	"其他":    CategoryOther,
	"其它":    CategoryOther,
	"other": CategoryOther,
	"平台条款":  CategoryLegal,
}

// CanonicalCategories returns the ordered list of 5 canonical 2-character categories.
func CanonicalCategories() []string {
	out := make([]string, len(canonicalCategories))
	copy(out, canonicalCategories)
	return out
}

// NormalizeCategory maps known legacy/English aliases to their canonical category name.
// Empty input returns ""; unrecognized custom labels are preserved trimmed.
func NormalizeCategory(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if mapped, ok := categoryAliases[trimmed]; ok {
		return mapped
	}
	compact := strings.ToLower(strings.Join(strings.Fields(trimmed), ""))
	if mapped, ok := categoryAliases[compact]; ok {
		return mapped
	}
	return trimmed
}

// IsCanonicalCategory reports whether raw (after normalization) is one of the 5 canonical categories.
func IsCanonicalCategory(raw string) bool {
	switch NormalizeCategory(raw) {
	case CategoryEfficiency, CategoryCollab, CategoryCreative, CategoryInteractive, CategoryOfficial:
		return true
	default:
		return false
	}
}

// CategoryFilterBucket returns the Explore filter pill bucket for a tool category.
// Empty maps to DefaultCategory; non-canonical custom labels group under "其他".
func CategoryFilterBucket(raw string) string {
	norm := NormalizeCategory(raw)
	if norm == "" {
		return DefaultCategory
	}
	if IsCanonicalCategory(norm) {
		return norm
	}
	return CategoryOther
}

// CategoryOrderIndex returns the canonical sort position for filter pills.
func CategoryOrderIndex(cat string) int {
	switch cat {
	case CategoryEfficiency:
		return 0
	case CategoryCollab:
		return 1
	case CategoryCreative:
		return 2
	case CategoryInteractive:
		return 3
	case CategoryOfficial:
		return 4
	case CategoryOther:
		return 5
	default:
		return 6
	}
}
