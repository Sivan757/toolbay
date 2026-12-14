import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';
import { defineConfig, type Plugin, type ResolvedConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

const PRECOMPRESS_EXTENSIONS = new Set(['.js', '.css', '.html', '.svg', '.json', '.webmanifest']);
const MIN_PRECOMPRESS_BYTES = 512;

function walkFiles(dir: string): string[] {
  if (!fs.existsSync(dir)) return [];
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  const files: string[] = [];
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      files.push(...walkFiles(full));
    } else if (entry.isFile()) {
      files.push(full);
    }
  }
  return files;
}

function precompressStaticAssets(): Plugin {
  let outDir = '';
  return {
    name: 'toolbay-precompress-static-assets',
    apply: 'build',
    configResolved(resolved: ResolvedConfig) {
      outDir = path.resolve(resolved.root, resolved.build.outDir);
    },
    closeBundle() {
      if (!outDir) return;
      for (const filePath of walkFiles(outDir)) {
        const ext = path.extname(filePath).toLowerCase();
        if (!PRECOMPRESS_EXTENSIONS.has(ext)) continue;
        const stat = fs.statSync(filePath);
        if (stat.size < MIN_PRECOMPRESS_BYTES) continue;
        const raw = fs.readFileSync(filePath);
        const br = zlib.brotliCompressSync(raw, {
          params: {
            [zlib.constants.BROTLI_PARAM_QUALITY]: 11,
          },
        });
        const gz = zlib.gzipSync(raw, { level: 9 });
        fs.writeFileSync(`${filePath}.br`, br);
        fs.writeFileSync(`${filePath}.gz`, gz);
      }
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), precompressStaticAssets()],
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        manualChunks(id) {
          const normalized = id.replace(/\\/g, '/');
          if (
            normalized.includes('/node_modules/react/') ||
            normalized.includes('/node_modules/react-dom/') ||
            normalized.includes('/node_modules/scheduler/')
          ) {
            return 'react-vendor';
          }
          if (normalized.includes('/node_modules/qrcode/')) {
            return 'qrcode-vendor';
          }
          return undefined;
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:6080',
      '/mcp': 'http://127.0.0.1:6080',
      '/_/': 'http://127.0.0.1:6080',
    },
  },
});
