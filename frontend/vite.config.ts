import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'
import checker from 'vite-plugin-checker'
import { visualizer } from 'rollup-plugin-visualizer'
import { readFileSync } from 'fs'

const { version } = JSON.parse(readFileSync('./package.json', 'utf-8'))

// https://vitejs.dev/config/
export default defineConfig(({ command }) => ({
  base: './', // Makes all script/CSS references relative to current folder
  plugins: [
    vue(),
    checker({ vueTsc: true }),
    // add visualizer only for build to avoid dev overhead
    ...(command === 'build' ? [visualizer({ filename: './stats.html', open: false })] : [])
  ],
  resolve: {
    alias: {
      '@': resolve(import.meta.dirname, 'src')
    }
  },
  css: {
    preprocessorOptions: {
      scss: {
        additionalData: `@use "@/styles/mixins" as *;\n`
      }
    }
  },
  define: {
    __APP_VERSION__: JSON.stringify(version),
  },
  server: {
    port: 3000
  },
  build: {
    target: 'es2020',
    sourcemap: false
  }
}))
