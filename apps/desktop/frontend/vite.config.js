import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
// Relative assets work both in Vite development and under Wails' embedded asset server.
export default defineConfig({ base: './', plugins: [svelte()], build: { outDir: 'dist', emptyOutDir: true } })
