import test from 'node:test';
import assert from 'node:assert/strict';
import { releaseOptions, trackedStep, assertNonRoot } from './check-release-week8.mjs';
import { releaseOptions as legacyOptions, main as legacyMain } from './check-release-week6.mjs';
import { main } from './check-release-week8.mjs';

test('legacy runner delegates to the unified suite and Docker skipping is explicit', () => {
  assert.equal(legacyMain, main);
  assert.deepEqual(legacyOptions([]), {skipDocker:false});
  assert.deepEqual(releaseOptions(['--skip-docker']), {skipDocker:true});
  assert.throws(() => releaseOptions(['--skip-tests']));
});

test('step reporting persists running, success and failed outcomes without hiding failure', async () => {
  const report = {steps:[], complete:false};
  const snapshots = [];
  const persist = () => snapshots.push(structuredClone(report));
  assert.equal(await trackedStep(report, 'works', () => 42, persist), 42);
  await assert.rejects(trackedStep(report, 'broken', () => {throw new Error('test failure');}, persist), /test failure/);
  assert.deepEqual(snapshots.map(s => s.steps.at(-1).status), ['running','passed','running','failed']);
  assert.equal(report.steps[1].error, 'test failure');
  assert.equal(report.complete, false);
  assert.ok(report.steps.every(s => s.finishedAt && s.durationMs >= 0));
});

test('root or unspecified container users cannot qualify a release', () => {
  for (const user of ['', 'root', 'root:sentinel', '0', '0:10001']) assert.throws(() => assertNonRoot(user));
  for (const user of ['sentinel:sentinel', '10001:10001']) assert.doesNotThrow(() => assertNonRoot(user));
});
