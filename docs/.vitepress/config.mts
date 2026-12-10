// The documentation website: the Markdown in docs/, unchanged. The pages are
// written to read on GitHub too, so this config adapts GitHub's conventions:
// a folder's README.md is its index page, headings get GitHub's anchors, and
// links to files outside docs/ (the decision records, the example site file,
// the app) go to the file on GitHub.
import { defineConfig } from 'vitepress'
import { slug } from 'github-slugger'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const repo = 'https://github.com/adejong5/dlcars'
const docsDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')

// README.md → index.md, so /site-file/ serves docs/site-file/README.md.
const toIndex = (p: string) => p.replace(/(^|\/)README\.md$/, '$1index.md')

// githubLinks rewrites each relative link: to a page in docs/, README.md
// becomes index.md; to anything else (outside docs/, or not Markdown), the
// file on GitHub.
// verbatimCode keeps Vue from reading inline code: a Home Assistant
// template's {{ … }} in `code` is shown as written.
function verbatimCode(md: any) {
  const render = md.renderer.rules.code_inline
  md.renderer.rules.code_inline = (...args: any[]) => render(...args).replace(/^<code/, '<code v-pre')
}

function githubLinks(md: any) {
  md.core.ruler.push('github_links', (state: any) => {
    const from = state.env.realPath ?? state.env.path
    if (!from) return
    for (const block of state.tokens) {
      for (const t of block.children ?? []) {
        if (t.type !== 'link_open') continue
        const href: string = t.attrGet('href') ?? ''
        if (!href || href.startsWith('#') || /^[a-z][a-z0-9+.-]*:/i.test(href) || href.startsWith('/')) continue
        const [file, hash = ''] = href.split(/(?=#)/)
        const target = path.resolve(path.dirname(from), decodeURI(file))
        const rel = path.relative(docsDir, target)
        if (rel.startsWith('..') || !rel.endsWith('.md')) {
          const fromRepo = path.relative(path.dirname(docsDir), target).split(path.sep).join('/')
          t.attrSet('href', `${repo}/blob/main/${fromRepo}${hash}`)
        } else {
          t.attrSet('href', toIndex(file) + hash)
        }
      }
    }
  })
}

export default defineConfig({
  title: 'Duotronic LCARS',
  description: 'Star Trek LCARS dashboards for Home Assistant, built for old wall consoles',
  // A project site on GitHub Pages lives under /dlcars/; DOCS_BASE=/ for a
  // custom domain.
  base: process.env.DOCS_BASE ?? '/dlcars/',
  rewrites: toIndex,
  srcExclude: ['**/node_modules/**'],
  cleanUrls: true,
  lastUpdated: true,
  appearance: 'force-dark',
  head: [['meta', { name: 'theme-color', content: '#000000' }]],

  markdown: {
    anchor: { slugify: slug },
    config: (md: any) => {
      githubLinks(md)
      verbatimCode(md)
    },
  },

  vite: {
    // The theme borrows the dashboards' Antonio font from internal/render.
    server: { fs: { allow: ['..'] } },
  },

  themeConfig: {
    nav: [
      { text: 'Get started', link: '/getting-started/running' },
      { text: 'Site file', link: '/site-file/' },
      { text: 'Design', link: '/design/dashboards' },
      { text: 'Development', link: '/development/architecture' },
    ],
    sidebar: [
      {
        text: 'Getting started',
        items: [
          { text: 'Running Duotronic LCARS', link: '/getting-started/running' },
          { text: 'The Home Assistant app', link: '/getting-started/app' },
          { text: 'Connecting consoles', link: '/getting-started/consoles' },
          { text: 'The Duotronic Core', link: '/getting-started/core' },
          { text: 'Your first site', link: '/getting-started/first-site' },
          { text: 'With an AI agent', link: '/getting-started/with-an-agent' },
        ],
      },
      {
        text: 'The site file',
        items: [
          { text: 'Overview', link: '/site-file/' },
          { text: 'Pages', link: '/site-file/pages' },
          { text: 'Sections', link: '/site-file/sections' },
          { text: 'Items', link: '/site-file/items' },
          { text: 'Charts', link: '/site-file/charts' },
          { text: 'Sliders', link: '/site-file/sliders' },
          { text: 'Controls', link: '/site-file/controls' },
          { text: 'Presets', link: '/site-file/presets' },
          { text: 'Colors', link: '/site-file/colors' },
          { text: 'Alerts', link: '/site-file/alerts' },
          { text: 'Converting a dashboard', link: '/site-file/converting' },
        ],
      },
      {
        text: 'Design',
        items: [
          { text: 'Designing dashboards', link: '/design/dashboards' },
          { text: 'Components', link: '/design/components' },
          { text: 'Themes', link: '/design/themes' },
          { text: 'The LCARS design language', link: '/design/lcars' },
        ],
      },
      {
        text: 'Development',
        items: [
          { text: 'Architecture', link: '/development/architecture' },
          { text: 'Stylesheets', link: '/development/css' },
          { text: 'Releasing', link: '/development/releasing' },
          { text: 'Decision records', link: `${repo}/blob/main/decisions/README.md` },
        ],
      },
    ],
    outline: [2, 3],
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: repo }],
    editLink: { pattern: `${repo}/edit/main/docs/:path`, text: 'Edit this page on GitHub' },
  },
})
