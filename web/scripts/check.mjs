// svelte-check for this app's own files. The platform's InfoTip is checked by the platform; svelte-check looks for its
// Svelte config next to it (platform/ui), which is not this app's, so diagnostics outside web/ are left out.
import { spawnSync } from 'node:child_process';
const r = spawnSync('npx', ['svelte-check', '--tsconfig', './tsconfig.json', '--output', 'machine'], { encoding: 'utf8' });
const mine = (r.stdout + r.stderr).split('\n').filter((l) => / (ERROR|WARNING) /.test(l) && !l.includes('/platform/'));
for (const l of mine) console.log(l);
console.log(mine.length ? `${mine.length} problems` : 'svelte-check: no problems in web/');
process.exit(mine.length ? 1 : 0);
