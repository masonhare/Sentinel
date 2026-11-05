// Offline synthetic evaluation only; never opens the live database or sends webhooks.
import { spawnSync } from 'node:child_process';
import { mkdirSync, writeFileSync, readFileSync } from 'node:fs';
import { resolve, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createHash } from 'node:crypto';
import os from 'node:os';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const output = join(root, '.sentinel', `defense-${new Date().toISOString().replaceAll(':', '-')}-${process.pid}`);
mkdirSync(output, { recursive: true });
const commands = [];
function run(command, args, timeout = 120000) {
  console.log(`Checking ${command} ${args.join(' ')}`);
  const result = spawnSync(command, args, { cwd: root, encoding: 'utf8', timeout, maxBuffer: 16 * 1024 * 1024 });
  commands.push({ command, args, status: result.status, error: result.error?.message });
  if (result.error || result.status !== 0) throw new Error(result.error?.message || result.stderr || `${command} failed`);
  return result.stdout;
}
function save(name, value) { writeFileSync(join(output, name), JSON.stringify(value, null, 2) + '\n'); }
try {
  const suffix = process.platform === 'win32' ? '.exe' : '';
  for (const name of ['evaluate', 'evaluate-benchmark', 'benchmark-stream']) {
    run('go', ['build', '-o', join(output, name + suffix), `./cmd/${name}`]);
  }
  const fixture = JSON.parse(run(join(output, 'evaluate' + suffix), []));
  save('fixtures.json', fixture);
  const runs = [];
  for (const seed of [42, 43, 44, 45, 46]) {
    const report = JSON.parse(run(join(output, 'evaluate-benchmark' + suffix), ['-json', `-seed=${seed}`, '-baseline-days=7', '-eval-days=1']));
    save(`seed-${seed}.json`, report);
    runs.push({ seed, behavioral: report.behavioral, conventional: report.conventional, scalePoints: report.scaleBenchmark.scalePoints });
  }
  const sensitivity = [];
  for (const [label, bytes, connections] of [['low', 1048576, 10], ['high', 209715200, 1000]]) {
    const report = JSON.parse(run(join(output, 'evaluate-benchmark' + suffix), ['-json', '-seed=42', `-bandwidth-threshold=${bytes}`, `-connection-threshold=${connections}`]));
    save(`threshold-${label}.json`, report);
    sensitivity.push({ label, bytes, connections, conventional: report.conventional, behavioral: report.behavioral });
  }
  // File/buffer tests avoid UDP socket permission dependencies. Historical NetFlow
  // measurements remain separately documented; offered flow rate is not delivery.
  const streams = [];
  for (const mode of ['buffer', 'pcap']) {
    const report = JSON.parse(run(join(output, 'benchmark-stream' + suffix), ['-json', `-mode=${mode}`, '-rates=1000,10000,50000,100000', '-duration=1s']));
    save(`stream-${mode}.json`, report);
    streams.push(report);
  }
  const sourceHashes = Object.fromEntries([
    'internal/evaluate/multiday.go', 'internal/evaluate/comparative.go',
    'internal/evaluate/report.go', 'internal/collect/streaming_benchmark.go',
    'scripts/collect-defense-evidence.mjs',
  ].map(path => [path, createHash('sha256').update(readFileSync(join(root, path))).digest('hex')]));
  save('summary.json', {
    generatedAt: new Date().toISOString(), kind: 'synthetic-not-field-validation',
    revision: run('git', ['rev-parse', 'HEAD']).trim(), workingTree: run('git', ['status', '--short']),
    host: { platform: process.platform, arch: process.arch, logicalCPUs: os.cpus().length, go: run('go', ['version']).trim() },
    sourceHashes, fixture, runs, sensitivity, streams,
    exclusions: ['No real multi-day capture or hardware qualification', 'No user study or commercial comparator', 'baselineLookupLatencyNs is derived, not measured', 'Stream rates do not establish lossless NIC capture; sampled heap is not a memory ceiling'],
  });
  console.log(`Evidence saved: ${output}`);
} catch (error) {
  save('failure.json', { message: error.message, commands });
  console.error(`Evidence collection failed: ${error.message}\nSee ${output}`);
  process.exitCode = 1;
}
