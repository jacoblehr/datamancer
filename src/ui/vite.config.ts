/// <reference types="vitest/config" />
import { defineConfig } from 'vite'
import { configDefaults } from 'vitest/config'
import react from '@vitejs/plugin-react'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],

  // Prevent Vite from clearing the terminal
  clearScreen: false,

  server: {
    port: 5173,
    strictPort: true,
    watch: {
      // Tell Vite to ignore watching src-tauri so HMR stays fast
      ignored: ['**/src-tauri/**'],
    },
  },

  // Use env variables from Tauri
  envPrefix: ['VITE_', 'TAURI_ENV_*'],

  build: {
    // Tauri uses Chromium on Linux/Windows and WebKit on macOS/iOS.
    // ES2020 keeps output compatible with supported Tauri webviews and avoids
    // Vite 8/Rolldown downlevel gaps for destructuring in vendor chunks.
    target: 'es2020',
    minify: !process.env.TAURI_ENV_DEBUG ? 'esbuild' : false,
    sourcemap: !!process.env.TAURI_ENV_DEBUG,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return
          if (id.includes('/react/') || id.includes('/react-dom/') || id.includes('/scheduler/')) {
            return 'react-vendor'
          }
          if (id.includes('/@tanstack/react-table/')) {
            return 'table-vendor'
          }
          if (id.includes('/recharts/') || id.includes('/d3-') || id.includes('/victory-vendor/')) {
            return 'chart-vendor'
          }
          if (id.includes('/@tauri-apps/')) {
            return 'tauri-vendor'
          }
          return 'vendor'
        },
      },
    },
  },

  // Unit tests only; e2e/ holds the Playwright browser tests (npm run e2e).
  test: {
    exclude: [...configDefaults.exclude, 'e2e/**'],
  },
})
