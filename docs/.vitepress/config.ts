import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'Fusion Stack',
  description: 'Ship APIs you never have to break: date-based versioning, JSON:API, idempotency, HTTP caching and a typed TypeScript client, for Laravel and Laravel for Rust.',
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }],
    ['meta', { name: 'theme-color', content: '#f4511e' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:site_name', content: 'Fusion Stack' }],
    ['meta', { property: 'og:image', content: 'https://fusion-stack.dev/og.png' }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
  ],
  cleanUrls: true,
  vite: {
    // Amp orb portals serve the dev server from their own hostname.
    server: process.env.PUBLIC_URL ? { allowedHosts: [new URL(process.env.PUBLIC_URL).hostname] } : {},
  },
  themeConfig: {
    logo: { light: '/logo-light.svg', dark: '/logo-dark.svg', alt: '' },
    search: { provider: 'local' },
    // The top nav picks a section; the sidebar lists only that section's pages.
    nav: [
      { text: 'Getting started', link: '/tutorial/', activeMatch: '^/(tutorial|getting-started)/' },
      { text: 'Guides', link: '/guide/calling-the-api', activeMatch: '^/guide/' },
      { text: 'Concepts', link: '/concepts/versioning', activeMatch: '^/(concepts/|glossary)' },
      { text: 'Reference', link: '/reference/', activeMatch: '^/reference/' },
    ],
    sidebar: {
      '/tutorial/': gettingStarted(),
      '/getting-started/': gettingStarted(),
      '/guide/': [
        {
          text: 'Guides',
          items: [
            { text: 'Calling the API', link: '/guide/calling-the-api' },
            { text: 'Starter kit', link: '/guide/starter-kit' },
            { text: 'Client project setup', link: '/guide/client-setup' },
            { text: 'MCP server', link: '/guide/mcp' },
          ],
        },
      ],
      '/concepts/': concepts(),
      '/glossary': concepts(),
      '/reference/': [
        {
          text: 'Laravel (PHP)',
          items: [
            { text: 'Overview', link: '/reference/' },
            { text: 'Requests and responses', link: '/reference/requests-and-responses' },
            { text: 'Queries', link: '/reference/queries' },
            { text: 'Attributes', link: '/reference/attributes' },
            { text: 'Version changes', link: '/reference/version-changes' },
            { text: 'Errors', link: '/reference/errors' },
            { text: 'HTTP headers', link: '/reference/http' },
            { text: 'Configuration', link: '/reference/configuration' },
            { text: 'Artisan commands', link: '/reference/commands' },
            { text: 'Testing helpers', link: '/reference/testing' },
          ],
        },
        {
          text: 'Laravel for Rust',
          items: [
            { text: 'Overview', link: '/reference/rust/' },
            { text: 'Resources', link: '/reference/rust/resources' },
            { text: 'Queries', link: '/reference/rust/queries' },
            { text: 'Middleware and endpoints', link: '/reference/rust/middleware' },
            { text: 'Version changes', link: '/reference/rust/version-changes' },
            { text: 'Errors', link: '/reference/rust/errors' },
            { text: 'Configuration', link: '/reference/rust/configuration' },
            { text: 'Console commands', link: '/reference/rust/commands' },
            { text: 'Testing helpers', link: '/reference/rust/testing' },
          ],
        },
      ],
    },
    socialLinks: [{ icon: 'github', link: 'https://github.com/fusion-stack/framework' }],
    footer: {
      message: 'Released under the MIT License.',
      copyright: 'Copyright © Neon Digital Limited',
    },
  },
})

function concepts() {
  return [
    {
      text: 'Concepts',
      items: [
        { text: 'Versioning', link: '/concepts/versioning' },
        { text: 'JSON:API', link: '/concepts/json-api' },
        { text: 'Authentication and scopes', link: '/concepts/authentication' },
        { text: 'Rate limiting', link: '/concepts/rate-limiting' },
        { text: 'Idempotency', link: '/concepts/idempotency' },
        { text: 'Caching', link: '/concepts/caching' },
        { text: 'Webhooks', link: '/concepts/webhooks' },
        { text: 'OpenAPI and the API reference', link: '/concepts/api-reference' },
        { text: 'Glossary', link: '/glossary' },
      ],
    },
  ];
}

function gettingStarted() {
  return [
    {
      text: 'Laravel (PHP)',
      items: [
        { text: 'Quickstart', link: '/getting-started/quickstart' },
        { text: 'Add to an existing app', link: '/getting-started/existing-app' },
      ],
    },
    {
      text: 'Laravel for Rust',
      items: [
        { text: 'Quickstart', link: '/getting-started/laravel-rust' },
        { text: 'Rust reference', link: '/reference/rust/' },
      ],
    },
    {
      text: 'Build your first API',
      items: [
        { text: 'Introduction', link: '/tutorial/' },
        { text: '1. Prerequisites', link: '/tutorial/1-prerequisites' },
        { text: '2. Create the project', link: '/tutorial/2-create-the-project' },
        { text: '3. Your first resource', link: '/tutorial/3-your-first-resource' },
        { text: '4. Filters, sorts and includes', link: '/tutorial/4-filtering-sorting-and-includes' },
        { text: '5. Authentication and scopes', link: '/tutorial/5-authentication-and-scopes' },
        { text: '6. A custom action', link: '/tutorial/6-a-custom-action' },
        { text: '7. The SDK and a Nuxt page', link: '/tutorial/7-sdk-and-nuxt' },
        { text: '8. A breaking change', link: '/tutorial/8-your-first-breaking-change' },
        { text: '9. Deploy', link: '/tutorial/9-deploy' },
      ],
    },
  ];
}
