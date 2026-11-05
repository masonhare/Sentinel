import { spawnSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join, resolve, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

export const platforms = ['linux/amd64', 'linux/arm64'];
export function imageTag(arch) {
  if (!['amd64', 'arm64'].includes(arch)) throw new Error('Unsupported edge architecture');
  return `sentinel-edge:${arch}`;
}
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
function run(args, timeout = 600000) {
  console.log(`Checking docker ${args.join(' ')}`);
  const result = spawnSync('docker', args, { cwd: root, windowsHide: true, encoding: 'utf8', timeout, maxBuffer: 32*1024*1024 });
  if (result.error || result.status !== 0) throw new Error(`${result.error?.message || ''}\n${result.stdout || ''}\n${result.stderr || ''}`);
  return result.stdout;
}
export function main(args = process.argv.slice(2)) {
  if (args.length) throw new Error('check-edge takes no arguments');
  const output = join(root, '.sentinel', `edge-${new Date().toISOString().replaceAll(/[:.]/g, '-')}-${process.pid}`);
  mkdirSync(output, { recursive: true });
  const report = { checkedAt: new Date().toISOString(), platforms: [], archive: '', complete: false, physicalHardwareTested: false };
  try {
    run(['info']); run(['buildx', 'version']);
    for (const platform of platforms) {
      const arch = platform.split('/')[1], tag = imageTag(arch);
      run(['buildx', 'build', '--platform', platform, '--load', '-t', tag, '.']);
      const actual = JSON.parse(run(['image', 'inspect', tag, '--format', '{{json .Architecture}}']));
      if (actual !== arch) throw new Error(`Image architecture mismatch: ${actual}`);
      const name = `sentinel-edge-smoke-${arch}-${process.pid}`;
      try {
        // Fixture only: no host mounts, published ports, extra capabilities or external network.
        const script = 'SENTINEL_COLLECTOR_SOURCE=fixture SENTINEL_FIXTURE_SCENARIO=volume-spike SENTINEL_RETENTION_DAYS=0 /app/sentinel >/tmp/service.log 2>&1 & p=$!; trap "kill $p 2>/dev/null || true" EXIT; i=0; until wget -qO /tmp/health http://127.0.0.1:8080/api/health; do kill -0 "$p" 2>/dev/null || { cat /tmp/service.log; exit 1; }; i=$((i+1)); [ "$i" -lt 60 ] || { cat /tmp/service.log; exit 1; }; sleep 1; done; wget -qO /tmp/ui http://127.0.0.1:8080/ && grep -q "<html" /tmp/ui && /app/report-summary -url http://127.0.0.1:8080 -format html -out /tmp/audit.html && grep -q "<svg" /tmp/audit.html && wget -qO- http://127.0.0.1:8080/api/health/diagnostics';
        const raw = run(['run', '--name', name, '--rm', '--platform', platform, '--network', 'none', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges:true', '--entrypoint', '/bin/sh', tag, '-c', script], 120000);
        const diagnostics = JSON.parse(raw);
        if (diagnostics.storage?.mode !== 'sqlite') throw new Error('SQLite runtime diagnostics missing');
        writeFileSync(join(output, `${arch}-diagnostics.json`), JSON.stringify(diagnostics, null, 2));
      } finally {
        spawnSync('docker', ['rm', '-f', name], { windowsHide: true, timeout: 15000, stdio: 'ignore' });
      }
      report.platforms.push({ platform, image: tag, runtime: 'passed (native or host-provided emulation)' });
      writeFileSync(join(output, 'report.json'), JSON.stringify(report, null, 2));
    }
    const archive = join(output, 'sentinel-edge.oci.tar');
    run(['buildx', 'build', '--platform', platforms.join(','), '-t', 'sentinel-edge:local', '--output', `type=oci,dest=${archive}`, '.']);
    report.archive = archive; report.complete = true;
    console.log(`EDGE PACKAGING CHECK PASSED\nReport: ${join(output, 'report.json')}`);
  } catch (error) { report.error = error.message; throw error; }
  finally { writeFileSync(join(output, 'report.json'), JSON.stringify(report, null, 2)); }
  return report;
}
if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try { main(); } catch (error) { console.error(error.message); process.exitCode = 1; }
}
