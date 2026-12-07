import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:18088',
      '/v1': {
        target: 'http://127.0.0.1:18088',
        changeOrigin: true,
      },
    },
  },
})
