import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'

export default defineConfig({
  plugins: [vue()],
  base: '/',
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
      vue: resolve(__dirname, 'node_modules/vue'),
    },
    dedupe: ['vue'],
  },
  optimizeDeps: {
    exclude: ['@danqing/dq-tokens', '@danqing/dq-ui', '@danqing/dq-shell'],
  },
  server: {
    port: 5843,
    strictPort: true,
    proxy: {
      '/api': { target: 'http://127.0.0.1:8443', changeOrigin: true },
      '/v1': { target: 'http://127.0.0.1:8443', changeOrigin: true },
    },
  },
  build: {
    outDir: resolve(__dirname, '../static'),
    emptyOutDir: true,
  },
})
