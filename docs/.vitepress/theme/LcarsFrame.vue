<script setup lang="ts">
// The LCARS frame round the page (lcars.css). It stays put while the page
// scrolls through it.
//
//   - The main panel, on the left: a numbered row for each of the sidebar's
//     groups (the docs' sections), then GitHub. Choosing a section fills the
//     inner column with its pages; the chosen row reaches across to it.
//   - The inner column, between an elbow at the top and one at the bottom:
//     a border down its left side in the chosen section's color, which the
//     chosen row reaches, and the section's pages, a block each in that
//     color; the page shown is a black block in it.
//   - The bars from the elbows to the right edge. The top one has the page's
//     sections as tabs, the one on screen lit, then the site's name; the
//     bottom one grows a bar in the section's color as far as the page is
//     read, then the version.
//
// On a phone (below 960px) the frame narrows to an arm down the left edge in
// the section's color: the top bar starts with a MENU block, then the tabs,
// which scroll sideways; the bottom bar carries the site's name with the
// version. MENU lays the main panel and the inner column over the page.
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useData, useRoute, withBase } from 'vitepress'

type Item = { text: string; link: string }
type Group = { text: string; items: Item[] }

const { theme } = useData()
const route = useRoute()

// The rows' colors, in turn: the display configuration's (lcars.css).
const colors = [1, 2, 3, 4, 5, 6].map((n) => `var(--lf-row-${n})`)

// The Allied Fleet: the projects Duotronic LCARS sails with, under the
// sections, each a square button in its own color.
const fleet: Item[] = [
  { text: 'HA-LCARS', link: 'https://github.com/th3jesta/ha-lcars' },
  { text: 'LCARdS', link: 'https://github.com/snootched/LCARdS' },
  { text: 'Star Trek Icons', link: 'https://github.com/adejong5/star-trek-icons' },
]
const fleetColors = [1, 2, 3].map((n) => `var(--lf-ship-${n})`)

// The display configuration: the reader's choice of the dashboards' themes,
// kept in their browser. The page's head applies it before the page shows
// (config.mts); lcars.css holds each one's colors.
const configs = [
  { id: '', text: 'Default' },
  { id: 'tng', text: 'TNG' },
  { id: 'lower-decks', text: 'Lower Decks' },
  { id: 'picard-red', text: 'Picard Red' },
  { id: 'picard-blue', text: 'Picard Blue' },
]
const config = ref('')
watch(config, (id) => {
  const root = document.documentElement
  if (id) root.dataset.lfTheme = id
  else delete root.dataset.lfTheme
  try {
    if (id) localStorage.setItem('lf-theme', id)
    else localStorage.removeItem('lf-theme')
  } catch {}
})


const groups = computed<Group[]>(() => theme.value.sidebar ?? [])
const external = (link: string) => /^[a-z]+:/i.test(link)
const norm = (p: string) => decodeURI(p).replace(/\.html$/, '').replace(/\/index$/, '/')
const isCurrent = (link: string) => !external(link) && norm(withBase(link)) === norm(route.path)

const shown = computed(() => groups.value.findIndex((g) => g.items.some((i) => isCurrent(i.link))))
const chosen = ref(shown.value)
watch(shown, (i) => (chosen.value = i))

const sub = computed(() => groups.value[chosen.value] ?? groups.value[0])
const subColor = computed(() => colors[(chosen.value < 0 ? 0 : chosen.value) % colors.length])
const pageColor = computed(() => colors[(shown.value < 0 ? 0 : shown.value) % colors.length])

// The page's sections (its h2 headings), the one on screen, and how far the
// page is read. The reading goes straight onto the bottom bar's progress,
// outside Vue's rendering, so scrolling restyles that bar alone.
type Tab = { id: string; text: string }
const tabs = ref<Tab[]>([])
const tabStrip = ref<HTMLElement>()
const readBar = ref<HTMLElement>()
const menu = ref(false)
const onScreen = ref('')

function readHeadings() {
  tabs.value = [...document.querySelectorAll<HTMLElement>('.vp-doc h2[id]')].map((h) => ({
    id: h.id,
    text: [...h.childNodes].filter((n) => !(n instanceof HTMLElement && n.classList.contains('header-anchor')))
      .map((n) => n.textContent).join('').trim(),
  }))
  update()
}

// update runs at most once a frame, however many scroll events come.
let queued = 0
function schedule() {
  if (!queued) queued = requestAnimationFrame(() => { queued = 0; update() })
}

// update measures first and writes after, so it lays the page out once.
function update() {
  const max = document.documentElement.scrollHeight - window.innerHeight
  const read = max > 0 ? Math.min(1, Math.max(0, window.scrollY / max)) : 1
  // the last section whose heading has come up past the top of the opening
  let id = ''
  for (const t of tabs.value) {
    const h = document.getElementById(t.id)
    if (h && h.getBoundingClientRect().top < 140) id = t.id
  }
  // at the very end, the last section, however short
  if (max > 0 && window.scrollY >= max - 2 && tabs.value.length) id = tabs.value[tabs.value.length - 1].id

  const bar = readBar.value
  if (bar) {
    bar.style.setProperty('--lf-read', String(read))
    bar.classList.toggle('started', read > 0)
  }
  onScreen.value = id
}

watch(() => route.path, () => {
  menu.value = false
  nextTick(() => setTimeout(readHeadings, 50))
})

