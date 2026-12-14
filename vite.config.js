import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  define: { 'process.env.NODE_ENV': '"production"' },
  build: {
    outDir: 'assets/react',
    lib: { entry: 'src/Catalog.jsx', formats: ['iife'], name: 'Catalog', fileName: () => 'catalog.js' }
  }
})
