// The documentation website: the Markdown in docs/, unchanged. The pages are
// written to read on GitHub too, so this config adapts GitHub's conventions:
// a folder's README.md is its index page, headings get GitHub's anchors, and
// links to files outside docs/ (the decision records, the example site file,
// the app) go to the file on GitHub.
import { defineConfig } from 'vitepress'
import { slug } from 'github-slugger'
import path from 'node:path'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const repo = 'https://github.com/adejong5/dlcars'
const docsDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')

// The released version, the Home Assistant app's, for the frame's bottom bar.
const version = readFileSync(path.join(docsDir, '..', 'addon', 'config.yaml'), 'utf8').match(/^version: "?([^"\n]+)"?$/m)?.[1]

// The dashboards' logo as the site's icon, in the page so that it needs no copy.
const logo = readFileSync(path.join(docsDir, '..', 'internal', 'render', 'static', 'logo.svg'))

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

// infoHeadings gives a GitHub alert (note, tip, important, warning,
// caution) its heading: a first paragraph that is
// only bold text becomes the block's title, so
//
//   > [!NOTE]
//   > **Heading**
//   >
//   > Text.
//
// reads as an alert with a bold heading on GitHub, and as an info block
// (lcars.css) here.
function infoHeadings(md: any) {
  md.core.ruler.after('inline', 'info_headings', (state: any) => {
    const tokens = state.tokens
    for (let i = 0; i < tokens.length; i++) {
      const open = tokens[i]
      if (open.type !== 'github_alert_open') continue
      const [p, inline, close] = tokens.slice(i + 1, i + 4)
      const kids = (inline?.children ?? []).filter((t: any) => !(t.type === 'text' && !t.content.trim()) && t.type !== 'softbreak')
      if (p?.type !== 'paragraph_open' || close?.type !== 'paragraph_close' || kids.length !== 3 ||
          kids[0].type !== 'strong_open' || kids[1].type !== 'text' || kids[2].type !== 'strong_close') continue
      open.meta.title = md.utils.escapeHtml(kids[1].content)
      tokens.splice(i + 1, 3)
    }
  })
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

// webpSize is a WebP file's width and height in pixels, from its RIFF
// header: a lossy (VP8), lossless (VP8L) or extended (VP8X) picture.
function webpSize(file: string): [number, number] | undefined {
  const b = readFileSync(file)
  if (b.toString('latin1', 0, 4) !== 'RIFF' || b.toString('latin1', 8, 12) !== 'WEBP') return
  switch (b.toString('latin1', 12, 16)) {
    case 'VP8X':
      return [b.readUIntLE(24, 3) + 1, b.readUIntLE(27, 3) + 1]
    case 'VP8L': {
      const bits = b.readUInt32LE(21)
      return [(bits & 0x3fff) + 1, ((bits >>> 14) & 0x3fff) + 1]
    }
    case 'VP8 ':
      return [b.readUInt16LE(26) & 0x3fff, b.readUInt16LE(28) & 0x3fff]
  }
}

// doubleSize shows each picture in img/, taken at twice its size
// (tools/docshots), at half its pixel size: its width and height
// attributes, which also keep its place on the page while it loads.
function doubleSize(md: any) {
  md.core.ruler.after('inline', 'double_size', (state: any) => {
    const from = state.env.realPath ?? state.env.path
    if (!from) return
    for (const block of state.tokens) {
      for (const t of block.children ?? []) {
        const src: string = t.type === 'image' ? t.attrGet('src') ?? '' : ''
        if (!/(^|\/)img\/[^/]+\.webp$/.test(src) || /^[a-z][a-z0-9+.-]*:/i.test(src)) continue
        const size = webpSize(path.resolve(path.dirname(from), decodeURI(src)))
        if (!size) throw new Error(`${from}: ${src} isn't a WebP picture`)
        t.attrSet('width', String(Math.round(size[0] / 2)))
        t.attrSet('height', String(Math.round(size[1] / 2)))
      }
    }
  })
}

export default defineConfig({
  title: 'Duotronic LCARS',
  description: 'Star Trek LCARS dashboards for Home Assistant, built for old wall consoles',
  // The site is at its domain's root; DOCS_BASE=/dlcars/ builds it for a
  // project site on GitHub Pages without a custom domain.
  base: process.env.DOCS_BASE ?? '/',
  rewrites: toIndex,
  srcExclude: ['**/node_modules/**'],
  cleanUrls: true,
  lastUpdated: true,
  appearance: 'force-dark',
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: `data:image/svg+xml;base64,${logo.toString('base64')}` }],
    ['meta', { name: 'theme-color', content: '#000000' }],
    // the reader's display configuration (LcarsFrame.vue), before the page shows
    ['script', {}, "try{var t=localStorage.getItem('lf-theme');if(t)document.documentElement.dataset.lfTheme=t}catch(e){}"],
  ],

  markdown: {
    anchor: { slugify: slug },
    config: (md: any) => {
      githubLinks(md)
      verbatimCode(md)
      md.use(infoHeadings)
      md.use(doubleSize)
    },
  },

  vite: {
    // The theme borrows the dashboards' Antonio font from internal/render.
    server: { fs: { allow: ['..'] } },
  },

  themeConfig: {
    version,
    nav: [
      { text: 'Get started', link: '/getting-started/' },
      { text: 'Site file', link: '/site-file/' },
      { text: 'Design', link: '/design/dashboards' },
      { text: 'Development', link: '/development/architecture' },
    ],
    sidebar: [
      {
        text: 'Getting started',
        items: [
          { text: 'Overview', link: '/getting-started/' },
          { text: 'The Home Assistant app', link: '/getting-started/app' },
          { text: 'In a container', link: '/getting-started/running' },
          { text: 'From source', link: '/getting-started/source' },
          { text: 'Your first site', link: '/getting-started/first-site' },
          { text: 'Connecting consoles', link: '/getting-started/consoles' },
          { text: 'The Duotronic Core', link: '/getting-started/core' },
          { text: 'With an AI agent', link: '/getting-started/with-an-agent' },
          { text: 'Settings', link: '/getting-started/settings' },
          { text: 'Upgrades and compatibility', link: '/getting-started/compatibility' },
          { text: 'Changelog', link: '/getting-started/changelog' },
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
          { text: 'Pictures', link: '/site-file/pictures' },
          { text: 'Weather', link: '/site-file/weather' },
          { text: 'Controls', link: '/site-file/controls' },
          { text: 'Presets', link: '/site-file/presets' },
          { text: 'Templates', link: '/site-file/templates' },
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
          { text: 'Checking against the spec', link: '/design/spec-check' },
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
