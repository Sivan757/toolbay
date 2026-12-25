import type {
  FunctionAuthMode,
  FunctionHTTPMethod,
  FunctionLastStatus,
  FunctionStatus,
} from '../../types';

export const FUNCTION_HTTP_METHODS: FunctionHTTPMethod[] = [
  'GET',
  'POST',
  'PUT',
  'PATCH',
  'DELETE',
];

export const METHOD_BADGE_CLASSES: Record<string, string> = {
  GET: 'bg-[var(--mint-soft)] text-[var(--ok)]',
  POST: 'bg-[var(--accent-soft)] text-[var(--accent)]',
  PUT: 'bg-[var(--amber-soft)] text-[var(--warn)]',
  PATCH: 'bg-[var(--violet-soft)] text-[var(--violet)]',
  DELETE: 'bg-[var(--danger)]/10 text-[var(--danger)]',
};

export const FUNCTION_AUTH_MODE_META: Record<
  FunctionAuthMode,
  { label: string; shortLabel: string; hint: string; badgeClass: string }
> = {
  visitor: {
    label: '访客会话 (visitor)',
    shortLabel: '访客会话',
    hint: '要求前端通过 ToolBay.auth 登录后的访客 Cookie，ctx.req.visitor 自动注入身份。',
    badgeClass: 'bg-[var(--accent-soft)] text-[var(--accent)]',
  },
  public: {
    label: '公开回调 (public)',
    shortLabel: '公开回调',
    hint: '无需 ToolBay 登录态，适合外部 Webhook；强烈建议用 ctx.crypto 校验签名。',
    badgeClass: 'bg-[var(--coral-soft)] text-[var(--coral)]',
  },
  workspace: {
    label: '工作空间成员 (workspace)',
    shortLabel: '工作空间',
    hint: '仅允许当前应用所属工作空间的已登录成员或空间令牌调用，ctx.req.actor 自动注入。',
    badgeClass: 'bg-[var(--mint-soft)] text-[var(--ok)]',
  },
  token: {
    label: 'API 令牌 (token)',
    shortLabel: 'API 令牌',
    hint: '要求携带 Bearer tb_... 或 X-ToolBay-API-Key 令牌，并按方法校验 data:read / data:write。',
    badgeClass: 'bg-[var(--violet-soft)] text-[var(--violet)]',
  },
};

export const FUNCTION_LAST_STATUS_META: Record<
  FunctionLastStatus,
  { label: string; cls: string }
