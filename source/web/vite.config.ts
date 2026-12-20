import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [
    tailwindcss(),
    sveltekit({
      adapter: adapter({ fallback: '200.html', strict: false }),
    })
  ],
  // Proxy dev: API dipanggil same-origin, backend tidak memasang CORS.
  server: { host: '127.0.0.1', port: 5204, proxy: { '/api': 'http://127.0.0.1:8084' } }
});
