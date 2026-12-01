import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/media': 'http://localhost:3010',
      '/api': {
        target: 'http://localhost:3010',
        ws: true,
      },
    },
  },
})
