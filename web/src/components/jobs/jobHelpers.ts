import type { JobLastStatus, JobRunStatus } from '../../types';

export const JOB_CRON_PRESETS = [
  { label: '每天 09:00', expr: '0 9 * * *' },
  { label: '工作日 17:00', expr: '0 17 * * 1-5' },
  { label: '每周一 09:00', expr: '0 9 * * 1' },
  { label: '每小时整点', expr: '0 * * * *' },
  { label: '每 30 分钟', expr: '*/30 * * * *' },
] as const;

export const JOB_TIMEZONES = [
  'Asia/Shanghai',
  'Asia/Hong_Kong',
  'Asia/Singapore',
  'Asia/Tokyo',
  'UTC',
  'America/Los_Angeles',
  'America/New_York',
  'Europe/London',
] as const;

export const DEFAULT_JOB_TEMPLATE = `// 示例：读取当前应用数据，并写回运行状态
const day = ctx.time.today(0);
const items = ctx.table('items').query({ where: { day }, limit: 100 }).rows;
ctx.log.info('待处理记录数:', items.length);

if (ctx.job.dryRun) {
  return { day, count: items.length, dryRun: true };
}

const summary = { day, count: items.length, at: ctx.time.nowISO() };
ctx.kv.set('sync_status', summary);
return summary;
`;

export const EXTERNAL_SYNC_TEMPLATE = `// 外部同步示例：请在上方「允许访问的域名」填入目标域名，并在「密钥」中配置 api_token
const day = ctx.time.today(0);
const endpoint = 'https://api.example.com/sync';
const rows = ctx.table('items').query({ where: { day }, limit: 100 }).rows;

if (!rows.length) {
  ctx.log.info(day, '暂无待同步记录');
  return { day, synced: 0 };
}

if (ctx.job.dryRun) {
  return { day, willSync: rows.length, dryRun: true };
}

const res = ctx.http.post(endpoint, {
  headers: { Authorization: 'Bearer ' + ctx.secret('api_token') },
  json: { day, items: rows.map((r) => r.data) },
});
if (!res.ok) {
  throw new Error('同步请求失败: HTTP ' + res.status);
}

const summary = { day, synced: rows.length, status: res.status, at: ctx.time.nowISO() };
ctx.kv.set('sync_status', summary);
ctx.log.info('同步完成', JSON.stringify(summary));
return summary;
`;

export function extractCandidateHostsFromScript(script: string): string[] {
  const re = /https?:\/\/([a-zA-Z0-9.-]+(?::\d+)?)/g;
  const set = new Set<string>();
  let m: RegExpExecArray | null;
  while ((m = re.exec(script)) !== null) {
    try {
      const u = new URL('https://' + m[1]);
      if (u.hostname) set.add(u.hostname.toLowerCase());
    } catch {
      // ignore malformed URL fragments
    }
  }
  return Array.from(set).sort();
}

export function formatJobTime(raw?: string): string {
  if (!raw) return '-';
  const d = new Date(raw.replace(' ', 'T'));
  if (Number.isNaN(d.getTime())) return raw.slice(0, 19);
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

export const JOB_LAST_STATUS_META: Record<JobLastStatus, { label: string; cls: string }> = {
  '': { label: '尚未运行', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]' },
  ok: { label: '成功', cls: 'bg-[var(--ok)]/10 text-[var(--ok)]' },
  error: { label: '失败', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  timeout: { label: '超时终止', cls: 'bg-[var(--amber-soft)] text-[var(--warn)]' },
  oom: { label: '超出内存限制', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  skipped: { label: '已跳过', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]' },
};

export const JOB_RUN_STATUS_META: Record<JobRunStatus, { label: string; cls: string }> = {
  running: { label: '运行中', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  success: { label: '成功', cls: 'bg-[var(--ok)]/10 text-[var(--ok)]' },
  failed: { label: '失败', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  timeout: { label: '超时终止', cls: 'bg-[var(--amber-soft)] text-[var(--warn)]' },
  oom: { label: '超出内存限制', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  skipped: { label: '已跳过', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]' },
};

export function formatMemoryMB(kb: number): string {
  if (!kb || kb <= 0) return '-';
  if (kb < 1024) return `${kb} KB`;
  return `${(kb / 1024).toFixed(1)} MB`;
}
