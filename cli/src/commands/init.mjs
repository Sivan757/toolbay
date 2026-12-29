import fs from 'node:fs/promises';
import path from 'node:path';
import { outJSON } from '../args.mjs';
import { GOLDEN_TEMPLATE_BUILDERS, VALID_INIT_TEMPLATES } from '../templates.mjs';

const SLUG_RE = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

function toTitle(slug) {
  return slug
    .split('-')
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

const TOOLBAY_DTS = `export interface ToolBayLifecycle {
  status: 'active' | 'archived' | 'sunsetting' | 'offline';
  sunsetAt?: string;
  notice?: string;
  redirectUrl?: string;
  allowRemix?: boolean;
  backupUrl?: string;
}

export interface ToolBayInfo {
  slug: string;
  toolName: string;
  version: number;
  readOnly: boolean;
  kvReadOnly: boolean;
  tableAcl: Record<string, 'read_write' | 'append_only' | 'read_only'>;
  preview: boolean;
  apiBase: string;
  fnBase: string;
  blobsBase: string;
  proxyBase: string;
  proxyAllow: string[];
  pwa: Record<string, unknown> | null;
  lifecycle: ToolBayLifecycle;
}

export interface ToolBayKVEntry<T = unknown> {
  id: string;
  key: string;
  value: T;
  updated_by?: string;
  updated?: string;
}

export interface ToolBayRow<T = Record<string, unknown>> {
  id: string;
  table_name: string;
  data: T;
  created: string;
  updated: string;
}

export interface ToolBayTableClient<T = Record<string, unknown>> {
  list(limit?: number): Promise<ToolBayRow<T>[]>;
  add(data: T): Promise<ToolBayRow<T>>;
  update(id: string, patch: Partial<T>): Promise<ToolBayRow<T>>;
  remove(id: string): Promise<{ deleted: true }>;
  clear(): Promise<{ deleted: boolean; count?: number }>;
  exportUrl(format?: 'csv' | 'json'): string;
}

export interface ToolBayUser {
  id: string;
  name: string;
  handle: string;
  avatar?: string;
}

export interface ToolBayAuthGetUserOptions {
  /** Set to false to skip silent One Tap probing when signed out. */
  prompt?: boolean;
  /** Set to false to require clicking continue even if previously authorized. */
  autoSelect?: boolean;
  scopes?: Array<'id' | 'profile'>;
}

export interface ToolBayAuthPromptOptions {
  scopes?: Array<'id' | 'profile'>;
  prompt?: 'auto' | 'consent';
  autoSelect?: boolean;
  showWhenSignedOut?: boolean;
  force?: boolean;
}

export interface ToolBayAuthLoginOptions {
  scopes?: Array<'id' | 'profile'>;
  prompt?: 'auto' | 'consent';
  mode?: 'onetap' | 'popup' | 'redirect';
}

export interface ToolBayFeedbackPayload {
  kind: 'bug' | 'idea' | 'praise' | 'other';
  rating?: number;
  content: string;
  contact?: string;
}

export interface ToolBayBlobUploadOptions {
  packageId: string;
  version: string;
  changelog?: string;
  description?: string;
}

export interface ToolBayFnCallOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  query?: Record<string, string | number | boolean>;
  json?: unknown;
  body?: BodyInit | null;
  headers?: Record<string, string>;
  signal?: AbortSignal;
}

export interface ToolBayFnStreamEvent {
  event: string;
  data: string;
  id?: string;
}

export interface ToolBayFnStreamOptions extends ToolBayFnCallOptions {
  onChunk?: (chunk: string) => void;
  onEvent?: (ev: ToolBayFnStreamEvent) => void;
  onDone?: () => void;
}

export interface ToolBayFnStreamHandle {
  response: Response;
  reader: ReadableStreamDefaultReader<Uint8Array> | null;
  events(): AsyncGenerator<ToolBayFnStreamEvent, void, unknown>;
  text(): Promise<string>;
}

export interface ToolBaySDK {
  info(): ToolBayInfo;
  track(eventName: string, props?: Record<string, unknown>): Promise<unknown>;
  feedback(payload: ToolBayFeedbackPayload): Promise<unknown>;
  fn: {
    call<T = unknown>(route: string, opts?: ToolBayFnCallOptions): Promise<T>;
    stream(route: string, opts?: ToolBayFnStreamOptions): Promise<ToolBayFnStreamHandle>;
  };
  kv: {
    list<T = unknown>(): Promise<ToolBayKVEntry<T>[]>;
    get<T = unknown>(key: string): Promise<T | null>;
    set<T = unknown>(key: string, value: T): Promise<T>;
    del(key: string): Promise<{ deleted: true }>;
  };
  table<T = Record<string, unknown>>(tableName: string): ToolBayTableClient<T>;
  auth: {
    getUser(opts?: ToolBayAuthGetUserOptions): Promise<ToolBayUser | null>;
    prompt(opts?: ToolBayAuthPromptOptions): Promise<ToolBayUser | null>;
    login(opts?: ToolBayAuthLoginOptions): Promise<ToolBayUser | null>;
    dismissPrompt(): void;
    onChange(cb: (user: ToolBayUser | null) => void): () => void;
    logout(): Promise<unknown>;
  };
  blobs: {
    upload(file: File | Blob, opts: ToolBayBlobUploadOptions): Promise<unknown>;
    list(): Promise<unknown[]>;
    versions(packageId: string): Promise<unknown>;
    remove(packageId: string, version: string): Promise<unknown>;
  };
  proxy: {
    githubRepo(owner: string, repo: string, subPath?: string): Promise<unknown>;
  };
  pwa: {
    isStandalone(): boolean;
    canInstall(): boolean;
    promptInstall(): Promise<{ outcome: 'accepted' | 'dismissed' | 'unavailable' }>;
    onInstallable(cb: (ready: boolean) => void): () => void;
  };
}

declare global {
  interface Window {
    ToolBay?: ToolBaySDK;
  }
}

export {};
`;

function buildReactFiles(slug, name) {
  const manifest = JSON.stringify(
    {
      slug,
      name,
      description: `${name} micro-app hosted on ToolBay`,
      visibility: 'private',
    },
    null,
    2
  );

  const packageJson = JSON.stringify(
    {
      name: slug,
      private: true,
      version: '0.1.0',
      type: 'module',
      scripts: {
        dev: 'vite',
        build: 'vite build',
        preview: 'vite preview',
        deploy: 'vite build && toolbay deploy ./dist',
      },
      dependencies: {
        'lucide-react': '^0.475.0',
        react: '^19.0.0',
        'react-dom': '^19.0.0',
      },
      devDependencies: {
        '@tailwindcss/vite': '^4.0.0',
        '@types/react': '^19.0.0',
        '@types/react-dom': '^19.0.0',
        '@vitejs/plugin-react': '^4.3.4',
        tailwindcss: '^4.0.0',
        typescript: '^5.7.2',
        vite: '^6.0.0',
      },
    },
    null,
    2
  );

  const tsconfig = JSON.stringify(
    {
      compilerOptions: {
        target: 'ES2022',
        lib: ['ES2022', 'DOM', 'DOM.Iterable'],
        module: 'ESNext',
        skipLibCheck: true,
        moduleResolution: 'bundler',
        allowImportingTsExtensions: true,
        isolatedModules: true,
        moduleDetection: 'force',
        noEmit: true,
        jsx: 'react-jsx',
        strict: true,
      },
      include: ['src'],
    },
    null,
    2
  );

  const viteConfig = `import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  base: './',
  plugins: [react(), tailwindcss()],
});
`;

  const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>${escapeHtml(name)}</title>
  </head>
  <body class="bg-[#FAF8F5] text-[#171615] antialiased">
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
`;

  const mainTsx = `import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './index.css';
import { App } from './App';

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
`;

  const indexCss = `@import "tailwindcss";

:root {
  color-scheme: light;
}

body {
  margin: 0;
  min-height: 100vh;
  font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}
`;

  const appTsx = `import { useEffect, useState } from 'react';
import { Check, Plus, RefreshCw } from 'lucide-react';

interface CounterState {
  count: number;
}

const KEY = 'demo_counter';

export function App() {
  const [count, setCount] = useState(0);
  const [ready, setReady] = useState(false);
  const [saving, setSaving] = useState(false);
  const sdk = window.ToolBay;

  useEffect(() => {
    let active = true;
    async function load() {
      if (!sdk) {
        setReady(true);
        return;
      }
      try {
        const stored = await sdk.kv.get<CounterState>(KEY);
        if (active && stored && typeof stored.count === 'number') {
          setCount(stored.count);
        }
      } finally {
        if (active) setReady(true);
      }
    }
    load();
    return () => {
      active = false;
    };
  }, [sdk]);

  async function increment() {
    const next = count + 1;
    setCount(next);
    if (!sdk) return;
    setSaving(true);
    try {
      await sdk.kv.set<CounterState>(KEY, { count: next });
      sdk.track('counter_increment', { value: next });
    } finally {
      setSaving(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-screen max-w-2xl flex-col justify-center px-6 py-16">
      <div className="rounded-2xl border border-[#E8E4DC] bg-white p-8 shadow-sm">
        <p className="text-xs font-medium uppercase tracking-wider text-[#2347E5]">
          {sdk ? \`ToolBay · v\${sdk.info().version}\` : 'Local Vite Preview'}
        </p>
        <h1 className="mt-2 text-2xl font-semibold tracking-tight text-[#171615]">${escapeJsx(name)}</h1>
        <p className="mt-2 text-sm text-[#5C5852]">
          React 19 + Vite + Tailwind starter bundled locally with zero external CDN requests.
        </p>

        <div className="mt-8 flex items-center gap-4">
          <button
            type="button"
            onClick={increment}
            disabled={!ready || saving}
            className="inline-flex items-center gap-2 rounded-xl bg-[#2347E5] px-4 py-2.5 text-sm font-medium text-white transition hover:bg-[#1B39C4] disabled:opacity-60"
          >
            {saving ? <RefreshCw className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
            Count: {count}
          </button>
          <span className="inline-flex items-center gap-1.5 text-xs text-[#10B981]">
            <Check className="h-3.5 w-3.5" />
            {sdk ? 'Synced via ToolBay.kv' : 'Local state only'}
          </span>
        </div>
      </div>
    </main>
  );
}
`;

  const gitignore = `node_modules
dist
.DS_Store
`;

  const readme = `# ${name}

ToolBay micro-app scaffolded with Vite, React 19, Tailwind CSS, and Lucide.

## Development

\`\`\`bash
npm install
npm run dev
\`\`\`

## Build & Deploy

\`\`\`bash
npm run build
toolbay deploy ./dist
\`\`\`

\`toolbay.json\` is optional and provides default deploy metadata (\`slug\`, \`name\`, \`description\`, \`visibility\`). Explicit CLI flags always override it.
`;

  return {
    '.gitignore': gitignore,
    'package.json': `${packageJson}\n`,
    'tsconfig.json': `${tsconfig}\n`,
    'vite.config.ts': viteConfig,
    'index.html': indexHtml,
    'toolbay.json': `${manifest}\n`,
    'README.md': readme,
    'src/main.tsx': mainTsx,
    'src/index.css': indexCss,
    'src/App.tsx': appTsx,
    'src/toolbay.d.ts': TOOLBAY_DTS,
  };
}

function buildHtmlFiles(slug, name) {
  const manifest = JSON.stringify(
    {
      slug,
      name,
      description: `${name} micro-app hosted on ToolBay`,
      visibility: 'private',
    },
    null,
    2
  );

  const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>${escapeHtml(name)}</title>
    <style>
      :root { color-scheme: light; }
      * { box-sizing: border-box; }
      body {
        margin: 0;
        min-height: 100vh;
        display: grid;
        place-items: center;
        padding: 24px;
        background: #FAF8F5;
        color: #171615;
        font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      }
      .card {
        width: 100%;
        max-width: 560px;
        background: #FFFFFF;
        border: 1px solid #E8E4DC;
        border-radius: 16px;
        padding: 32px;
      }
      .eyebrow {
        margin: 0;
        font-size: 12px;
        font-weight: 600;
        letter-spacing: 0.06em;
        text-transform: uppercase;
        color: #2347E5;
      }
      h1 { margin: 8px 0 0; font-size: 24px; }
      p { margin: 10px 0 0; font-size: 14px; line-height: 1.6; color: #5C5852; }
      button {
        margin-top: 24px;
        border: 0;
        border-radius: 10px;
        background: #2347E5;
        color: #FFFFFF;
        font-size: 14px;
        font-weight: 600;
        padding: 10px 18px;
        cursor: pointer;
      }
    </style>
  </head>
  <body>
    <main class="card">
      <p class="eyebrow" id="meta">ToolBay Micro-App</p>
      <h1>${escapeHtml(name)}</h1>
      <p>Single-file HTML starter with zero external dependencies and built-in ToolBay SDK persistence.</p>
      <button id="counter" type="button">Count: 0</button>
    </main>
    <script>
      (async () => {
        const sdk = window.ToolBay;
        const btn = document.getElementById('counter');
        const meta = document.getElementById('meta');
        let count = 0;

        if (sdk) {
          const info = sdk.info();
          meta.textContent = 'ToolBay · v' + info.version;
          const saved = await sdk.kv.get('demo_counter');
          if (saved && typeof saved.count === 'number') {
            count = saved.count;
          }
        }
        btn.textContent = 'Count: ' + count;

        btn.addEventListener('click', async () => {
          count += 1;
          btn.textContent = 'Count: ' + count;
          if (sdk) {
            await sdk.kv.set('demo_counter', { count });
            sdk.track('counter_increment', { value: count });
          }
        });
      })();
    </script>
  </body>
</html>
`;

  const readme = `# ${name}

Single-file ToolBay micro-app.

## Deploy

\`\`\`bash
toolbay deploy ./index.html
\`\`\`

\`toolbay.json\` is optional and provides default deploy metadata (\`slug\`, \`name\`, \`description\`, \`visibility\`). Explicit CLI flags always override it.
`;

  return {
    'index.html': indexHtml,
    'toolbay.json': `${manifest}\n`,
    'README.md': readme,
  };
}

function escapeHtml(raw) {
  return String(raw)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function escapeJsx(raw) {
  return String(raw)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('{', '&#123;')
    .replaceAll('}', '&#125;');
}

async function assertEmptyTargetDir(dirPath) {
  let st = null;
  try {
    st = await fs.stat(dirPath);
  } catch (err) {
    if (err && err.code === 'ENOENT') return;
    throw err;
  }
  if (!st.isDirectory()) {
    throw new Error(`Target path exists and is not a directory: ${dirPath}`);
  }
  const entries = await fs.readdir(dirPath);
  if (entries.length > 0) {
    throw new Error(`Target directory is not empty: ${dirPath}`);
  }
}

async function handle_init({ positionals, flags }) {
  const slug = String(positionals[1] || '').trim().toLowerCase();
  if (!slug || !SLUG_RE.test(slug)) {
    throw new Error(
      `Usage: toolbay init <slug> [--template ${VALID_INIT_TEMPLATES.join('|')}] [--dir <path>] [--name <title>] [--json]`
    );
  }

  const template = typeof flags.template === 'string' ? flags.template.trim().toLowerCase() : 'react';
  if (!VALID_INIT_TEMPLATES.includes(template)) {
    throw new Error(`Invalid --template "${template}". Must be one of: ${VALID_INIT_TEMPLATES.join(', ')}`);
  }

  if (flags.dir === true) {
    throw new Error('--dir requires a directory path');
  }
  const targetDir = path.resolve(
    typeof flags.dir === 'string' && flags.dir.trim() ? flags.dir.trim() : slug
  );

  if (flags.name === true) {
    throw new Error('--name requires a title string');
  }
  const name = typeof flags.name === 'string' && flags.name.trim() ? flags.name.trim() : toTitle(slug);

  await assertEmptyTargetDir(targetDir);

  let files;
  if (template === 'html') {
    files = buildHtmlFiles(slug, name);
  } else if (template === 'react') {
    files = buildReactFiles(slug, name);
  } else {
    files = GOLDEN_TEMPLATE_BUILDERS[template](slug, name);
  }
  const written = [];
  for (const [relPath, content] of Object.entries(files)) {
    const dest = path.join(targetDir, relPath);
    await fs.mkdir(path.dirname(dest), { recursive: true });
    await fs.writeFile(dest, content, 'utf8');
    written.push(relPath);
  }
  written.sort();

  const deployCommand =
    template === 'react' ? 'npm run build && toolbay deploy ./dist' : 'toolbay deploy ./index.html';

  if (flags.json) {
    outJSON({
      slug,
      name,
      template,
      dir: targetDir,
      files: written,
      deploy_command: deployCommand,
    });
    return;
  }

  console.log(`Initialized ${template} project "${name}" (${slug}) in ${targetDir}`);
  console.log(`Files (${written.length}): ${written.join(', ')}`);
  console.log('');
  console.log('Next steps:');
  console.log(`  cd ${path.relative(process.cwd(), targetDir) || '.'}`);
  if (template === 'react') {
    console.log('  npm install');
    console.log('  npm run dev');
  }
  console.log(`  ${deployCommand}`);
}

export const initCommands = {
  init: handle_init,
};
