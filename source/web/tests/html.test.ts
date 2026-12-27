import { expect, test } from 'bun:test';

// Satu celah XSS di HR juga membuka chat pengguna. HTML mentah baru harus ditinjau dulu, baru ditambahkan di sini.
const RAW = /\{@html|(?:inner|outer)HTML|insertAdjacentHTML|document\.write|srcdoc|createContextualFragment|new Function|\beval\(|(?:bindPopup|bindTooltip|setPopupContent|setTooltipContent)\((?!''|tip\()/;
const OK = [
  'lib/ChatMessage.svelte: {@html renderMarkdown(text)}', // disaring DOMPurify, diuji di EraChat (web/e2e/markdown.spec.ts)
  "lib/enhance.ts: el.innerHTML = '<div class=\"tf-s\">", // teks tetap
];

test('tidak ada HTML mentah baru di web HR', async () => {
  const found: string[] = [];
  for await (const f of new Bun.Glob('**/*.{svelte,ts}').scan(`${import.meta.dir}/../src`))
    for (const line of (await Bun.file(`${import.meta.dir}/../src/${f}`).text()).split('\n'))
      if (RAW.test(line.replace(/^\s*\/\/.*/, ''))) found.push(`${f.replaceAll('\\', '/')}: ${line.trim()}`);
  const ok = (x: string) => OK.some((o) => { const [file, part] = o.split(/: (.*)/s); return x.startsWith(`${file}: `) && x.includes(part); });
  expect(found.filter((x) => !ok(x))).toEqual([]);
  expect(found.length).toBe(OK.length);
});
