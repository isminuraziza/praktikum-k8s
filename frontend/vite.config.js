import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  plugins: [svelte()],
  server: {
    // Saat `npm run dev`, /api diteruskan ke backend yang jalan di laptop (port 8080)
    proxy: { '/api': 'http://localhost:8080' }
  }
})
