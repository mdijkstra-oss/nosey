import vue from '@vitejs/plugin-vue'
import { loadEnv } from 'vite'
import { defineConfig } from 'vitest/config'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, import.meta.dirname, 'WEB_DEV_')
  const backend = env.WEB_DEV_BACKEND_URL ?? 'http://localhost:8080'
  return {
    plugins: [vue()],
    server: {
      proxy: {
        '/v1': { target: backend, changeOrigin: true },
      },
    },
    test: {
      include: ['src/**/*.test.ts'],
      environment: 'node',
    },
  }
})
