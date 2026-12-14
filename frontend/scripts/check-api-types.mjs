import { readFile, rm } from 'node:fs/promises';
import { spawnSync } from 'node:child_process';

const generatedPath = 'src/lib/api/schema.check.d.ts';
const command = process.platform === 'win32' ? 'npx.cmd' : 'npx';
const result = spawnSync(command, ['openapi-typescript', '../api/openapi.yaml', '-o', generatedPath], { stdio: 'inherit' });
if (result.status !== 0) process.exit(result.status ?? 1);
try {
  const [committed, generated] = await Promise.all([
    readFile('src/lib/api/schema.d.ts', 'utf8'),
    readFile(generatedPath, 'utf8'),
  ]);
  if (committed !== generated) {
    console.error('Generated API types are stale. Run npm run api:gen and commit the result.');
    process.exitCode = 1;
  }
} finally {
  await rm(generatedPath, { force: true });
}
