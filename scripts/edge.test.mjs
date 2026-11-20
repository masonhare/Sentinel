import { test } from 'node:test';
import assert from 'node:assert/strict';
import { platforms, imageTag } from './check-edge.mjs';
import {readFileSync} from 'node:fs';
test('edge builds explicitly support AMD64 and ARM64 without accepting arbitrary image targets', () => {
  assert.deepEqual(platforms, ['linux/amd64','linux/arm64']);
  assert.equal(imageTag('arm64'), 'sentinel-edge:arm64');
  assert.throws(() => imageTag('arm/v7'));
});
test('Docker contexts exclude local credentials, capture files and operator artifacts',()=>{
 const ignored=readFileSync(new URL('../.dockerignore',import.meta.url),'utf8').split(/\r?\n/);
 for(const pattern of ['.sentinel','.sentinel-portal','.env','*.db','*.pcap','tmp','output'])assert.ok(ignored.includes(pattern),`missing exclusion ${pattern}`);
});
