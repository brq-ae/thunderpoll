// Keeps the first visit small: 50 KB of code and 100 KB in total, compressed.
import { readdirSync, readFileSync } from 'node:fs';
import { gzipSync } from 'node:zlib';

const dist = new URL('../dist/', import.meta.url);
let code = 0;
let total = gzipSync(readFileSync(new URL('index.html', dist))).length;
for (const name of readdirSync(new URL('assets/', dist))) {
  const size = gzipSync(readFileSync(new URL(`assets/${name}`, dist))).length;
  total += size;
  if (name.endsWith('.js')) code += size;
}
const kb = (n) => `${(n / 1024).toFixed(1)} KB`;
console.log(`code ${kb(code)} of 50 KB, total ${kb(total)} of 100 KB`);
if (code === 0 || code > 50 * 1024 || total > 100 * 1024) {
  console.error('The first visit is over its size limit, or no code was found.');
  process.exit(1);
}
