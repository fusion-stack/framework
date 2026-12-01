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
    nav: [
      { text: 'Getting started', link: '/guide/getting-started' },
      { text: 'Guides', link: '/guide/starter-kit' },
      { text: 'Core concepts', link: '/concepts/versioning' },
    ],
    sidebar: [
      {
        text: 'Guides',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'Starter kit', link: '/guide/starter-kit' },
          { text: 'Client project setup', link: '/guide/client-setup' },
          { text: 'MCP server', link: '/guide/mcp' },
        ],
      },
      {
        text: 'Core concepts',
        items: [
          { text: 'Versioning', link: '/concepts/versioning' },
          { text: 'JSON:API', link: '/concepts/json-api' },
          { text: 'Caching', link: '/concepts/caching' },
          { text: 'Idempotency', link: '/concepts/idempotency' },
        ],
      },
    ],
    socialLinks: [{ icon: 'github', link: 'https://github.com/fusion-stack/framework' }],
  },
})
