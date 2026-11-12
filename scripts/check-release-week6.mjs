// Backward-compatible entry point; Week 8 owns the unified suite.
export { releaseOptions, main } from './check-release-week8.mjs';
import { main } from './check-release-week8.mjs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  main().catch(error=>{console.error(error.message);process.exitCode=1;});
}
