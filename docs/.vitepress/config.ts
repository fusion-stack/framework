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
      { text: 'Tutorial', link: '/tutorial/' },
      { text: 'Guides', link: '/guide/starter-kit' },
      { text: 'Core concepts', link: '/concepts/versioning' },
      { text: 'Features', link: '/features/authentication' },
    ],
    sidebar: [
      {
        text: 'Build your first API',
        items: [
          { text: 'Introduction', link: '/tutorial/' },
          { text: '1. Install the prerequisites', link: '/tutorial/1-prerequisites' },
          { text: '2. Create the project', link: '/tutorial/2-create-the-project' },
          { text: '3. Your first resource', link: '/tutorial/3-your-first-resource' },
          { text: '4. Filtering, sorting and includes', link: '/tutorial/4-filtering-sorting-and-includes' },
          { text: '5. Authentication and scopes', link: '/tutorial/5-authentication-and-scopes' },
          { text: '6. A custom action', link: '/tutorial/6-a-custom-action' },
          { text: '7. Generate the SDK and build a Nuxt page', link: '/tutorial/7-sdk-and-nuxt' },
          { text: '8. Your first breaking change', link: '/tutorial/8-your-first-breaking-change' },
          { text: '9. Deploy', link: '/tutorial/9-deploy' },
        ],
      },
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
          { text: 'Glossary', link: '/glossary' },
        ],
      },
      {
        text: 'Features',
        items: [
          { text: 'Authentication and scopes', link: '/features/authentication' },
          { text: 'Rate limiting', link: '/features/rate-limiting' },
          { text: 'Webhooks', link: '/features/webhooks' },
          { text: 'OpenAPI and the API reference', link: '/features/api-reference' },
        ],
      },
    ],
    socialLinks: [{ icon: 'github', link: 'https://github.com/fusion-stack/framework' }],
  },
})
