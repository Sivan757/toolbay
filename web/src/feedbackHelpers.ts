import type { FeedbackItem } from './types';

export type WorkspaceTab =
  | 'preview'
  | 'analytics'
  | 'feedback'
  | 'data'
  | 'versions'
  | 'settings';

export const FEEDBACK_KIND_META: Record<
  FeedbackItem['kind'],
  { label: string; className: string }
> = {
  bug: {
    label: '问题反馈',
    className: 'border-[var(--danger)]/25 bg-[var(--danger)]/8 text-[var(--danger)]',
  },
  idea: {
    label: '功能建议',
    className: 'border-[var(--accent)]/25 bg-[var(--accent-soft)] text-[var(--accent)]',
  },
  praise: {
    label: '点赞好评',
    className: 'border-[var(--ok)]/25 bg-[var(--ok)]/8 text-[var(--ok)]',
  },
  other: {
    label: '其他反馈',
    className: 'border-[var(--border-hairline)] bg-[var(--bg-subtle)] text-[var(--ink-secondary)]',
  },
};

export function formatFeedbackTime(raw: string): string {
  if (!raw) return '';
  const d = new Date(raw.replace(' ', 'T'));
  if (Number.isNaN(d.getTime())) return raw.slice(0, 16);
  const yyyy = d.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mi = String(d.getMinutes()).padStart(2, '0');
  return `${yyyy}-${mm}-${dd} ${hh}:${mi}`;
}

export function formatRelativeFeedbackTime(raw: string, nowMs: number = Date.now()): string {
  if (!raw) return '';
  const d = new Date(raw.replace(' ', 'T'));
  if (Number.isNaN(d.getTime())) return raw.slice(0, 16);
  const diffSec = Math.floor((nowMs - d.getTime()) / 1000);
  if (diffSec < 60 && diffSec >= -60) return '刚刚';
  if (diffSec >= 60 && diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
  if (diffSec >= 3600 && diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
  if (diffSec >= 86400 && diffSec < 86400 * 7) return `${Math.floor(diffSec / 86400)} 天前`;
  return formatFeedbackTime(raw);
}

export function buildFeedbackAIPrompt(item: FeedbackItem, fallbackToolName?: string): string {
  const name = item.tool_name || fallbackToolName || item.tool_slug;
  const kindLabel = FEEDBACK_KIND_META[item.kind]?.label || item.kind;
  const lines = [
    `请根据以下用户反馈修复 ToolBay 微应用「${name}」（slug: \`${item.tool_slug}\`，版本: v${item.version}）：`,
    '',
    `- 反馈 ID：${item.id}`,
    `- 类型：${kindLabel}`,
    ...(item.rating > 0 ? [`- 评分：${item.rating}/5`] : []),
    ...(item.contact ? [`- 反馈人联系：${item.contact}`] : []),
    `- 提交时间：${item.created}`,
    `- 反馈内容：`,
    item.content,
    '',
    `修复并重新发布后，可执行以下命令将该反馈标记为已解决：`,
    `toolbay feedback resolve ${item.tool_slug} ${item.id}`,
  ];
  return lines.join('\n');
}

export function buildBulkFeedbackAIPrompt(
  slug: string,
  toolName: string,
  items: FeedbackItem[]
): string {
  const header = [
    `请根据以下 ${items.length} 条待处理用户反馈，修复 ToolBay 微应用「${toolName || slug}」（slug: \`${slug}\`）：`,
    '',
  ];
  const body = items.flatMap((item, idx) => {
    const kindLabel = FEEDBACK_KIND_META[item.kind]?.label || item.kind;
    return [
      `### ${idx + 1}. [${kindLabel}] v${item.version} (ID: ${item.id})`,
      ...(item.rating > 0 ? [`评分：${item.rating}/5`] : []),
      ...(item.contact ? [`联系：${item.contact}`] : []),
      item.content,
      '',
    ];
  });
  const footer = [
    `修复并发布新版本后，可执行以下命令标记对应反馈为已解决：`,
    ...items.map((item) => `toolbay feedback resolve ${slug} ${item.id}`),
  ];
  return [...header, ...body, ...footer].join('\n');
}
