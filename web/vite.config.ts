import { sveltekit } from '@sveltejs/kit/vite';
import adapter from '@sveltejs/adapter-static';
import { defineConfig } from 'vitest/config';

// dev: the reader app on 18803, its API from a dev core on 18802 (never the preview on 8802)
const core = process.env.RECKONER_DEV_CORE ?? process.env.HALFLIFE_DEV_CORE ?? 'http://127.0.0.1:18802';

export default defineConfig({
  plugins: [
    sveltekit({
      // a single-page app the Go core serves: every unknown path gets 200.html
      adapter: adapter({ fallback: '200.html', strict: false }),
      alias: { $platform: '../platform/ui/src' },
    }),
  ],
  server: { port: 18803, strictPort: true, fs: { allow: ['..'] }, proxy: { '/api': core, '/card': core, '/healthz': core } },
  test: { include: ['src/**/*.test.ts'] },
});
