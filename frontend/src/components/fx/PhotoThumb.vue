<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { ImageOff } from '@lucide/vue'
import { photoUrl } from '@/utils/phones'

/** A thumbnail that takes over from a shimmering placeholder once it is ready. */
const props = defineProps<{ path: string, alt: string }>()

const src = ref('')
const status = ref<'loading' | 'ready' | 'failed'>('loading')
let timer: ReturnType<typeof setTimeout> | undefined

watch(() => props.path, (path) => {
  clearTimeout(timer)
  src.value = ''
  status.value = 'loading'
  // While scrolling fast, cells come and go before this fires, and the phone's
  // photos that nobody stops to look at are never decoded.
  timer = setTimeout(() => { src.value = photoUrl(path, 320) }, 70)
}, { immediate: true })

onUnmounted(() => clearTimeout(timer))
</script>

<template>
  <div
    class="photo-thumb"
    :class="status"
  >
    <span
      v-if="status !== 'failed'"
      class="photo-thumb-skeleton"
    />
    <ImageOff
      v-else
      :size="18"
      class="photo-thumb-failed"
    />
    <img
      v-if="src && status !== 'failed'"
      :src="src"
      :alt="alt"
      decoding="async"
      draggable="false"
      @load="status = 'ready'"
      @error="status = 'failed'"
    >
  </div>
</template>

<style scoped>
.photo-thumb {
  position: relative;
  display: grid;
  place-items: center;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: oklch(0.19 0.01 260);
}

img, .photo-thumb-skeleton {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

img {
  object-fit: cover;
  opacity: 0;
  scale: 1.04;
  transition: opacity 260ms ease-out, scale 420ms cubic-bezier(0.16, 1, 0.3, 1);
}

.ready img { opacity: 1; scale: 1; }

.photo-thumb-skeleton {
  background: linear-gradient(100deg, transparent 30%, oklch(1 0 0 / 7%) 50%, transparent 70%);
  background-size: 250% 100%;
  animation: thumb-shimmer 1.4s linear infinite;
  transition: opacity 260ms;
}

.ready .photo-thumb-skeleton { opacity: 0; animation: none; }
.photo-thumb-failed { color: oklch(0.45 0.02 260); }

@keyframes thumb-shimmer {
  from { background-position: 125% 0; }
  to { background-position: -125% 0; }
}

@media (prefers-reduced-motion: reduce) {
  .photo-thumb-skeleton { animation: none; }
  img { transition: none; }
}
</style>
