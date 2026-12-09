<script setup lang="ts">
// The LCARS elbow at the top of the sidebar: a head block over the sidebar's
// column, a bar along the top of the page, and the inside curve where they
// meet. Drawn only on pages with a sidebar, on screens wide enough to show it
// (lcars.css).
import { useSidebar } from 'vitepress/theme'

const { hasSidebar } = useSidebar()
</script>

<template>
  <div v-if="hasSidebar" class="lcars-elbow" aria-hidden="true">
    <div class="lcars-elbow-head"><span>Docs</span></div>
    <div class="lcars-elbow-bar">
      <span class="seg seg-main" />
      <span class="seg seg-a" />
      <span class="seg seg-b" />
      <span class="seg seg-c" />
    </div>
    <div class="lcars-elbow-inner" />
  </div>
</template>
