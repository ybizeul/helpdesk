import { defineConfig } from 'vitepress'

// The deploy workflow passes DOCS_BASE from the Pages URL ("/<repo>/" without a custom domain).
// Locally, and with a custom domain, assets live at the root.
const base = process.env.DOCS_BASE ?? '/'
const repo = 'https://github.com/ybizeul/helpdesk'

export default defineConfig({
  title: 'Helpdesk',
  description: 'An email-first customer support platform. Emails become cases, your team works them together, and customers just keep using email.',
  lang: 'en-US',
  base,
  cleanUrls: true,
  lastUpdated: true,
  srcExclude: ['node_modules/**'],
  // Internal links are checked and fail the build. Local example addresses are not links.
  ignoreDeadLinks: [/^https?:\/\/localhost/],

  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: `${base}logo.svg` }],
    ['link', { rel: 'icon', type: 'image/png', sizes: '32x32', href: `${base}favicon-32.png` }],
    ['link', { rel: 'apple-touch-icon', href: `${base}apple-touch-icon.png` }],
    ['meta', { name: 'theme-color', content: '#228be6' }],
    ['meta', { property: 'og:title', content: 'Helpdesk documentation' }],
    ['meta', { property: 'og:description', content: 'An email-first customer support platform.' }],
    ['meta', { property: 'og:image', content: `${base}icon-512.png` }],
  ],

  themeConfig: {
    logo: '/logo.svg',
    siteTitle: 'Helpdesk',

    nav: [
      { text: 'Guide', link: '/guide/introduction', activeMatch: '/guide/' },
      { text: 'Reference', link: '/configuration', activeMatch: '/(configuration|api|data-model|architecture)' },
      { text: 'Development', link: '/development' },
    ],

    sidebar: [
      {
        text: 'Getting started',
        items: [
          { text: 'Introduction', link: '/guide/introduction' },
          { text: 'Installation', link: '/guide/installation' },
          { text: 'First steps', link: '/guide/first-steps' },
        ],
      },
      {
        text: 'Working with cases',
        items: [
          { text: 'How email becomes a case', link: '/guide/email-to-case' },
          { text: 'The case list', link: '/guide/cases' },
          { text: 'Replying and private notes', link: '/guide/replying' },
          { text: 'Owners, statuses and merging', link: '/guide/ownership' },
          { text: 'Searching', link: '/guide/search' },
          { text: 'Notifications', link: '/guide/notifications' },
          { text: 'Your profile', link: '/guide/profile' },
        ],
      },
      {
        text: 'Administration',
        items: [
          { text: 'Mailboxes', link: '/guide/mailboxes' },
          { text: 'Users and access', link: '/guide/users' },
          { text: 'Sign-in, OIDC and passkeys', link: '/guide/authentication' },
          { text: 'Customer file uploads (Hupload)', link: '/guide/hupload' },
          { text: 'Deployment', link: '/guide/deployment' },
          { text: 'Backups', link: '/guide/backups' },
          { text: 'Customer data (export and erase)', link: '/guide/customer-data' },
          { text: 'Case retention', link: '/guide/retention' },
          { text: 'Troubleshooting', link: '/guide/troubleshooting' },
          { text: 'Known limits', link: '/guide/known-limits' },
        ],
      },
      {
        text: 'Reference',
        items: [
          { text: 'Configuration', link: '/configuration' },
          { text: 'HTTP API', link: '/api' },
          { text: 'Data model', link: '/data-model' },
          { text: 'Architecture', link: '/architecture' },
        ],
      },
      {
        text: 'Contributing',
        items: [{ text: 'Development guide', link: '/development' }],
      },
    ],

    socialLinks: [{ icon: 'github', link: repo }],

    search: { provider: 'local' },

    editLink: {
      pattern: `${repo}/edit/main/docs/:path`,
      text: 'Edit this page on GitHub',
    },

    outline: { level: [2, 3], label: 'On this page' },

    footer: {
      message: 'Customers keep using email. Your team gets a shared workspace.',
      copyright: 'Helpdesk documentation',
    },
  },
})
