import type { JobLastStatus, JobRunStatus } from '../../types';

export const JOB_CRON_PRESETS = [
  { label: '周日/一/三 15:00', expr: '0 15 * * 0,1,3' },
  { label: '每天 09:00', expr: '0 9 * * *' },
  { label: '工作日 17:00', expr: '0 17 * * 1-5' },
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

export const DEFAULT_JOB_TEMPLATE = `// 受控 JS 定时脚本示例：读取本应用数据 -> 请求外部接口 -> 写回 sync_status
const day = ctx.time.today(1); // 明天 YYYY-MM-DD（按任务时区）
const orders = ctx.table('orders').query({ where: { day }, limit: 100 }).rows;
ctx.log.info('待处理记录数:', orders.length);

if (ctx.job.dryRun) {
  return { day, count: orders.length, dryRun: true };
}

const summary = { day, count: orders.length, at: ctx.time.nowISO() };
ctx.kv.set('sync_status', summary);
return summary;
`;

export const PINHAOFAN_SYNC_TEMPLATE = `// 拼好饭同步模板（请在「网络域名白名单」填入目标站点域名，并在「加密密钥」配置 zealwon_code）
function parseSignedNames(html, merchantLabel) {
  const names = new Set();
  const esc = merchantLabel.replace(/[.*+?^\${}()|[\\]\\\\]/g, '\\\\$&');
  const hRe = new RegExp('<h3[^>]*>[^<]*' + esc + '[^<]*</h3>', 'g');
  let hm;
  while ((hm = hRe.exec(html)) !== null) {
    const after = html.slice(hm.index + hm[0].length);
    const ulStart = after.indexOf('<ul');
    if (ulStart < 0) continue;
    const nextH = after.indexOf('<h2');
    if (nextH >= 0 && nextH < ulStart) continue;
    const ulEnd = after.indexOf('</ul>', ulStart);
    if (ulEnd < 0) continue;
    const block = after.slice(ulStart, ulEnd);
    const liRe = /<li[^>]*>([\\s\\S]*?)<\\/li>/g;
    let m;
    while ((m = liRe.exec(block)) !== null) {
      let text = m[1].replace(/<[^>]+>/g, '').trim();
      text = text.replace(/^\\d+\\s*[、.]\\s*/, '');
      text = text.replace(/\\s*[（(][^）)]*[）)]\\s*$/, '');
      text = text.replace(/\\s*\\[[^\\]]*\\]\\s*$/, '').trim();
      if (text) names.add(text);
    }
  }
  return names;
}

const day = ctx.time.today(1);
const groupCode = '121212';
const merchant = '厨鲜餐厅';
const baseUrl = 'https://zealwon.example.com';

const groups = ctx.table('groups').query({ where: { code: groupCode }, limit: 10 }).rows;
if (!groups.length) throw new Error('找不到团码 ' + groupCode);
const gid = groups[0].id;

const orders = ctx.table('orders').query({ where: { gid, day }, limit: 100 }).rows;
const names = [...new Set(orders.map((r) => String(r.data.name || '').trim()).filter(Boolean))];
if (!names.length) {
  ctx.log.info(day, '无报名人员，跳过');
  return { day, ok: [], skipped: [], failed: [] };
}

ctx.http.get(baseUrl + '/login');
ctx.http.post(baseUrl + '/login', { form: { verification_code: ctx.secret('zealwon_code') } });
const home = ctx.http.get(baseUrl + '/');
if (!home.text.includes('id="signup-form"')) {
  throw new Error('登录失败，首页未找到报名表单（请检查 zealwon_code）');
}

const already = parseSignedNames(home.text, merchant);
const ok = [], skipped = [], failed = [];
for (const name of names) {
  if (already.has(name)) { skipped.push(name); continue; }
  if (ctx.job.dryRun) { ok.push(name); continue; }
  // 注意：不要传空的 merchant_combo，避免目标后端解析为 [nan]
  ctx.http.post(baseUrl + '/', { form: { name, merchant } });
  ok.push(name);
  already.add(name);
  ctx.sleep(1000);
}

if (!ctx.job.dryRun && ok.length > 0) {
  const after = parseSignedNames(ctx.http.get(baseUrl + '/').text, merchant);
  for (const n of [...ok]) {
    if (!after.has(n)) {
      ok.splice(ok.indexOf(n), 1);
      failed.push(n);
    }
  }
}

const summary = { day, ok, skipped, failed, at: ctx.time.nowISO() };
ctx.kv.set('sync_status', summary);
ctx.log.info('同步完成', JSON.stringify(summary));
if (failed.length > 0) throw new Error('部分人员同步失败: ' + failed.join('、'));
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
  oom: { label: '超内存隔离', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  skipped: { label: '已跳过', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]' },
};

export const JOB_RUN_STATUS_META: Record<JobRunStatus, { label: string; cls: string }> = {
  running: { label: '运行中', cls: 'bg-[var(--cobalt)]/10 text-[var(--cobalt)]' },
  success: { label: '成功', cls: 'bg-[var(--ok)]/10 text-[var(--ok)]' },
  failed: { label: '失败', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  timeout: { label: '超时终止', cls: 'bg-[var(--amber-soft)] text-[var(--warn)]' },
  oom: { label: '超内存隔离', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  skipped: { label: '已跳过', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]' },
};

export function formatMemoryMB(kb: number): string {
  if (!kb || kb <= 0) return '-';
  if (kb < 1024) return `${kb} KB`;
  return `${(kb / 1024).toFixed(1)} MB`;
}
