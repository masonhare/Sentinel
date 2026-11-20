import test from 'node:test';
import assert from 'node:assert/strict';
import {finalOptions} from './check-release-week9.mjs';
test('final verification keeps Docker skipping and real capture explicit',()=>{
 assert.deepEqual(finalOptions([]),{skipDocker:false,live:false});
 assert.deepEqual(finalOptions(['--live-capture','--skip-docker']),{skipDocker:true,live:true});
 assert.throws(()=>finalOptions(['--skip-tests']));
});
