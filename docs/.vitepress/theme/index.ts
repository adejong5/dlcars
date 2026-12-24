import { h } from 'vue'
import DefaultTheme from 'vitepress/theme'
import LcarsFrame from './LcarsFrame.vue'
import './lcars.css'

export default {
  extends: DefaultTheme,
  Layout: () => h(DefaultTheme.Layout, null, { 'layout-bottom': () => h(LcarsFrame) }),
}
