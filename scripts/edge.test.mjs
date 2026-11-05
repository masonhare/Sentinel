import { test } from 'node:test';
import assert from 'node:assert/strict';
import { platforms, imageTag } from './check-edge.mjs';
test('edge builds explicitly support AMD64 and ARM64 without accepting arbitrary image targets', () => {
  assert.deepEqual(platforms, ['linux/amd64','linux/arm64']);
  assert.equal(imageTag('arm64'), 'sentinel-edge:arm64');
  assert.throws(() => imageTag('arm/v7'));
});
