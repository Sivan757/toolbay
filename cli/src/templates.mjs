function escapeHtml(raw) {
  return String(raw)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

const BASE_CSS = `
      :root {
        color-scheme: light;
        --canvas: #FAF8F5;
        --card: #FFFFFF;
        --border: #E8E4DC;
        --ink: #171615;
        --muted: #5C5852;
        --cobalt: #2347E5;
        --coral: #F26430;
        --mint: #10B981;
      }
      * { box-sizing: border-box; }
      body {
        margin: 0;
        min-height: 100vh;
        background: var(--canvas);
        color: var(--ink);
        font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
        font-size: 14px;
        line-height: 1.55;
      }
      .shell {
        max-width: 960px;
        margin: 0 auto;
        padding: 28px 18px 56px;
      }
      .card {
        background: var(--card);
        border: 1px solid var(--border);
        border-radius: 14px;
        padding: 20px;
        margin-bottom: 16px;
      }
      .header {
        display: flex;
        flex-wrap: wrap;
        justify-content: space-between;
        align-items: center;
        gap: 12px;
        margin-bottom: 18px;
      }
      .eyebrow {
        margin: 0;
        font-size: 13px;
        font-weight: 600;
        color: var(--cobalt);
      }
      h1 { margin: 4px 0 0; font-size: 24px; line-height: 1.25; }
      h2 { margin: 0 0 12px; font-size: 16px; }
      p { margin: 6px 0 0; color: var(--muted); }
      .row { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
      input, textarea, select {
        font: inherit;
        font-size: 14px;
        color: var(--ink);
        background: #FAF8F5;
        border: 1px solid var(--border);
        border-radius: 10px;
        padding: 9px 12px;
        outline: none;
      }
      input:focus, textarea:focus, select:focus {
        border-color: var(--cobalt);
        background: #FFFFFF;
      }
      button {
        font: inherit;
        font-size: 14px;
        font-weight: 600;
        border: 0;
        border-radius: 10px;
        padding: 9px 16px;
        cursor: pointer;
        background: var(--cobalt);
        color: #FFFFFF;
      }
      button.secondary {
        background: #F4F1EA;
        color: var(--ink);
        border: 1px solid var(--border);
      }
      button:disabled { opacity: 0.55; cursor: not-allowed; }
      .pill {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        padding: 3px 10px;
        border-radius: 999px;
        font-size: 13px;
        font-weight: 600;
        background: #EEF2FF;
        color: var(--cobalt);
      }
      .pill.ok { background: #ECFDF5; color: #047857; }
      .pill.warn { background: #FFF7ED; color: #C2410C; }
      .grid {
        display: grid;
        grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
        gap: 12px;
      }
      .stat {
        padding: 14px;
        border: 1px solid var(--border);
        border-radius: 12px;
        background: #FAF8F5;
      }
      .stat-val { font-size: 22px; font-weight: 700; margin-top: 4px; }
      .list { display: flex; flex-direction: column; gap: 10px; }
      .item {
        display: flex;
        flex-wrap: wrap;
        justify-content: space-between;
        align-items: center;
        gap: 10px;
        padding: 12px 14px;
        border: 1px solid var(--border);
        border-radius: 10px;
      }
      pre {
        margin: 0;
        padding: 12px;
        border-radius: 10px;
        background: #FAF8F5;
        border: 1px solid var(--border);
        overflow-x: auto;
        font-size: 13px;
      }
`;

export function buildSpaCrudFiles(slug, name) {
  const apiSpec = {
    version: '1',
    title: `${name} API`,
    description: 'Declarative CRUD API with optimistic concurrency (zero backend functions needed)',
    actions: [
      {
        name: 'list_items',
        title: 'List Items',
        description: 'List board items filtered by optional status',
        kind: 'list_rows',
        table: 'items',
        params: [
          { name: 'status', type: 'string', enum: ['open', 'done'], description: 'Filter status' },
          { name: 'q', type: 'string', description: 'Keyword search' },
          { name: 'limit', type: 'integer', default: 50 },
        ],
      },
      {
        name: 'create_item',
        title: 'Create Item',
        description: 'Add a new item to the collaborative board',
        kind: 'create_row',
        table: 'items',
        fixed: { status: 'open' },
        params: [
          { name: 'title', type: 'string', required: true, description: 'Item title' },
          { name: 'owner', type: 'string', description: 'Assignee name' },
        ],
      },
      {
        name: 'complete_item',
        title: 'Complete Item',
        description: 'Atomically transition an open item to done (409 on conflict)',
        kind: 'update_row',
        table: 'items',
        allow_expected_updated: true,
        expect: { status: 'open' },
        fixed: { status: 'done' },
        params: [{ name: 'id', type: 'string', required: true, description: 'Row ID' }],
      },
    ],
  };

  const manifest = {
    slug,
    name,
    description: `${name} — zero-function collaborative CRUD micro-app`,
    visibility: 'private',
    table_acl: { items: 'read_write' },
    api_spec: './toolbay.api.json',
  };

  const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>${escapeHtml(name)}</title>
    <style>${BASE_CSS}</style>
  </head>
  <body>
    <main class="shell">
      <div class="header">
        <div>
          <p class="eyebrow">ToolBay · SPA CRUD Template (L1 Zero-Function)</p>
          <h1>${escapeHtml(name)}</h1>
          <p>Backed by ToolBay.table, ToolBay.auth, and declarative toolbay.api.json.</p>
        </div>
        <div class="row">
          <button id="authBtn" class="secondary" type="button">Sign in</button>
          <a id="exportLink" href="#" target="_blank" rel="noopener noreferrer">
            <button class="secondary" type="button">Export CSV</button>
          </a>
        </div>
      </div>

      <section class="card">
        <form id="addForm" class="row">
          <input id="titleInput" placeholder="Add a task or request..." style="flex:1;min-width:220px" required />
          <input id="ownerInput" placeholder="Owner (optional)" style="width:160px" />
          <button type="submit">Add Item</button>
        </form>
      </section>

      <section class="card">
        <h2>Items (<span id="count">0</span>)</h2>
        <div id="itemsList" class="list"></div>
      </section>
    </main>

    <script>
      (async () => {
        const sdk = window.ToolBay;
        const table = sdk ? sdk.table('items') : null;
        const listEl = document.getElementById('itemsList');
        const countEl = document.getElementById('count');
        const authBtn = document.getElementById('authBtn');
        const exportLink = document.getElementById('exportLink');
        let user = null;

        if (table) exportLink.href = table.exportUrl('csv');

        async function refreshUser() {
          if (!sdk) return;
          user = await sdk.auth.getUser().catch(() => null);
          authBtn.textContent = user ? user.name + ' (Sign out)' : 'Sign in';
        }

        authBtn.addEventListener('click', async () => {
          if (!sdk) return;
          if (user) await sdk.auth.logout();
          else await sdk.auth.login();
          await refreshUser();
        });

        async function render() {
          const rows = table ? await table.list(100) : [];
          countEl.textContent = String(rows.length);
          listEl.innerHTML = '';
          if (rows.length === 0) {
            listEl.innerHTML = '<p>No items yet. Add one above.</p>';
            return;
          }
          for (const row of rows) {
            const d = row.data || {};
            const el = document.createElement('div');
            el.className = 'item';
            const left = document.createElement('div');
            left.innerHTML = '<strong></strong> <span class="pill ' + (d.status === 'done' ? 'ok' : '') + '"></span>';
            left.querySelector('strong').textContent = d.title || '(untitled)';
            left.querySelector('.pill').textContent = (d.status || 'open') + (d.owner ? ' · ' + d.owner : '');
            const actions = document.createElement('div');
            actions.className = 'row';
            const toggleBtn = document.createElement('button');
            toggleBtn.className = 'secondary';
            toggleBtn.type = 'button';
            toggleBtn.textContent = d.status === 'done' ? 'Reopen' : 'Done';
            toggleBtn.onclick = async () => {
              const next = d.status === 'done' ? 'open' : 'done';
              await table.update(row.id, { status: next });
              sdk.track('item_toggle', { status: next });
              await render();
            };
            const delBtn = document.createElement('button');
            delBtn.className = 'secondary';
            delBtn.type = 'button';
            delBtn.textContent = 'Delete';
            delBtn.onclick = async () => {
              await table.remove(row.id);
              await render();
            };
            actions.append(toggleBtn, delBtn);
            el.append(left, actions);
            listEl.appendChild(el);
          }
        }

        document.getElementById('addForm').addEventListener('submit', async (e) => {
          e.preventDefault();
          const title = document.getElementById('titleInput').value.trim();
          const owner = document.getElementById('ownerInput').value.trim() || (user ? user.name : '');
          if (!title || !table) return;
          await table.add({ title, owner, status: 'open' });
          sdk.track('item_create');
          document.getElementById('titleInput').value = '';
          await render();
        });

        await refreshUser();
        await render();
      })();
    </script>
  </body>
</html>
`;

  const readme = `# ${name}

Zero-function collaborative CRUD starter (\`spa-crud\`) powered by \`ToolBay.table\`, \`ToolBay.auth\`, and declarative \`toolbay.api.json\` (OpenAPI 3.1 + \`/mcp/${slug}\`).

## Deploy

\`\`\`bash
toolbay deploy ./index.html
toolbay api actions ${slug}
toolbay api mcp ${slug}
\`\`\`
`;

  return {
    'index.html': indexHtml,
    'toolbay.api.json': `${JSON.stringify(apiSpec, null, 2)}\n`,
    'toolbay.json': `${JSON.stringify(manifest, null, 2)}\n`,
    'README.md': readme,
  };
}

export function buildAiChatFiles(slug, name) {
  const fnScript = `// Request function: /_fn/${slug}/chat
// Two-stage streaming: QuickJS validates visitor & quota in ~15ms, then Go host streams SSE with 0 Wasm RAM.
const body = ctx.req.json() || {};
const messages = Array.isArray(body.messages) ? body.messages.slice(-20) : [];
if (messages.length === 0) {
  return { status: 400, json: { error: 'messages array is required' } };
}

const visitorId = (ctx.req.visitor && ctx.req.visitor.id) || 'anon';
const usageKey = 'usage:' + visitorId;
const current = (ctx.kv.get(usageKey) || { count: 0 });
ctx.kv.set(usageKey, { count: Number(current.count || 0) + 1, updated: ctx.time.nowISO() });

// Resolves workspace/platform LLM connection without exposing raw API keys to JS
const llm = ctx.conn('corp-llm');
return llm.proxyStream('/chat/completions', {
  method: 'POST',
  json: {
    model: body.model || llm.default_model || 'gpt-4o-mini',
    stream: true,
    messages,
  },
  idleTimeoutMs: 60000,
});
`;

  const manifest = {
    slug,
    name,
    description: `${name} — streaming AI assistant backed by /_fn + ctx.conn + zero-copy proxyStream`,
    visibility: 'private',
    functions: [
      {
        name: 'chat',
        route: '/chat',
        methods: ['POST'],
        auth_mode: 'visitor',
        script_file: './functions/chat.js',
        timeout_seconds: 15,
        memory_limit_mb: 32,
        rate_limit_rpm: 30,
        description: 'Visitor-authenticated streaming LLM proxy via ctx.conn("corp-llm")',
      },
    ],
  };

  const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>${escapeHtml(name)}</title>
    <style>${BASE_CSS}
      .chat-box { display: flex; flex-direction: column; gap: 12px; min-height: 300px; max-height: 55vh; overflow-y: auto; }
      .msg { padding: 12px 14px; border-radius: 12px; white-space: pre-wrap; max-width: 85%; }
      .msg.user { align-self: flex-end; background: #EEF2FF; color: var(--ink); }
      .msg.assistant { align-self: flex-start; background: #FAF8F5; border: 1px solid var(--border); }
    </style>
  </head>
  <body>
    <main class="shell">
      <div class="header">
        <div>
          <p class="eyebrow">ToolBay · Streaming AI Chat Template (L3 proxyStream)</p>
          <h1>${escapeHtml(name)}</h1>
          <p>Zero secret exposure: calls /_fn/chat via ToolBay.fn.stream for live SSE streaming.</p>
        </div>
        <button id="authBtn" class="secondary" type="button">Sign in</button>
      </div>

      <section class="card">
        <div id="chatBox" class="chat-box"></div>
      </section>

      <section class="card">
        <form id="chatForm" class="row">
          <input id="promptInput" placeholder="Ask anything..." style="flex:1;min-width:220px" required />
          <button id="sendBtn" type="submit">Send</button>
        </form>
      </section>
    </main>

    <script>
      (async () => {
        const sdk = window.ToolBay;
        const chatBox = document.getElementById('chatBox');
        const promptInput = document.getElementById('promptInput');
        const sendBtn = document.getElementById('sendBtn');
        const authBtn = document.getElementById('authBtn');
        let user = null;
        let messages = [];

        async function refreshUser() {
          if (!sdk) return;
          user = await sdk.auth.getUser().catch(() => null);
          authBtn.textContent = user ? user.name + ' (Sign out)' : 'Sign in to Chat';
        }

        authBtn.addEventListener('click', async () => {
          if (!sdk) return;
          if (user) await sdk.auth.logout();
          else await sdk.auth.login();
          await refreshUser();
        });

        function appendBubble(role, text) {
          const el = document.createElement('div');
          el.className = 'msg ' + role;
          el.textContent = text;
          chatBox.appendChild(el);
          chatBox.scrollTop = chatBox.scrollHeight;
          return el;
        }

        document.getElementById('chatForm').addEventListener('submit', async (e) => {
          e.preventDefault();
          const content = promptInput.value.trim();
          if (!content || !sdk) return;
          if (!user) {
            await sdk.auth.login();
            await refreshUser();
            if (!user) return;
          }
          promptInput.value = '';
          sendBtn.disabled = true;
          messages.push({ role: 'user', content });
          appendBubble('user', content);
          const assistantEl = appendBubble('assistant', '...');
          let acc = '';
          try {
            sdk.track('ai_chat_send');
            await sdk.fn.stream('/chat', {
              json: { messages },
              onEvent(ev) {
                if (!ev.data || ev.data === '[DONE]') return;
                try {
                  const parsed = JSON.parse(ev.data);
                  const delta = parsed.choices?.[0]?.delta?.content || parsed.delta?.text || '';
                  if (delta) {
                    acc += delta;
                    assistantEl.textContent = acc;
                    chatBox.scrollTop = chatBox.scrollHeight;
                  }
                } catch (_) {
                  acc += ev.data;
                  assistantEl.textContent = acc;
                }
              },
            });
            messages.push({ role: 'assistant', content: acc || '(empty response)' });
          } catch (err) {
            assistantEl.textContent = 'Error: ' + (err && err.message ? err.message : String(err));
          } finally {
            sendBtn.disabled = false;
          }
        });

        await refreshUser();
      })();
    </script>
  </body>
</html>
`;

  const readme = `# ${name}

Streaming AI assistant starter (\`ai-chat\`) powered by \`ToolBay.fn.stream\`, \`ctx.conn('corp-llm')\`, and Go-host zero-copy \`proxyStream\`.

## Setup & Deploy

1. Register an LLM provider connection once at workspace or platform scope (raw API keys never enter app code):

\`\`\`bash
toolbay conn add --name corp-llm --type llm_provider --scope workspace --workspace <ws-id> \\
  --url https://api.openai.com/v1 --api-key "<sk-...>" --model gpt-4o-mini --protocol openai_compatible
\`\`\`

2. Deploy app + sync \`functions/chat.js\` automatically from \`toolbay.json\`:

\`\`\`bash
toolbay deploy ./index.html
toolbay fn ls ${slug}
\`\`\`
`;

  return {
    'index.html': indexHtml,
    'functions/chat.js': fnScript,
    'toolbay.json': `${JSON.stringify(manifest, null, 2)}\n`,
    'README.md': readme,
  };
}

export function buildWebhookBotFiles(slug, name) {
  const fnScript = `// Public webhook receiver: POST /_fn/${slug}/hook
// Uses ctx.crypto HMAC-SHA256 verification with secret stored via AES-256-GCM.
const raw = ctx.req.text || '';
const payload = ctx.req.json() || {};

// Support URL verification challenge (e.g. Feishu event callback)
if (payload.type === 'url_verification' && payload.challenge) {
  return { status: 200, json: { challenge: payload.challenge } };
}

const secret = ctx.secret('webhook_secret');
const sigHeader = ctx.req.headers['x-signature-256'] || ctx.req.headers['x-toolbay-signature'] || '';
if (secret) {
  const expected = 'sha256=' + ctx.crypto.hmacSha256(secret, raw);
  if (!sigHeader || !ctx.crypto.timingSafeEqual(expected, sigHeader)) {
    ctx.log.warn('webhook signature mismatch');
    return { status: 401, json: { error: 'invalid signature' } };
  }
}

const eventName = String(
  ctx.req.headers['x-github-event'] ||
    ctx.req.headers['x-toolbay-event'] ||
    payload.event ||
    payload.type ||
    'webhook.received'
);
const row = ctx.table('webhook_events').add({
  event: eventName,
  request_id: ctx.crypto.randomUUID(),
  summary: JSON.stringify(payload).slice(0, 500),
  received_at: ctx.time.nowISO(),
});

const stats = ctx.kv.get('bot_stats') || { total: 0 };
ctx.kv.set('bot_stats', {
  total: Number(stats.total || 0) + 1,
  last_event: eventName,
  last_received_at: ctx.time.nowISO(),
});

return { status: 200, json: { ok: true, id: row.id, event: eventName } };
`;

  const manifest = {
    slug,
    name,
    description: `${name} — real-time HMAC-verified webhook bot and event console`,
    visibility: 'private',
    table_acl: { webhook_events: 'read_only' },
    kv_readonly: true,
    functions: [
      {
        name: 'webhook',
        route: '/hook',
        methods: ['POST'],
        auth_mode: 'public',
        script_file: './functions/webhook.js',
        timeout_seconds: 15,
        memory_limit_mb: 32,
        rate_limit_rpm: 120,
        description: 'HMAC-SHA256 verified inbound webhook endpoint',
      },
    ],
  };

  const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>${escapeHtml(name)}</title>
    <style>${BASE_CSS}</style>
  </head>
  <body>
    <main class="shell">
      <div class="header">
        <div>
          <p class="eyebrow">ToolBay · Webhook Bot Template (L3 ctx.crypto)</p>
          <h1>${escapeHtml(name)}</h1>
          <p>Receives real-time Feishu / GitHub / Jira webhooks at <code id="hookUrl">/_fn/${escapeHtml(slug)}/hook</code>.</p>
        </div>
        <button id="refreshBtn" class="secondary" type="button">Refresh</button>
      </div>

      <section class="card grid">
        <div class="stat">
          <div>Total Events</div>
          <div class="stat-val" id="statTotal">0</div>
        </div>
        <div class="stat">
          <div>Last Event</div>
          <div class="stat-val" id="statLast">-</div>
        </div>
      </section>

      <section class="card">
        <h2>Recent Deliveries</h2>
        <div id="eventsList" class="list"></div>
      </section>
    </main>

    <script>
      (async () => {
        const sdk = window.ToolBay;
        const hookUrlEl = document.getElementById('hookUrl');
        const listEl = document.getElementById('eventsList');
        const totalEl = document.getElementById('statTotal');
        const lastEl = document.getElementById('statLast');

        if (sdk && sdk.info().fnBase) {
          hookUrlEl.textContent = sdk.info().fnBase + '/hook';
        }

        async function load() {
          if (!sdk) return;
          const [stats, rows] = await Promise.all([
            sdk.kv.get('bot_stats'),
            sdk.table('webhook_events').list(50),
          ]);
          totalEl.textContent = String((stats && stats.total) || rows.length);
          lastEl.textContent = (stats && stats.last_event) || '-';
          listEl.innerHTML = '';
          if (rows.length === 0) {
            listEl.innerHTML = '<p>No webhook deliveries recorded yet.</p>';
            return;
          }
          for (const row of rows) {
            const d = row.data || {};
            const el = document.createElement('div');
            el.className = 'item';
            const head = document.createElement('div');
            head.innerHTML = '<span class="pill ok"></span> <small></small>';
            head.querySelector('.pill').textContent = d.event || 'event';
            head.querySelector('small').textContent = d.received_at || row.created || '';
            const pre = document.createElement('pre');
            pre.style.width = '100%';
            pre.textContent = d.summary || '';
            el.append(head, pre);
            listEl.appendChild(el);
          }
        }

        document.getElementById('refreshBtn').addEventListener('click', () => {
          if (sdk) sdk.track('webhook_console_refresh');
          load();
        });
        await load();
      })();
    </script>
  </body>
</html>
`;

  const readme = `# ${name}

Real-time HMAC-verified webhook bot (\`webhook-bot\`) using \`/_fn/${slug}/hook\` and \`ctx.crypto\`.

## Deploy & Configure Secret

\`\`\`bash
toolbay deploy ./index.html
toolbay fn ls ${slug}
toolbay fn update ${slug} <fn-id> --secret "webhook_secret=replace-with-strong-secret"
toolbay fn test ${slug} <fn-id> --method POST --data '{"type":"url_verification","challenge":"ok"}' --json
\`\`\`
`;

  return {
    'index.html': indexHtml,
    'functions/webhook.js': fnScript,
    'toolbay.json': `${JSON.stringify(manifest, null, 2)}\n`,
    'README.md': readme,
  };
}

export function buildMcpHubFiles(slug, name) {
  const fnScript = `// Remote MCP Hub Gateway helper: /_fn/${slug}/gateway/* & kind:"script" MCP action
const subpath = (ctx.req.params && ctx.req.params['*']) || '';
const groups = ctx.table('mcp_groups').query({ limit: 100 });

if (ctx.req.method === 'GET' && (!subpath || subpath === 'status')) {
  return {
    status: 200,
    json: {
      ok: true,
      groups: groups.rows.map((r) => ({ id: r.id, ...r.data })),
      checked_at: ctx.time.nowISO(),
    },
  };
}

// Script action or POST /gateway/call: forward a JSON-RPC call to a workspace upstream_mcp connection
const body = ctx.req.json() || {};
const connName = String(body.connection || 'corp-mcp').trim();
const upstream = ctx.conn(connName);
const rpcPayload = body.rpc || { jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} };
const res = upstream.request('', { method: 'POST', json: rpcPayload });
return {
  status: res.status || 200,
  json: {
    connection: upstream.name,
    status: res.status,
    result: res.json(),
  },
};
`;

  const apiSpec = {
    version: '1',
    title: `${name} MCP Hub`,
    description: 'Remote Streamable HTTP MCP gateway with grouped tool policies and script actions',
    mcp_gateway: {
      enabled: true,
      upstreams: [
        {
          name: 'corp',
          connection: 'corp-mcp',
          prefix: 'corp_',
          allow_tools: [],
          deny_tools: [],
          enabled: true,
        },
      ],
    },
    actions: [
      {
        name: 'list_mcp_groups',
        title: 'List MCP Tool Groups',
        description: 'Return configured MCP tool routing groups via gateway script',
        kind: 'script',
        function: 'gateway',
        read_only: true,
        params: [],
      },
    ],
  };

  const manifest = {
    slug,
    name,
    description: `${name} — remote Streamable HTTP MCP gateway & tool group console`,
    visibility: 'private',
    api_spec: './toolbay.api.json',
    functions: [
      {
        name: 'gateway',
        route: '/gateway/*',
        methods: ['GET', 'POST'],
        auth_mode: 'workspace',
        script_file: './functions/gateway.js',
        timeout_seconds: 20,
        memory_limit_mb: 32,
        rate_limit_rpm: 60,
        description: 'Workspace-scoped remote MCP gateway inspection & dispatch function',
      },
    ],
  };

  const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>${escapeHtml(name)}</title>
    <style>${BASE_CSS}</style>
  </head>
  <body>
    <main class="shell">
      <div class="header">
        <div>
          <p class="eyebrow">ToolBay · Remote MCP Hub Template (L3 Streamable HTTP)</p>
          <h1>${escapeHtml(name)}</h1>
          <p>Aggregate remote Streamable HTTP MCP servers and OpenAPI actions under <code>/mcp/${escapeHtml(slug)}</code>.</p>
        </div>
        <button id="checkBtn" class="secondary" type="button">Check Gateway</button>
      </div>

      <section class="card">
        <h2>Register Tool Group</h2>
        <form id="groupForm" class="row">
          <input id="groupName" placeholder="Group name (e.g. engineering)" required />
          <input id="connName" placeholder="Connection name (e.g. corp-mcp)" value="corp-mcp" required />
          <input id="prefixInput" placeholder="Tool prefix (e.g. corp_)" value="corp_" />
          <button type="submit">Add Group</button>
        </form>
      </section>

      <section class="card">
        <h2>Configured Groups</h2>
        <div id="groupsList" class="list"></div>
      </section>

      <section class="card">
        <h2>Gateway Probe Output</h2>
        <pre id="probeOut">Click "Check Gateway" to query /_fn/${escapeHtml(slug)}/gateway/status.</pre>
      </section>
    </main>

    <script>
      (async () => {
        const sdk = window.ToolBay;
        const table = sdk ? sdk.table('mcp_groups') : null;
        const listEl = document.getElementById('groupsList');
        const probeOut = document.getElementById('probeOut');

        async function render() {
          const rows = table ? await table.list(100) : [];
          listEl.innerHTML = '';
          if (rows.length === 0) {
            listEl.innerHTML = '<p>No groups configured yet.</p>';
            return;
          }
          for (const row of rows) {
            const d = row.data || {};
            const el = document.createElement('div');
            el.className = 'item';
            const left = document.createElement('div');
            left.innerHTML = '<strong></strong> <span class="pill"></span>';
            left.querySelector('strong').textContent = d.name || '-';
            left.querySelector('.pill').textContent = 'conn=' + (d.connection || '-') + ' prefix=' + (d.prefix || '');
            const rm = document.createElement('button');
            rm.className = 'secondary';
            rm.type = 'button';
            rm.textContent = 'Remove';
            rm.onclick = async () => {
              await table.remove(row.id);
              await render();
            };
            el.append(left, rm);
            listEl.appendChild(el);
          }
        }

        document.getElementById('groupForm').addEventListener('submit', async (e) => {
          e.preventDefault();
          if (!table) return;
          await table.add({
            name: document.getElementById('groupName').value.trim(),
            connection: document.getElementById('connName').value.trim(),
            prefix: document.getElementById('prefixInput').value.trim(),
          });
          sdk.track('mcp_group_add');
          document.getElementById('groupName').value = '';
          await render();
        });

        document.getElementById('checkBtn').addEventListener('click', async () => {
          if (!sdk) return;
          probeOut.textContent = 'Querying...';
          try {
            const data = await sdk.fn.call('/gateway/status', { method: 'GET' });
            probeOut.textContent = JSON.stringify(data, null, 2);
          } catch (err) {
            probeOut.textContent = 'Error: ' + (err && err.message ? err.message : String(err));
          }
        });

        await render();
      })();
    </script>
  </body>
</html>
`;

  const readme = `# ${name}

Remote Streamable HTTP MCP Hub starter (\`mcp-hub\`) combining \`mcp_gateway\`, \`kind: "script"\` actions, and \`ctx.conn\` (\`upstream_mcp\`).

## Setup & Deploy

1. Register an upstream Streamable HTTP MCP connection (remote server or external Tier-2 stdio MCPHub bridge):

\`\`\`bash
toolbay conn add --name corp-mcp --type upstream_mcp --scope workspace --workspace <ws-id> \\
  --url https://mcp.corp.example.com/mcp --auth-type bearer --bearer-token "<token>"
\`\`\`

2. Deploy app, API spec, and gateway function:

\`\`\`bash
toolbay deploy ./index.html
toolbay api mcp ${slug}
\`\`\`
`;

  return {
    'index.html': indexHtml,
    'functions/gateway.js': fnScript,
    'toolbay.api.json': `${JSON.stringify(apiSpec, null, 2)}\n`,
    'toolbay.json': `${JSON.stringify(manifest, null, 2)}\n`,
    'README.md': readme,
  };
}

export function buildSyncDashboardFiles(slug, name) {
  const jobScript = `// Scheduled sync script (Wasm/QuickJS via toolbay job add)
// Fetch upstream status via ctx.conn('corp-api') or ctx.http.get(...) and write to ToolBay tables.
const api = ctx.conn('corp-api');
const res = api.request('/status', { method: 'GET' });
const data = res.json() || {};
const items = Array.isArray(data.items) ? data.items : [{ name: 'upstream', state: res.ok ? 'healthy' : 'degraded' }];

for (const item of items.slice(0, 50)) {
  ctx.table('sync_records').add({
    source: item.name || 'upstream',
    state: item.state || 'ok',
    synced_at: ctx.time.nowISO(),
  });
}

ctx.kv.set('sync_status', {
  last_sync_at: ctx.time.nowISO(),
  count: items.length,
  ok: Boolean(res.ok),
});

return { synced: items.length, ok: Boolean(res.ok) };
`;

  const workflowScript = `// Durable workflow (Phase 4): zero idle RAM during sleep and human approval waits.
const snapshot = step.run('capture_snapshot', () => {
  return ctx.kv.get('sync_status') || { count: 0, ok: true };
});

// Durable sleep (persisted to SQLite; Wasm instance released immediately)
step.sleep('grace_window', 60 * 1000);

// Wait up to 24h for external approval via: toolbay wf signal ${slug} --event sync:approve --payload '{"approved":true}'
const approval = step.waitForEvent('human_approval', 'sync:approve', 24 * 60 * 60 * 1000);

const finalState = step.run('record_outcome', () => {
  const outcome = {
    approved: Boolean(approval && approval.approved),
    snapshot,
    decided_at: ctx.time.nowISO(),
  };
  ctx.kv.set('last_approval', outcome);
  return outcome;
});

return finalState;
`;

  const manifest = {
    slug,
    name,
    description: `${name} — scheduled sync dashboard with durable approval workflow`,
    visibility: 'private',
    table_acl: { sync_records: 'read_only' },
    kv_readonly: true,
    workflows: [
      {
        name: 'sync-approval',
        script_file: './workflows/approval.js',
        timeout_seconds: 30,
        memory_limit_mb: 32,
        description: 'Durable post-sync review workflow with sleep and event signal resume',
      },
    ],
  };

  const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>${escapeHtml(name)}</title>
    <style>${BASE_CSS}</style>
  </head>
  <body>
    <main class="shell">
      <div class="header">
        <div>
          <p class="eyebrow">ToolBay · Sync Dashboard Template (L2 Jobs + L4 Workflows)</p>
          <h1>${escapeHtml(name)}</h1>
          <p>Visualizes scheduled sync runs, failure notifications, and durable workflow approvals.</p>
        </div>
        <div class="row">
          <button id="refreshBtn" class="secondary" type="button">Refresh</button>
          <a id="exportLink" href="#" target="_blank" rel="noopener noreferrer">
            <button class="secondary" type="button">Export CSV</button>
          </a>
        </div>
      </div>

      <section class="card grid">
        <div class="stat">
          <div>Sync State</div>
          <div class="stat-val" id="syncOk">-</div>
        </div>
        <div class="stat">
          <div>Last Sync</div>
          <div class="stat-val" id="lastSync" style="font-size:15px">-</div>
        </div>
        <div class="stat">
          <div>Records</div>
          <div class="stat-val" id="recCount">0</div>
        </div>
      </section>

      <section class="card">
        <h2>Synced Records</h2>
        <div id="recordsList" class="list"></div>
      </section>
    </main>

    <script>
      (async () => {
        const sdk = window.ToolBay;
        const table = sdk ? sdk.table('sync_records') : null;
        if (table) document.getElementById('exportLink').href = table.exportUrl('csv');

        async function load() {
          if (!sdk) return;
          const [status, rows] = await Promise.all([
            sdk.kv.get('sync_status'),
            table.list(100),
          ]);
          document.getElementById('syncOk').textContent = status ? (status.ok ? 'Healthy' : 'Degraded') : 'Pending';
          document.getElementById('lastSync').textContent = (status && status.last_sync_at) || '-';
          document.getElementById('recCount').textContent = String(rows.length);
          const listEl = document.getElementById('recordsList');
          listEl.innerHTML = '';
          if (rows.length === 0) {
            listEl.innerHTML = '<p>No sync records yet. Register jobs/sync.js with toolbay job add.</p>';
            return;
          }
          for (const row of rows) {
            const d = row.data || {};
            const el = document.createElement('div');
            el.className = 'item';
            el.innerHTML = '<strong></strong><span class="pill ' + (d.state === 'healthy' || d.state === 'ok' ? 'ok' : 'warn') + '"></span>';
            el.querySelector('strong').textContent = (d.source || '-') + ' · ' + (d.synced_at || row.created || '');
            el.querySelector('.pill').textContent = d.state || 'ok';
            listEl.appendChild(el);
          }
        }

        document.getElementById('refreshBtn').addEventListener('click', () => {
          if (sdk) sdk.track('sync_dashboard_refresh');
          load();
        });
        await load();
      })();
    </script>
  </body>
</html>
`;

  const readme = `# ${name}

Scheduled sync dashboard + durable workflow starter (\`sync-dashboard\`).

## Deploy & Wire Automation

\`\`\`bash
# 1. Deploy UI and sync durable workflow from toolbay.json
toolbay deploy ./index.html

# 2. Register external HTTP connection + scheduled sync job + failure alert
toolbay conn add --name corp-api --type external_http --scope workspace --workspace <ws-id> \\
  --url https://api.corp.example.com --auth-type bearer --bearer-token "<token>"
toolbay job add ${slug} --name "Sync Upstream" --cron "*/15 * * * *" --script ./jobs/sync.js
toolbay notify add ${slug} --name "Sync Alerts" --conn <feishu-conn-id> \\
  --events job.failed --format text --title "Sync failed" --body "{{app.name}}: {{trigger.event}}"

# 3. Trigger & signal durable approval workflow
toolbay wf ls ${slug}
toolbay wf run ${slug} <wf-id> --json
toolbay wf signal ${slug} --event sync:approve --payload '{"approved":true}' --json
\`\`\`
`;

  return {
    'index.html': indexHtml,
    'jobs/sync.js': jobScript,
    'workflows/approval.js': workflowScript,
    'toolbay.json': `${JSON.stringify(manifest, null, 2)}\n`,
    'README.md': readme,
  };
}

export const GOLDEN_TEMPLATE_BUILDERS = Object.freeze({
  'spa-crud': buildSpaCrudFiles,
  'ai-chat': buildAiChatFiles,
  'webhook-bot': buildWebhookBotFiles,
  'mcp-hub': buildMcpHubFiles,
  'sync-dashboard': buildSyncDashboardFiles,
});

export const VALID_INIT_TEMPLATES = Object.freeze([
  'react',
  'html',
  'spa-crud',
  'ai-chat',
  'webhook-bot',
  'mcp-hub',
  'sync-dashboard',
]);
