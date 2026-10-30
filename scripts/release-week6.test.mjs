import test from 'node:test';
import assert from 'node:assert/strict';
import { releaseOptions } from './check-release-week6.mjs';

test('container verification is required unless explicitly skipped',()=>{
  assert.equal(releaseOptions([]).skipDocker,false);
  assert.equal(releaseOptions(['--skip-docker']).skipDocker,true);
  assert.throws(()=>releaseOptions(['--skip-everything']));
});
