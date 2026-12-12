import { createApp, h } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory, RouterView } from 'vue-router'
import TDesign from 'tdesign-vue-next'
import 'tdesign-vue-next/es/style/index.css'
import '@/assets/theme/theme.css'
import { installTDesignIconOfflineGuard } from '@/utils/tdesign-icon-offline'
import i18n, { initEmbedI18n } from './i18n/embed'
import EmbedPage from '@/views/embed/EmbedPage.vue'
import ProtectedResourcePreview from '@/components/ProtectedResourcePreview.vue'

installTDesignIconOfflineGuard()

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/embed/:channelId',
      name: 'embed',
      component: EmbedPage,
    },
  ],
})

// Runtime-only Vue build cannot compile string templates — use a render fn.
const app = createApp({ render: () => [h(RouterView), h(ProtectedResourcePreview)] })

app.use(TDesign)
app.use(createPinia())
app.use(router)
app.use(i18n)

Promise.all([
  router.isReady(),
  initEmbedI18n().catch((err) => {
    console.warn('[Octo] Failed to load embed locale bundle:', err)
  }),
]).finally(() => {
  app.mount('#embed-app')
})
