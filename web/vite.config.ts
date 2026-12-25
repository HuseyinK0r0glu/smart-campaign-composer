import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [react()],
  // `npm run dev` uses the API of a running `docker compose up`.
  server: { port: 5199, proxy: { '/api': 'http://localhost:8088' } },
  test: { environment: 'jsdom', globals: true },
})
