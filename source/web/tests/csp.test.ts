import { expect, test } from 'bun:test';

test('hash skrip inline app.html ada di CSP, dan skrip inline lain tidak ada', async () => {
  const html = await Bun.file(`${import.meta.dir}/../src/app.html`).text(), config = await Bun.file(`${import.meta.dir}/../vite.config.ts`).text();
  const scripts = [...html.matchAll(/<script>(.*?)<\/script>/gs)];
  expect(scripts.length).toBe(1);
  expect(config).toContain(`'sha256-${new Bun.CryptoHasher('sha256').update(scripts[0][1]).digest('base64')}'`);
  expect(config.match(/'script-src': .*/)![0]).not.toContain('unsafe');
});
