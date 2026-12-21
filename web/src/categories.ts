export const CANONICAL_CATEGORIES = ['效率', '协作', '创意', '互动', '官方'] as const;
export type CanonicalCategory = (typeof CANONICAL_CATEGORIES)[number];

export const OTHER_CATEGORY = '其他';
export const DEFAULT_CATEGORY: CanonicalCategory = '效率';

const CATEGORY_ALIASES: Record<string, string> = {
  // 效率
  效率: '效率',
  效率工具: '效率',
  实用工具: '效率',
  工具: '效率',
  开发工具: '效率',
  开发: '效率',
  研发工具: '效率',
  ai创作: '效率',
  ai工具: '效率',
  ai助手: '效率',
  ai: '效率',
  办公: '效率',
  办公效率: '效率',
  生活: '效率',
  日常生活: '效率',
  学习: '效率',
  知识学习: '效率',
  数据: '效率',
  数据分析: '效率',
  自动化: '效率',
  efficiency: '效率',
  productivity: '效率',
  utility: '效率',
  utilities: '效率',
  tool: '效率',
  tools: '效率',
  devtools: '效率',
  dev: '效率',
  operations: '效率',
  lifestyle: '效率',
  learning: '效率',

  // 协作
  协作: '协作',
  团队协作: '协作',
  办公协作: '协作',
  协作办公: '协作',
  协同: '协作',
  团队: '协作',
  项目管理: '协作',
  collab: '协作',
  collaboration: '协作',
  team: '协作',
  workflow: '协作',

  // 创意
  创意: '创意',
  创意设计: '创意',
  创意灵感: '创意',
  音乐创作: '创意',
  音乐: '创意',
  文化旅游: '创意',
  文旅: '创意',
  旅游: '创意',
  设计: '创意',
  艺术: '创意',
  视觉: '创意',
  创作: '创意',
  内容创作: '创意',
  creative: '创意',
  design: '创意',
  music: '创意',
  art: '创意',
  culture: '创意',
  travel: '创意',

  // 互动
  互动: '互动',
  活动互动: '互动',
  活动: '互动',
  游戏: '互动',
  游戏娱乐: '互动',
  娱乐: '互动',
  趣味: '互动',
  社交: '互动',
  小游戏: '互动',
  互动娱乐: '互动',
  interactive: '互动',
  game: '互动',
  games: '互动',
  fun: '互动',
  event: '互动',
  events: '互动',
  social: '互动',

  // 官方
  官方: '官方',
  官方展示: '官方',
  能力演示: '官方',
  官方示例: '官方',
  示例: '官方',
  演示: '官方',
  official: '官方',
  showcase: '官方',
  demo: '官方',

  // 其他 / 保留私有法务分类
  其他: OTHER_CATEGORY,
  其它: OTHER_CATEGORY,
  other: OTHER_CATEGORY,
  平台条款: '平台条款',
};

const CANONICAL_SET = new Set<string>(CANONICAL_CATEGORIES);

export function normalizeCategory(raw?: string): string {
  const trimmed = (raw || '').trim();
  if (!trimmed) return '';
  if (Object.prototype.hasOwnProperty.call(CATEGORY_ALIASES, trimmed)) {
    return CATEGORY_ALIASES[trimmed];
  }
  const compact = trimmed.replace(/\s+/g, '').toLowerCase();
  if (Object.prototype.hasOwnProperty.call(CATEGORY_ALIASES, compact)) {
    return CATEGORY_ALIASES[compact];
  }
  return trimmed;
}

export function isCanonicalCategory(raw?: string): boolean {
  return CANONICAL_SET.has(normalizeCategory(raw));
}

export function getCategoryBucket(raw?: string): string {
  const norm = normalizeCategory(raw);
  if (!norm) return DEFAULT_CATEGORY;
  return CANONICAL_SET.has(norm) ? norm : OTHER_CATEGORY;
}

export function getCategoryDisplayLabel(raw?: string): string {
  return normalizeCategory(raw) || DEFAULT_CATEGORY;
}

export function getOrderedFilterCategories(tools: ReadonlyArray<{ category?: string }>): string[] {
  const present = new Set<string>();
  for (const t of tools) {
    present.add(getCategoryBucket(t.category));
  }
  const result: string[] = ['全部'];
  for (const cat of CANONICAL_CATEGORIES) {
    if (present.has(cat)) result.push(cat);
  }
  if (present.has(OTHER_CATEGORY)) {
    result.push(OTHER_CATEGORY);
  }
  return result;
}

export function getCategoryPillClass(category?: string): string {
  switch (normalizeCategory(category)) {
    case '效率':
      return 'bg-[var(--mint-soft)] text-[var(--ok)]';
    case '协作':
      return 'bg-[var(--accent-soft)] text-[var(--accent)]';
    case '创意':
      return 'bg-[var(--coral-soft)] text-[var(--coral)]';
    case '互动':
      return 'bg-[var(--violet-soft)] text-[var(--violet)]';
    case '官方':
      return 'border border-[var(--border-strong)] bg-[var(--bg-subtle)] text-[var(--ink-primary)]';
    default:
      return 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]';
  }
}

export function getCategoryAccentHex(category?: string, slug = ''): string {
  switch (normalizeCategory(category)) {
    case '效率':
      return '#10B981';
    case '协作':
      return '#2347E5';
    case '创意':
      return '#F26430';
    case '互动':
      return '#7C5CFF';
    case '官方':
      return '#171615';
    default: {
      let hash = 0;
      for (let i = 0; i < slug.length; i++) {
        hash = (hash * 31 + slug.charCodeAt(i)) | 0;
      }
      const palette = ['#2347E5', '#F26430', '#10B981', '#7C5CFF'];
      return palette[Math.abs(hash) % palette.length];
    }
  }
}
