import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { docs } from './docs.plugin'

// The Go server embeds this build and serves it at /, so the whole site
// ships as one binary.
export default defineConfig({
  base: '/',
  plugins: [react(), docs()],
  build: {
    outDir: '../server/dist-v3',
    emptyOutDir: true,
    // The docs plugin adds the rest of the docs' pages.
    rollupOptions: { input: ['index.html', 'docs/index.html'] },
  },
  server: {
    proxy: { '/api': 'http://localhost:8080' },
  },
})
