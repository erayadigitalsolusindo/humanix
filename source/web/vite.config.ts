import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig(({ command }) => ({
  define: { 'import.meta.env.VITE_E2EE': '"0"' }, // Chat: perangkat enkripsi ujung-ke-ujung tetap di EraChat sendiri, jangan diambil alih HR
  plugins: [
    tailwindcss(),
    sveltekit({
      adapter: adapter({ fallback: '200.html', strict: false }),
      // Ditulis sebagai <meta> di 200.html, jadi selalu cocok dengan build-nya. Alamat EraChat dan penyimpanan berkasnya berbeda
      // tiap server: connect-src, img-src, dan media-src dipersempit lagi (dan frame-ancestors diatur) lewat header di source/deploy. Tanpa header itu Chat menolak menyala (guarded di chat.svelte.ts).
      csp: {
        mode: 'hash',
        directives: {
          'default-src': ['self'],
          'script-src': ['self', 'sha256-yMJ2HF1fn0jl8eByQtYGB1W/pAF29OJJdhkIi3KQcNc='], // hash skrip tema di app.html, dijaga tests/csp.test.ts
          'style-src': ['self', 'unsafe-inline', 'https://fonts.googleapis.com'], // atribut style dan transisi Svelte, Leaflet
          'font-src': ['self', 'https://fonts.gstatic.com'], // @import di static/template/dreams.css
          'img-src': ['self', 'data:', 'blob:', 'https:', ...(command === 'serve' ? (['http:'] as const) : [])], // https: = gambar di Chat
          'media-src': ['self', 'blob:', 'https:', ...(command === 'serve' ? (['http:'] as const) : [])],
          'connect-src': ['self', 'data:', 'https:', 'wss:', ...(command === 'serve' ? (['http:', 'ws:'] as const) : [])], // data: = lampiran yang diubah jadi berkas; https: dan wss: = EraChat
          'frame-src': ['self'],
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
