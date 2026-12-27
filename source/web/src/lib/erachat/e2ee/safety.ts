// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// Safety number: both people compute it from the same two identity keys and compare it out of band (read aloud,
// side by side). If a server substituted a key, the numbers differ. Display aid only, not a new protocol:
// it is a plain SHA-256 of the sorted (userId, signature key) pairs, rendered as 12 groups of 5 digits.
const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');

export async function safetyNumber(a: { userId: string; sigKey: Uint8Array }, b: { userId: string; sigKey: Uint8Array }): Promise<string> {
  const [x, y] = [a, b].sort((p, q) => p.userId.localeCompare(q.userId));
  let h = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(`erachat-safety-v1|${x.userId}|${hex(x.sigKey)}|${y.userId}|${hex(y.sigKey)}`)));
  const groups: string[] = [];
  while (groups.length < 12) {
    for (let i = 0; i + 4 < h.length && groups.length < 12; i += 5) {
      const n = (h[i] * 2 ** 32 + h[i + 1] * 2 ** 24 + h[i + 2] * 2 ** 16 + h[i + 3] * 2 ** 8 + h[i + 4]) % 100000;
      groups.push(String(n).padStart(5, '0'));
    }
    h = new Uint8Array(await crypto.subtle.digest('SHA-256', h as BufferSource));
  }
  return groups.join(' ');
}