// The tab on screen stays in view in a strip too narrow for them all.
watch(onScreen, (id) => nextTick(() => {
  const strip = tabStrip.value
  const tab = strip?.querySelector<HTMLElement>('.lf-tab.on')
  if (!strip || !tab || strip.scrollWidth <= strip.clientWidth) return
  if (tab.offsetLeft < strip.scrollLeft) strip.scrollLeft = tab.offsetLeft
  else if (tab.offsetLeft + tab.offsetWidth > strip.scrollLeft + strip.clientWidth)
    strip.scrollLeft = tab.offsetLeft + tab.offsetWidth - strip.clientWidth
}))
onMounted(() => {
  const saved = document.documentElement.dataset.lfTheme ?? ''
  config.value = configs.some((c) => c.id === saved) ? saved : ''
  readHeadings()
  window.addEventListener('scroll', schedule, { passive: true })
  window.addEventListener('resize', schedule)
})
onUnmounted(() => {
  window.removeEventListener('scroll', schedule)
  window.removeEventListener('resize', schedule)
  cancelAnimationFrame(queued)
})

const num = (i: number) => String(i + 1).padStart(2, '0')
const github = computed(() => theme.value.socialLinks?.[0]?.link)
const version = computed(() => theme.value.version)

// The search block opens the local search, as Ctrl+K does.
function search() {
  menu.value = false
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, metaKey: true }))
}
</script>

<template>
  <div class="lf" :class="{ open: menu }" :style="{ '--lf-page': pageColor }">
    <nav class="lf-main" aria-label="Sections">
      <div class="lf-blk lf-upper lf-cap-top" />
      <button class="lf-blk lf-dark lf-search" type="button" @click="search">
        <span>Search</span>
      </button>
      <div class="lf-rows">
        <button
          v-for="(g, i) in groups"
          :key="g.text"
          type="button"
          class="lf-row"
          :class="{ chosen: i === chosen }"
          :style="{ '--c': colors[i % colors.length] }"
          :aria-pressed="i === chosen"
          @click="chosen = i"
        >
          <span class="lf-row-cap" />
          <span class="lf-row-num">{{ num(i) }}</span>
          <span class="lf-row-label">{{ g.text }}</span>
        </button>
        <a
          v-if="github"
          class="lf-row"
          :href="github"
          target="_blank"
          rel="noreferrer"
          :style="{ '--c': colors[groups.length % colors.length] }"
        >
          <span class="lf-row-cap" />
          <span class="lf-row-num">{{ num(groups.length) }}</span>
          <span class="lf-row-label">GitHub</span>
        </a>
      </div>
      <nav class="lf-fleet" aria-labelledby="lf-fleet-title">
        <span id="lf-fleet-title" class="lf-fleet-title">Allied Fleet</span>
        <a
          v-for="(s, i) in fleet"
          :key="s.link"
          class="lf-ship"
          :href="s.link"
          target="_blank"
          rel="noreferrer"
          :style="{ '--c': fleetColors[i % fleetColors.length] }"
        >
          {{ s.text }}
        </a>
      </nav>
      <div class="lf-blk lf-fill lf-close">
        <label class="lf-config">
          <span>Display configuration</span>
          <select v-model="config">
            <option v-for="c in configs" :key="c.id" :value="c.id">{{ c.text }}</option>
          </select>
        </label>
      </div>
      <div class="lf-blk lf-upper lf-cap-bottom" />
    </nav>

    <div class="lf-elbow lf-elbow-top">
      <a class="lf-elbow-head" :href="withBase('/')" aria-label="Duotronic LCARS documentation" />
      <div class="lf-bar">
        <span class="lf-bar-lead" />
        <button class="lf-menu" type="button" :aria-expanded="menu" @click="menu = !menu">
          {{ menu ? 'Close' : 'Menu' }}
        </button>
        <nav ref="tabStrip" class="lf-tabs" aria-label="On this page">
          <a
            v-for="t in tabs"
            :key="t.id"
            class="lf-tab"
            :class="{ on: t.id === onScreen }"
            :href="'#' + t.id"
            :title="t.text"
          >{{ t.text }}</a>
        </nav>
        <span class="lf-bar-run" />
        <a class="lf-bar-text" :href="withBase('/')">Duotronic LCARS</a>
        <span class="lf-bar-end" />
      </div>
      <div class="lf-inner" />
    </div>

    <div class="lf-arm" :style="{ '--c': pageColor }" />
    <div class="lf-veil" @click="menu = false" />
    <div class="lf-border" :style="{ '--c': subColor }" />
    <nav class="lf-sub" :aria-label="sub?.text" :style="{ '--c': subColor }">
      <div class="lf-blk lf-dark lf-fill" />
      <div class="lf-blk lf-slate lf-fill" />
      <a
        v-for="item in sub?.items ?? []"
        :key="item.link"
        class="lf-blk lf-page"
        :class="{ current: isCurrent(item.link) }"
        :href="external(item.link) ? item.link : withBase(item.link)"
        :target="external(item.link) ? '_blank' : undefined"
        :aria-current="isCurrent(item.link) ? 'page' : undefined"
      >
        <span>{{ item.text }}</span>
      </a>
      <div class="lf-blk lf-slate lf-fill" />
      <div class="lf-blk lf-dark lf-fill" />
    </nav>

    <div class="lf-elbow lf-elbow-bottom">
      <div class="lf-elbow-head" />
      <div class="lf-bar">
        <span class="lf-bar-lead" />
        <span ref="readBar" class="lf-read">
          <span class="lf-read-done" />
          <span class="lf-read-left" />
        </span>
        <span v-if="version" class="lf-bar-text"><span class="lf-phone">Duotronic LCARS </span>Version {{ version }}</span>
        <span class="lf-bar-end" />
      </div>
      <div class="lf-inner" />
    </div>
  </div>
</template>
