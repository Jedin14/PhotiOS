<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Folder, Layers, Sparkles, Upload, X } from '@lucide/vue'
import { useToastFloor } from '@/utils/toastFloor'
import Button from './ui/button/Button.vue'
import Input from './ui/input/Input.vue'
import Label from './ui/label/Label.vue'
import Odometer from './fx/Odometer.vue'
import PillTabs from './fx/PillTabs.vue'
import { vMagnetic } from './fx/motion'

export type AlbumChoice = { mode: 'name', name: string } | { mode: 'auto' }

/** Asks which album to upload to. Grows out of the button that opened it. */
defineProps<{ count: number, originX: number }>()
const emit = defineEmits<{ confirm: [choice: AlbumChoice], close: [] }>()

const sheet = ref<HTMLElement | null>(null)
useToastFloor(sheet)

const month = (offset: number) => {
  const now = new Date()
  return new Date(now.getFullYear(), now.getMonth() + offset, 1)
    .toLocaleDateString('en-US', { month: 'long', year: 'numeric' })
}
const suggestions = [month(0), month(-1), 'Phone Photos']

const tab = ref<'new' | 'existing' | 'auto'>('new')
const tabs = [
  { value: 'new' as const, label: 'New album', icon: Sparkles },
  { value: 'existing' as const, label: 'Existing', icon: Folder },
  { value: 'auto' as const, label: 'By folder', icon: Layers },
]
const newName = ref(suggestions[0])
const existingAlbum = ref('')
// Google only accepts an album's key, which is part of its web address. A name
// would create a second album called the same.
const albumKey = computed(() => existingAlbum.value.match(/AF1Qip[\w-]+/)?.[0] ?? '')

const choice = computed<AlbumChoice | null>(() => {
  if (tab.value === 'auto') return { mode: 'auto' }
  const name = tab.value === 'new' ? newName.value.trim() : albumKey.value
  return name ? { mode: 'name', name } : null
})

function confirm() {
  if (choice.value) emit('confirm', choice.value)
}

function onKey(event: KeyboardEvent) {
  if (event.key === 'Escape') emit('close')
}
const opener = document.activeElement
onMounted(() => sheet.value?.focus())
onUnmounted(() => (opener as HTMLElement | null)?.focus?.({ preventScroll: true }))
</script>

<template>
  <div
    class="sheet-backdrop"
    @keydown.stop="onKey"
    @pointerdown.stop
    @click.self="emit('close')"
  >
    <div
      ref="sheet"
      class="sheet"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      aria-label="Upload to album"
      :style="{ transformOrigin: `${originX}px 100%` }"
    >
      <header>
        <h3>Upload to album</h3>
        <button
          type="button"
          class="sheet-close"
          aria-label="Close"
          @click="emit('close')"
        >
          <X :size="16" />
        </button>
      </header>

      <PillTabs
        v-model="tab"
        :tabs="tabs"
      />

      <div class="sheet-body">
        <template v-if="tab === 'new'">
          <Label
            for="new-album"
            class="sheet-label"
          >Album name</Label>
          <Input
            id="new-album"
            v-model="newName"
            placeholder="Summer trip"
            @keydown.enter="confirm"
          />
          <div class="chips">
            <button
              v-for="(name, i) in suggestions"
              :key="name"
              type="button"
              class="seq"
              :style="{ '--i': i }"
              :class="{ active: newName === name }"
              @click="newName = name"
            >
              {{ name }}
            </button>
          </div>
        </template>
        <template v-else-if="tab === 'existing'">
          <Label
            for="existing-album"
            class="sheet-label"
          >Album link</Label>
          <Input
            id="existing-album"
            v-model="existingAlbum"
            placeholder="https://photos.google.com/album/AF1Qip…"
            @keydown.enter="confirm"
          />
          <p
            v-if="existingAlbum.trim() && !albumKey"
            class="sheet-error"
          >
            That is not an album link. It should contain “AF1Qip”.
          </p>
          <p v-else>
            Open the album on photos.google.com and copy the address from the browser.
          </p>
        </template>
        <p v-else>
          Each folder on the phone becomes an album with the same name, such as <strong>Camera</strong> or <strong>202612_a</strong>.
        </p>
      </div>

      <Button
        v-magnetic
        class="w-full font-semibold"
        :disabled="!choice"
        @click="confirm"
      >
        <Upload :size="15" />
        Upload <Odometer :value="count" />
      </Button>
    </div>
  </div>
</template>

<style scoped>
.sheet-backdrop {
  position: absolute;
  inset: 0;
  z-index: 60;
  display: flex;
  align-items: flex-end;
  background: oklch(0 0 0 / 60%);
  animation: sheet-fade 200ms ease-out;
}

.sheet {
  display: flex;
  outline: none;
  flex-direction: column;
  gap: 14px;
  width: 100%;
  padding: 16px 18px 20px;
  border-top: 1px solid oklch(1 0 0 / 12%);
  border-radius: 20px 20px 0 0;
  background: oklch(0.19 0.01 265);
  animation: sheet-grow 340ms cubic-bezier(0.16, 1, 0.3, 1);
}

@keyframes sheet-fade { from { opacity: 0; } }
@keyframes sheet-grow { from { opacity: 0; transform: translateY(24px) scale(0.55); } }

header { display: flex; align-items: center; justify-content: space-between; }
h3 { color: oklch(0.95 0 0); font-size: 15px; font-weight: 650; }

.sheet-close {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  color: oklch(0.75 0 0);
  cursor: pointer;
}

.sheet-close:hover { background: oklch(1 0 0 / 10%); }

/* Tall enough for every tab, so the sheet does not jump between them. */
.sheet-body { display: flex; flex-direction: column; gap: 8px; min-height: 96px; }
.sheet-label { color: oklch(0.75 0 0); font-size: 12px; }
.sheet-body p { color: oklch(0.72 0.02 260); font-size: 12px; line-height: 1.5; }
.sheet-body .sheet-error { color: oklch(0.76 0.15 25); }
.sheet-body strong { color: oklch(0.9 0 0); font-weight: 600; }

.chips { display: flex; flex-wrap: wrap; gap: 6px; }

.chips button {
  padding: 4px 10px;
  border: 1px solid oklch(1 0 0 / 12%);
  border-radius: 12px;
  color: oklch(0.82 0 0);
  font-size: 11px;
  cursor: pointer;
  transition: background 150ms, border-color 150ms;
}

.chips button:hover { background: oklch(1 0 0 / 8%); }
.chips button.active { border-color: var(--primary); background: color-mix(in oklab, var(--primary) 18%, transparent); }

@media (prefers-reduced-motion: reduce) {
  .sheet, .sheet-backdrop { animation: none; }
}
</style>
