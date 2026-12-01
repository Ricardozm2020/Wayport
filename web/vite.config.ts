import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The UI is embedded into the Go binary and served under /ui/.
export default defineConfig({
  plugins: [react()],
  base: '/ui/',
  build: { outDir: '../internal/webui/dist', emptyOutDir: true },
  server: {
    proxy: { '/admin': 'http://localhost:8080', '/v1': 'http://localhost:8080' },
  },
})
