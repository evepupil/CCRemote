import { cpSync, existsSync, mkdirSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig, type Plugin } from 'vite';

const rootDir = dirname(fileURLToPath(import.meta.url));

const WRAPPER_META_FILES = new Set([
  'package.json',
  'package-lock.json',
  'bun.lock',
  'bun.lockb',
  'tsconfig.json',
  'metadata.json',
  'vite.config.ts',
  'vite.config.mjs',
]);

const SKIP_DIRS = new Set([
  'node_modules',
  'dist',
  'build',
  '.git',
  'public',
]);

function syncStaticPlugin(): Plugin {
  return {
    name: 'ccr-sync-static',
    closeBundle() {
      const outDir = resolve(rootDir, 'dist');
      function walk(dir: string): void {
        for (const entry of readdirSync(dir)) {
          if (SKIP_DIRS.has(entry) || WRAPPER_META_FILES.has(entry) || entry.startsWith('.')) {
            continue;
          }
          const full = join(dir, entry);
          const st = statSync(full);
          if (st.isDirectory()) {
            walk(full);
          } else if (!entry.endsWith('.html') && !entry.endsWith('.ts') && !entry.endsWith('.tsx')) {
            const rel = relative(rootDir, full);
            const dest = join(outDir, rel);
            if (!existsSync(dest)) {
              mkdirSync(dirname(dest), { recursive: true });
              cpSync(full, dest);
            }
          }
        }
      }
      walk(rootDir);
    },
  };
}

export default defineConfig({
  appType: 'mpa',
  base: './',
  plugins: [syncStaticPlugin()],
  server: {
    port: 3000,
    host: '0.0.0.0',
  },
  build: {
    assetsInlineLimit: 0,
    rollupOptions: {
      input: {
        main: resolve(rootDir, 'index.html'),
      },
    },
  },
});
