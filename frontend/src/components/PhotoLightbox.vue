<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight, X } from '@lucide/vue'
import { photoUrl, type PhonePhoto } from '@/utils/phones'
import { formatBytes } from '@/utils/format'
import { useToastFloor } from '@/utils/toastFloor'
import CheckDraw from './fx/CheckDraw.vue'

/** Large preview with the neighbouring photos receding on either side. */
const props = defineProps<{
  photos: PhonePhoto[]
  isSelected: (path: string) => boolean
}>()
const emit = defineEmits<{ toggle: [path: string], close: [] }>()
const index = defineModel<number>('index', { required: true })

const footer = ref<HTMLElement | null>(null)
useToastFloor(footer)

const current = computed(() => props.photos[index.value])
const slides = computed(() => [-2, -1, 0, 1, 2]
  .map(position => ({ position, photo: props.photos[index.value + position] }))
  .filter(slide => slide.photo !== undefined))

const sharp = ref<Record<string, boolean>>({})

function go(by: number) {
  index.value = Math.min(Math.max(index.value + by, 0), props.photos.length - 1)
}

// Photos can leave the list while it is open, for example once uploaded.
watch(() => props.photos.length, (length) => {
  if (length === 0) emit('close')
  else if (index.value >= length) index.value = length - 1
})

function onKey(event: KeyboardEvent) {
  if (event.key === 'Escape') emit('close')
  else if (event.key === 'ArrowRight') go(1)
  else if (event.key === 'ArrowLeft') go(-1)
  else if (event.key === ' ' && current.value) {
    event.preventDefault()
    emit('toggle', current.value.path)
  }
}

// Take the keyboard while open, so that keys do not also reach the grid behind.
const root = ref<HTMLElement | null>(null)
const opener = document.activeElement
onMounted(() => root.value?.focus())
onUnmounted(() => (opener as HTMLElement | null)?.focus?.({ preventScroll: true }))
</script>

<template>
  <div
    v-if="current"
    ref="root"
    class="lightbox"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    :aria-label="current.fileName"
    @keydown.stop="onKey"
    @pointerdown.stop
  >
    <header>
      <div class="lightbox-title">
        <strong>{{ current.fileName }}</strong>
        <span>{{ formatBytes(current.size) }}<template v-if="current.modified"> · {{ new Date(current.modified).toLocaleDateString(undefined, { dateStyle: 'medium' }) }}</template></span>
      </div>
      <button
        type="button"
        class="round"
        aria-label="Close preview"
        title="Close (Esc)"
        @click="emit('close')"
      >
        <X :size="18" />
      </button>
    </header>

    <div
      class="stage"
      @click.self="emit('close')"
    >
      <figure
        v-for="{ position, photo } in slides"
        :key="photo.path"
        :class="{ front: position === 0 }"
        :style="{ '--p': position, '--d': Math.abs(position), zIndex: 5 - Math.abs(position) }"
        @click="go(position)"
      >
        <img
          :src="photoUrl(photo.path, 320)"
          :alt="photo.fileName"
          draggable="false"
        >
        <img
          v-if="position === 0 || sharp[photo.path]"
          class="sharp"
          :class="{ ready: sharp[photo.path] }"
          :src="photoUrl(photo.path, 1080)"
          alt=""
          draggable="false"
          @load="sharp[photo.path] = true"
        >
      </figure>
    </div>

    <footer ref="footer">
      <button
        type="button"
        class="round"
        :disabled="index === 0"
        aria-label="Previous photo"
        @click="go(-1)"
      >
        <ChevronLeft :size="20" />
      </button>
      <button
        type="button"
        class="select"
        :class="{ selected: isSelected(current.path) }"
        :aria-pressed="isSelected(current.path)"
        @click="emit('toggle', current.path)"
      >
        <span class="select-check"><CheckDraw
          :checked="isSelected(current.path)"
          :size="12"
        /></span>
        {{ isSelected(current.path) ? 'Selected' : 'Select' }}
      </button>
      <button
        type="button"
        class="round"
        :disabled="index === photos.length - 1"
        aria-label="Next photo"
        @click="go(1)"
      >
        <ChevronRight :size="20" />
      </button>
    </footer>
  </div>
</template>

<style scoped>
.lightbox {
  position: absolute;
  outline: none;
  inset: 0;
  z-index: 50;
  display: flex;
  flex-direction: column;
  background: oklch(0.11 0.008 265);
  animation: lightbox-in 180ms ease-out;
}

@keyframes lightbox-in { from { opacity: 0; } }

header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px 12px 18px;
}

.lightbox-title { display: flex; flex-direction: column; min-width: 0; }

.lightbox-title strong {
  overflow: hidden;
  color: oklch(0.95 0 0);
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.lightbox-title span { color: oklch(0.7 0.02 260); font-size: 11px; }

.stage {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow: hidden;
  perspective: 900px;
}

figure {
  position: absolute;
  inset: 12px 44px;
  display: grid;
  place-items: center;
  cursor: pointer;
  pointer-events: none;
  /* Each step away from the front moves aside, back and turns inwards. */
  transform: translateX(calc(var(--p) * 58%)) translateZ(calc(var(--d) * -240px)) rotateY(calc(var(--p) * -22deg));
  opacity: calc(1 - var(--d) * 0.42);
  transition: transform 460ms cubic-bezier(0.16, 1, 0.3, 1), opacity 320ms;
}

figure.front { cursor: default; }

figure img {
  grid-area: 1 / 1;
  max-width: 100%;
  max-height: 100%;
  min-height: 0;
  border-radius: 12px;
  object-fit: contain;
  pointer-events: auto;
}

/* The small version is shown at full size until the sharp one is ready. */
figure img:first-child { width: 100%; height: 100%; }
figure .sharp { width: 100%; height: 100%; opacity: 0; transition: opacity 220ms; }
figure .sharp.ready { opacity: 1; }

footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 18px 18px;
}

.round {
  display: grid;
  flex-shrink: 0;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  color: oklch(0.88 0 0);
  background: oklch(1 0 0 / 9%);
  cursor: pointer;
  transition: background 150ms, scale 120ms, opacity 150ms;
}

.round:hover { background: oklch(1 0 0 / 16%); }
.round:active { scale: 0.92; }
.round:disabled { opacity: 0.3; pointer-events: none; }

.select {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 18px 0 12px;
  border-radius: 18px;
  color: oklch(0.88 0 0);
  background: oklch(1 0 0 / 9%);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition: background 200ms, scale 120ms;
}

.select:active { scale: 0.96; }
.select.selected { background: color-mix(in oklab, var(--primary) 30%, transparent); }

.select-check {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border: 2px solid oklch(1 0 0 / 35%);
  border-radius: 50%;
  transition: background 200ms, border-color 200ms;
}

.selected .select-check { border-color: var(--primary); color: var(--primary-foreground); background: var(--primary); }
button:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }

@media (prefers-reduced-motion: reduce) {
  figure, .lightbox { transition: none; animation: none; }
}
</style>
