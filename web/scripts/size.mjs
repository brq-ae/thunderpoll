// Keeps joining fast: a phone's first visit may use 50 KB of code and 100 KB in
// total, compressed. It follows every file that phone.html asks for.
import { readFileSync } from 'node:fs';
import { gzipSync } from 'node:zlib';

const dist = new URL('../dist/', import.meta.url);
const read = (name) => readFileSync(new URL(name, dist));
const html = read('phone.html');
const files = [...new Set([...html.toString().matchAll(/(?:src|href)="\/(assets\/[^"]+)"/g)].map((m) => m[1]))];
let code = 0;
let total = gzipSync(html).length;
for (const name of files) {
  const size = gzipSync(read(name)).length;
  total += size;
  if (name.endsWith('.js')) code += size;
}
const kb = (n) => `${(n / 1024).toFixed(1)} KB`;
console.log(`phone: code ${kb(code)} of 50 KB, total ${kb(total)} of 100 KB`);
if (code === 0 || code > 50 * 1024 || total > 100 * 1024) {
  console.error('The first visit is over its size limit, or no code was found.');
  process.exit(1);
}
