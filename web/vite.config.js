import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
const fnos = process.env.VITE_FNOS_APP === 'true';
export default defineConfig({
  plugins: [vue()],
  base: fnos ? '/app/techfunway-points-hub/' : '/',
  server: { proxy: { '/api': 'http://127.0.0.1:8915', '/uploads': 'http://127.0.0.1:8915' } },
});