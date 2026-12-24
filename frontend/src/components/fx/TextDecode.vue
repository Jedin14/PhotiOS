<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { prefersReducedMotion } from './motion'

/** Text that resolves out of scrambled letters whenever it changes. */
const props = defineProps<{ text: string }>()

const LETTERS = 'abcdefghijkmnopqrstuvwxyz0123456789'
const DURATION = 420

const shown = ref(props.text)
let frame = 0

function decode(text: string) {
  cancelAnimationFrame(frame)
  if (prefersReducedMotion() || document.hidden) {
    shown.value = text
    return
  }
  const start = performance.now()
  const step = (now: number) => {
    const progress = Math.min(1, (now - start) / DURATION)
    const settled = Math.floor(progress * text.length)
    let next = text.slice(0, settled)
    for (let i = settled; i < text.length; i++) {
      next += /[\p{L}\p{N}]/u.test(text[i]) ? LETTERS[Math.floor(Math.random() * LETTERS.length)] : text[i]
    }
    shown.value = next
    if (progress < 1) frame = requestAnimationFrame(step)
  }
  frame = requestAnimationFrame(step)
}

watch(() => props.text, decode, { immediate: true })
onUnmounted(() => cancelAnimationFrame(frame))
</script>

<template>
  <span class="text-decode">
    <!-- The real text sets the width and is what screen readers get. -->
    <span class="text-decode-real">{{ text }}</span>
    <span
      class="text-decode-shown"
      aria-hidden="true"
    >{{ shown }}</span>
  </span>
</template>

<style scoped>
.text-decode {
  display: inline-grid;
  max-width: 100%;
}

.text-decode > span {
  grid-area: 1 / 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.text-decode-real { opacity: 0; }
</style>
