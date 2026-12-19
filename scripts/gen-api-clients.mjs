#!/usr/bin/env node
// Zero-dependency OpenAPI 3.1 -> TypeScript & CLI ESM client contract generator.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const rootDir = path.resolve(__dirname, '..');
const specPath = path.join(rootDir, 'openapi.v2.json');
const spec = JSON.parse(fs.readFileSync(specPath, 'utf8'));

const operations = [];
for (const [routePath, methodsObj] of Object.entries(spec.paths || {}).sort(([a], [b]) => a.localeCompare(b))) {
  for (const [method, op] of Object.entries(methodsObj).sort(([a], [b]) => a.localeCompare(b))) {
    if (!op || !op.operationId) continue;
    const pathParams = (op.parameters || []).filter((p) => p.in === 'path').map((p) => p.name);
    const queryParams = (op.parameters || []).filter((p) => p.in === 'query').map((p) => ({ name: p.name, type: p.schema?.type || 'string' }));
    operations.push({
      id: op.operationId,
      method: method.toUpperCase(),
      path: routePath,
      summary: op.summary || '',
      pathParams,
      queryParams,
      hasBody: Boolean(op.requestBody),
    });
  }
}
operations.sort((a, b) => a.id.localeCompare(b.id));

function buildPathExpr(routePath) {
  const template = routePath.replace(/\{([^}]+)\}/g, (_, name) => '${encodeURIComponent(String(params.' + name + '))}');
  return '`' + template + '`';
}

// 1. Generate web/src/api.gen.ts
const tsLines = [
  '// Code generated from openapi.v2.json by scripts/gen-api-clients.mjs. DO NOT EDIT.',
  `export const OPENAPI_V2_VERSION = ${JSON.stringify(spec.info?.version || '2.0.0')} as const;`,
  '',
  'export type GeneratedRequester = <T = unknown>(path: string, init?: RequestInit) => Promise<T>;',
  '',
  'export const API_V2_OPERATIONS = {',
  ...operations.map(
    (o) => `  ${o.id}: { method: ${JSON.stringify(o.method)} as const, path: ${JSON.stringify(o.path)} as const },`
  ),
  '} as const;',
  '',
  'export type ApiV2OperationId = keyof typeof API_V2_OPERATIONS;',
  '',
  'function buildQuery(query?: Record<string, string | number | boolean | undefined>): string {',
  '  if (!query) return \'\';',
  '  const sp = new URLSearchParams();',
  '  for (const [k, v] of Object.entries(query)) {',
  '    if (v !== undefined && v !== null && String(v) !== \'\') sp.set(k, String(v));',
  '  }',
  '  const s = sp.toString();',
  '  return s ? `?${s}` : \'\';',
  '}',
  '',
  'export function createGeneratedApiClient(request: GeneratedRequester) {',
  '  return {',
];

for (const o of operations) {
  const argParts = [];
  if (o.pathParams.length > 0) {
    const fields = o.pathParams.map((p) => `${p}: string | number`).join('; ');
    argParts.push(`params: { ${fields} }`);
  }
  if (o.hasBody) {
    argParts.push('body: Record<string, unknown>');
  }
  if (o.queryParams.length > 0) {
    const qFields = o.queryParams.map((q) => `${q.name}?: ${q.type === 'integer' ? 'number' : q.type === 'boolean' ? 'boolean' : 'string'}`).join('; ');
    argParts.push(`query?: { ${qFields} }`);
  }
  const pathExpr = o.pathParams.length > 0 ? buildPathExpr(o.path) : JSON.stringify(o.path);
  const urlExpr = o.queryParams.length > 0 ? `${pathExpr} + buildQuery(query)` : pathExpr;
  const initParts = [`method: ${JSON.stringify(o.method)}`];
  if (o.hasBody) initParts.push('body: JSON.stringify(body)');
  tsLines.push(`    ${o.id}: <T = unknown>(${argParts.join(', ')}) => request<T>(${urlExpr}, { ${initParts.join(', ')} }),`);
}
tsLines.push('  };', '}', '');
fs.writeFileSync(path.join(rootDir, 'web', 'src', 'api.gen.ts'), tsLines.join('\n'));

// 2. Generate cli/src/api.gen.mjs
const mjsLines = [
  '// Code generated from openapi.v2.json by scripts/gen-api-clients.mjs. DO NOT EDIT.',
  `export const OPENAPI_V2_VERSION = ${JSON.stringify(spec.info?.version || '2.0.0')};`,
  '',
  'export const API_V2_OPERATIONS = Object.freeze({',
  ...operations.map(
    (o) => `  ${o.id}: Object.freeze({ method: ${JSON.stringify(o.method)}, path: ${JSON.stringify(o.path)} }),`
  ),
  '});',
  '',
  'function buildQuery(query) {',
  '  if (!query || typeof query !== \'object\') return \'\';',
  '  const sp = new URLSearchParams();',
  '  for (const [k, v] of Object.entries(query)) {',
  '    if (v !== undefined && v !== null && String(v) !== \'\') sp.set(k, String(v));',
  '  }',
  '  const s = sp.toString();',
  '  return s ? `?${s}` : \'\';',
  '}',
  '',
  'export function createGeneratedCLIMethods(requestFn) {',
  '  return {',
];

for (const o of operations) {
  const argParts = [];
  if (o.pathParams.length > 0) argParts.push('params');
  if (o.hasBody) argParts.push('body');
  if (o.queryParams.length > 0) argParts.push('query');
  const pathExpr = o.pathParams.length > 0 ? buildPathExpr(o.path) : JSON.stringify(o.path);
  const urlExpr = o.queryParams.length > 0 ? `${pathExpr} + buildQuery(query)` : pathExpr;
  const initParts = [`method: ${JSON.stringify(o.method)}`];
  if (o.hasBody) initParts.push('body: JSON.stringify(body)');
  mjsLines.push(`    ${o.id}(${argParts.join(', ')}) { return requestFn(${urlExpr}, { ${initParts.join(', ')} }); },`);
}
mjsLines.push('  };', '}', '');
fs.writeFileSync(path.join(rootDir, 'cli', 'src', 'api.gen.mjs'), mjsLines.join('\n'));

console.log(`Generated web/src/api.gen.ts and cli/src/api.gen.mjs (${operations.length} operations from openapi.v2.json)`);
