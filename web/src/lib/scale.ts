export function average(results: number[]): string {
  const n = results.reduce((a, b) => a + b, 0);
  return n ? (results.reduce((sum, count, i) => sum + count * (i + 1), 0) / n).toLocaleString(undefined, { maximumFractionDigits: 1 }) : '';
}