> = {
  '': { label: '尚未调用', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]' },
  ok: { label: '正常', cls: 'bg-[var(--ok)]/10 text-[var(--ok)]' },
  streamed: { label: '流式透传', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  error: { label: '错误', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  timeout: { label: '超时终止', cls: 'bg-[var(--amber-soft)] text-[var(--warn)]' },
  oom: { label: '超出内存', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
};

export const FUNCTION_STATUS_META: Record<FunctionStatus, { label: string; cls: string }> = {
  ok: { label: '成功', cls: 'bg-[var(--ok)]/10 text-[var(--ok)]' },
  streamed: { label: '流式透传', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  error: { label: '错误', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  timeout: { label: '超时终止', cls: 'bg-[var(--amber-soft)] text-[var(--warn)]' },
  oom: { label: '超出内存', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
};

export interface FunctionStarterTemplate {
  id: string;
  label: string;
  summary: string;
  name: string;
  route: string;
  methods: FunctionHTTPMethod[];
  auth_mode: FunctionAuthMode;
  allowed_hosts: string[];
  script: string;
}

export const FUNCTION_STARTER_TEMPLATES: FunctionStarterTemplate[] = [
  {
    id: 'llm_proxy_stream',
    label: 'LLM 流式代理',
    summary: '鉴权后经 ctx.proxyStream 零内存透传大模型 SSE 流',
    name: 'AI 对话流式代理',
    route: '/chat',
    methods: ['POST'],
    auth_mode: 'visitor',
    allowed_hosts: [],
    script: `// LLM 流式代理模板：毫秒级鉴权后返回代理指令，Wasm 立即销毁，由 Go 宿主零拷贝转发 SSE 流
// 推荐先在「工作台 → 连接与通知」创建类型为 llm_provider、名称为 corp-llm 的连接
const body = ctx.req.json() || {};
const messages = Array.isArray(body.messages) ? body.messages : [];
if (!messages.length) {
  return { status: 400, json: { error: 'messages 不能为空' } };
}

const visitorId = ctx.req.visitor ? ctx.req.visitor.id : 'anonymous';
ctx.log.info('chat request from', visitorId, 'messages:', messages.length);

// 方式 A：使用受管 LLM 连接（密钥全程不暴露给脚本）
const llm = ctx.conn('corp-llm');
return llm.proxyStream('/chat/completions', {
  method: 'POST',
  mode: 'sse',
  json: {
    model: body.model || llm.default_model || 'gpt-4o-mini',
    stream: true,
    messages,
  },
  idleTimeoutMs: 60000,
  timeoutMs: 180000,
});
`,
  },
  {
    id: 'webhook_hmac',
    label: 'Webhook HMAC 验签',
    summary: '公开端点接收外部回调，使用 ctx.crypto 验签后落表',
    name: 'Webhook 事件接收器',
    route: '/hook/*',
    methods: ['POST'],
    auth_mode: 'public',
    allowed_hosts: [],
    script: `// Webhook HMAC-SHA256 验签接收器模板
// 请在上方「加密密钥」添加 webhook_secret，并在来源平台配置相同密钥
const rawBody = ctx.req.text || '';
const sigHeader = (ctx.req.headers['x-hub-signature-256'] || ctx.req.headers['x-signature'] || '').trim();
const secret = ctx.secret('webhook_secret');

if (secret) {
  const expected = 'sha256=' + ctx.crypto.hmacSha256(secret, rawBody);
  if (!sigHeader || !ctx.crypto.timingSafeEqual(sigHeader, expected)) {
    ctx.log.warn('webhook signature mismatch');
    return { status: 401, json: { error: 'invalid signature' } };
  }
}

const payload = ctx.req.json() || { raw: rawBody };
const subPath = (ctx.req.params && ctx.req.params['*']) || '';
const record = ctx.table('webhook_events').add({
  event_id: ctx.crypto.randomUUID(),
  channel: subPath || 'default',
  received_at: ctx.time.nowISO(),
  payload,
});

ctx.log.info('webhook saved:', record.id);
return { status: 200, json: { ok: true, id: record.id } };
`,
  },
  {
    id: 'remote_mcp_bridge',
    label: '远程 MCP / OpenAPI 桥接',
    summary: '通过受管连接或外联白名单聚合远程 Streamable HTTP MCP / REST API',
    name: '远程服务桥接',
    route: '/bridge',
    methods: ['POST'],
    auth_mode: 'workspace',
    allowed_hosts: ['api.example.com'],
    script: `// 远程 MCP / OpenAPI 桥接模板
// 可直接通过 ctx.conn('corp-mcp') 调用受管上游，或通过 ctx.http 访问 allowed_hosts 中的服务
const input = ctx.req.json() || {};
const action = String(input.action || 'ping');

if (action === 'ping') {
  return {
    status: 200,
    json: {
      ok: true,
      actor: ctx.req.actor ? ctx.req.actor.name : null,
      at: ctx.time.nowISO(),
    },
  };
}

// 示例：调用受管 external_http 或 upstream_mcp 连接
// const upstream = ctx.conn('corp-api');
// const res = upstream.request('/v1/items', { method: 'POST', json: input.params || {} });
const res = ctx.http.post('https://api.example.com/v1/query', {
  headers: { Authorization: 'Bearer ' + (ctx.secret('upstream_token') || '') },
  json: input.params || {},
});

if (!res.ok) {
  ctx.log.error('upstream error', res.status);
  return { status: 502, json: { error: '上游服务返回异常', upstream_status: res.status } };
}

return { status: 200, json: { ok: true, data: res.json || res.text } };
`,
  },
];

export const DEFAULT_FUNCTION_SCRIPT = `// 请求函数示例：前端可通过 ToolBay.fn.call('/hello', { json: { name: 'ToolBay' } }) 调用
const body = ctx.req.json() || {};
const who = body.name || (ctx.req.visitor && ctx.req.visitor.name) || 'World';
ctx.log.info('hello invoked by', who);

return {
  status: 200,
  json: {
    message: 'Hello, ' + who + '!',
    method: ctx.req.method,
    at: ctx.time.nowISO(),
  },
};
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

export function formatFnTime(raw?: string): string {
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

export function formatMemoryMB(kb?: number): string {
  if (!kb || kb <= 0) return '-';
  if (kb < 1024) return `${kb} KB`;
  return `${(kb / 1024).toFixed(1)} MB`;
}
