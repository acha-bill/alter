import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [react()],
  test: { include: ['src/**/*.test.ts'] },
  server: { proxy: { '/admin-api': { target: 'http://127.0.0.1:4319' } } },
})
