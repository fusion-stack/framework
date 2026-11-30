import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'Fusion Stack',
  description: 'API-first Laravel: date-based versioning, JSON:API, HTTP caching, idempotency and a typed TypeScript SDK.',
  cleanUrls: true,
  vite: {
    // Amp orb portals serve the dev server from their own hostname.
    server: process.env.PUBLIC_URL ? { allowedHosts: [new URL(process.env.PUBLIC_URL).hostname] } : {},
  },
  themeConfig: {
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: 'https://github.com/fusion-stack/framework' }],
  },
})
