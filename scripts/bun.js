import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';

// A shell's PATH may omit Bun, or point at a package-manager shim that fails.
export function findBun() {
  const executable = process.platform === 'win32' ? 'bun.exe' : 'bun';
  const candidates = [
    executable,
    process.env.BUN_INSTALL && path.join(process.env.BUN_INSTALL, 'bin', executable),
    path.join(os.homedir(), '.bun', 'bin', executable),
  ].filter(Boolean);
  for (const candidate of new Set(candidates)) {
    if (spawnSync(candidate, ['--version'], { stdio: 'ignore' }).status === 0) return candidate;
  }
  return null;
}
