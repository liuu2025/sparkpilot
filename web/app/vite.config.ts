import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [vue(), Components({ dts: 'src/components.d.ts', resolvers: [ElementPlusResolver()] })],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
	host: '0.0.0.0',
    port: 6020,
    strictPort: true,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:6010',
        changeOrigin: true,
        configure(proxy) {
          proxy.on('proxyReq', (req) => {
            if (req.getHeader('origin')) req.setHeader('origin', 'http://127.0.0.1:6010')
          })
        },
      },
    },
  },
  build: { target: ['es2020', 'safari15'], sourcemap: false },
})
