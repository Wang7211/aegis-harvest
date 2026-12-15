import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
    extensions: ['.mjs', '.js', '.json', '.vue']
  },
  server: {
    port: 9528,
    strictPort: true,
    proxy: {
      '/api': 'http://localhost:19090',
      '/login': 'http://localhost:19090',
      '/register': 'http://localhost:19090',
      '/getInfo': 'http://localhost:19090',
      '/logout': 'http://localhost:19090',
      '/getFruitInfo': 'http://localhost:19090',
      '/getFruitList': 'http://localhost:19090',
      '/getAllFruitInfo': 'http://localhost:19090',
      '/getFruitHistory': 'http://localhost:19090',
      '/getImg': 'http://localhost:19090',
      '/blockchain': 'http://localhost:19090',
      '/query': 'http://localhost:19090'
    }
  },
  build: { outDir: 'dist', assetsDir: 'static', sourcemap: false },
  test: {
    environment: 'jsdom',
    globals: true,
    include: ['tests/unit/**/*.spec.js'],
    restoreMocks: true
  }
})
