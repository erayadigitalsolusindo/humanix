import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig(({ command }) => ({
  plugins: [
    tailwindcss(),
    sveltekit({
      adapter: adapter({ fallback: '200.html', strict: false }),
      // Ditulis sebagai <meta> di 200.html, jadi selalu cocok dengan build-nya. Alamat EraChat berbeda tiap server:
      // frame-src dipersempit lagi (dan frame-ancestors diatur) lewat header di source/deploy.
      csp: {
        mode: 'hash',
        directives: {
          'default-src': ['self'],
          'script-src': ['self', 'sha256-yMJ2HF1fn0jl8eByQtYGB1W/pAF29OJJdhkIi3KQcNc='], // hash skrip tema di app.html, dijaga tests/csp.test.ts
          'style-src': ['self', 'unsafe-inline', 'https://fonts.googleapis.com'], // atribut style dan transisi Svelte, Leaflet
          'font-src': ['self', 'https://fonts.gstatic.com'], // @import di static/template/dreams.css
          'img-src': ['self', 'data:', 'blob:', 'https://tile.openstreetmap.org'],
          'connect-src': ['self', 'data:', 'https://nominatim.openstreetmap.org'], // data: = lampiran yang diubah jadi berkas
          'frame-src': ['self', 'https:', ...(command === 'serve' ? (['http:'] as const) : [])],
          'object-src': ['none'],
          'base-uri': ['none'],
          'form-action': ['self']
        }
      },
    })
  ],
  // Proxy dev: API dipanggil same-origin, backend tidak memasang CORS.
  server: { host: '127.0.0.1', port: 5204, proxy: { '/api': 'http://127.0.0.1:8084' } }
}));
