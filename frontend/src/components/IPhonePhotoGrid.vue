<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, shallowRef, triggerRef } from 'vue'
import { ArrowLeft, FolderPlus, Maximize2, Play, Upload } from '@lucide/vue'
import { phones, type PhonePhoto } from '@/utils/phones'
import { formatBytes } from '@/utils/format'
import { useToastFloor } from '@/utils/toastFloor'
import AlbumSheet, { type AlbumChoice } from './AlbumSheet.vue'
import PhotoLightbox from './PhotoLightbox.vue'
import BentoStats from './fx/BentoStats.vue'
import CheckDraw from './fx/CheckDraw.vue'
import Odometer from './fx/Odometer.vue'
import PhotoThumb from './fx/PhotoThumb.vue'
import ProgressButton from './fx/ProgressButton.vue'
import TextDecode from './fx/TextDecode.vue'
import { vMagnetic } from './fx/motion'

export interface PhoneUpload {
  paths: string[]
  album: AlbumChoice | null
}

defineProps<{ starting: boolean }>()
const emit = defineEmits<{ upload: [request: PhoneUpload] }>()

const { state, photos, scanPercent } = phones

const stats = computed(() => {
  const scan = state.scan
  return [
    { label: scan?.running ? 'New so far' : 'New', value: photos.value.length, tone: 'new' as const },
    { label: 'Backed up', value: phones.backedUp.value, tone: 'good' as const },
    { label: 'On phone', value: scan?.total ?? 0 },
  ]
})

// ---- Selection ----
// Photos are selected unless listed as an exception, or the other way around, so
// photos that arrive during a scan follow whatever was chosen for all.
const selectNew = ref(true)
const exceptions = shallowRef(new Set<string>())

function isSelected(path: string): boolean {
  return selectNew.value !== exceptions.value.has(path)
}

const selected = computed(() => photos.value.filter(photo => isSelected(photo.path)))
const selectedBytes = computed(() => selected.value.reduce((sum, photo) => sum + photo.size, 0))
const allSelected = computed(() => photos.value.length > 0 && selected.value.length === photos.value.length)

function toggle(path: string) {
  if (!exceptions.value.delete(path)) exceptions.value.add(path)
  triggerRef(exceptions)
}

function toggleAll() {
  selectNew.value = !allSelected.value
  exceptions.value = new Set()
}

// ---- Grid ----
// Only the rows on screen exist in the page, which keeps scrolling smooth with
// tens of thousands of photos.
const GAP = 4
const INFO_HEIGHT = 32
const OVERSCAN = 2

const scroller = ref<HTMLElement | null>(null)
const view = reactive({ width: 0, height: 0, top: 0 })
const entering = ref(true)

const columns = computed(() => Math.max(3, Math.floor(view.width / 170)))
const cellWidth = computed(() => (view.width - GAP * (columns.value - 1)) / columns.value)
const rowHeight = computed(() => cellWidth.value + INFO_HEIGHT + GAP)
const rowCount = computed(() => Math.ceil(photos.value.length / columns.value))
const firstRow = computed(() => Math.max(0, Math.floor(view.top / rowHeight.value) - OVERSCAN))
const lastRow = computed(() => Math.min(rowCount.value, Math.ceil((view.top + view.height) / rowHeight.value) + OVERSCAN))

// Cells that scroll out of view are reused for the ones coming in. The number of
// slots stays the same at every scroll position, so nothing is created or
// destroyed while scrolling.
const slots = computed(() => (Math.ceil(view.height / rowHeight.value) + 1 + 2 * OVERSCAN) * columns.value)

const cells = computed(() => {
  if (view.width === 0) return []
  const start = firstRow.value * columns.value
  return photos.value
    .slice(start, lastRow.value * columns.value)
    .map((photo, i) => ({ photo, index: start + i, slot: (start + i) % slots.value }))
})

let scrollFrame = 0
function onScroll() {
  if (scrollFrame) return
  scrollFrame = requestAnimationFrame(() => {
    scrollFrame = 0
    if (scroller.value) view.top = scroller.value.scrollTop
  })
}

const resizer = new ResizeObserver(([entry]) => {
  view.width = entry.contentRect.width
  view.height = entry.contentRect.height
})
let enterTimer: ReturnType<typeof setTimeout>

onMounted(() => {
  if (scroller.value) resizer.observe(scroller.value)
  enterTimer = setTimeout(() => { entering.value = false }, 900)
})
onUnmounted(() => {
  resizer.disconnect()
  cancelAnimationFrame(scrollFrame)
  clearTimeout(enterTimer)
})

function isVideo(photo: PhonePhoto): boolean {
  return ['.mov', '.mp4', '.m4v', '.3gp', '.mkv', '.webm', '.avi'].includes(photo.extension)
}

// ---- Upload ----
const actionBar = ref<HTMLElement | null>(null)
const albumButton = ref<HTMLElement | null>(null)
useToastFloor(actionBar)

const previewIndex = ref<number | null>(null)
const albumFor = ref<string[] | null>(null)
const albumOriginX = computed(() => {
  const box = albumFor.value && albumButton.value?.getBoundingClientRect()
  return box ? box.left + box.width / 2 : 0
})

function uploadNow(paths: string[]) {
  if (paths.length > 0) emit('upload', { paths, album: null })
}

function confirmAlbum(album: AlbumChoice) {
  const paths = albumFor.value ?? []
  albumFor.value = null
  if (paths.length > 0) emit('upload', { paths, album })
}

const selectedPaths = () => selected.value.map(photo => photo.path)

// ---- Drag to upload ----
// Dragging a photo lifts it, together with the rest of the selection if it is
// part of it, and dropping it on a button uploads just those.
const uploadButton = ref<HTMLElement | null>(null)
const drag = reactive({
  active: false,
  settling: false,
  x: 0,
  y: 0,
  tilt: 0,
  photos: [] as PhonePhoto[],
  target: '' as '' | 'upload' | 'album',
})
let press: { photo: PhonePhoto, id: number, x: number, y: number } | null = null
let suppressClick = false

function onPress(event: PointerEvent, photo: PhonePhoto) {
  suppressClick = false
  if (event.button !== 0 || event.pointerType === 'touch' || drag.settling) return
  if ((event.target as Element).closest('.cell-preview')) return
  press = { photo, id: event.pointerId, x: event.clientX, y: event.clientY }
}

function contains(element: HTMLElement | null, event: PointerEvent): boolean {
  const box = element?.getBoundingClientRect()
  return !!box && event.clientX >= box.left && event.clientX <= box.right
    && event.clientY >= box.top - 12 && event.clientY <= box.bottom + 12
}

function onMove(event: PointerEvent) {
  if (!press || event.pointerId !== press.id) return
  if (!drag.active) {
    if (Math.hypot(event.clientX - press.x, event.clientY - press.y) < 8) return
    drag.active = true
    drag.photos = isSelected(press.photo.path)
      ? [press.photo, ...selected.value.filter(photo => photo !== press?.photo)]
      : [press.photo]
    ;(event.currentTarget as Element).setPointerCapture(event.pointerId)
  }
  drag.tilt = Math.max(-9, Math.min(9, (event.clientX - drag.x) * 0.8))
  drag.x = event.clientX
  drag.y = event.clientY
  drag.target = contains(uploadButton.value, event) ? 'upload' : contains(albumButton.value, event) ? 'album' : ''
}

function onRelease(event: PointerEvent) {
  if (!press || event.pointerId !== press.id) return
  const origin = press
  press = null
  if (!drag.active) return
  suppressClick = true

  const paths = drag.photos.map(photo => photo.path)
  if (event.type === 'pointerup' && drag.target === 'upload') uploadNow(paths)
  else if (event.type === 'pointerup' && drag.target === 'album') albumFor.value = paths
  else {
    // Dropped elsewhere: float back to where it came from.
    drag.settling = true
    drag.tilt = 0
    drag.x = origin.x
    drag.y = origin.y
    setTimeout(() => { drag.active = drag.settling = false }, 260)
    return
  }
  drag.active = false
  drag.target = ''
}

function onCellClick(photo: PhonePhoto) {
  if (suppressClick) suppressClick = false
  else toggle(photo.path)
}
</script>

<template>
  <div
    class="photos"
    @pointermove="onMove"
    @pointerup="onRelease"
    @pointercancel="onRelease"
  >
    <header>
      <button
        type="button"
        class="back"
        aria-label="Back"
        title="Back"
        @click="state.view = 'home'"
      >
        <ArrowLeft :size="17" />
      </button>
      <div class="heading">
        <h2><TextDecode :text="state.scan?.device.name ?? 'Phone'" /></h2>
        <p v-if="state.scan?.running">
          Still scanning, {{ scanPercent }}% done
        </p>
        <p v-else>
          Not in Google Photos yet
        </p>
      </div>
      <button
        type="button"
        class="select-all"
        :aria-pressed="allSelected"
        :disabled="photos.length === 0"
        @click="toggleAll"
      >
        <span
          class="tick"
          :class="{ on: allSelected }"
        ><CheckDraw
          :checked="allSelected"
          :size="11"
        /></span>
        All
      </button>
    </header>

    <BentoStats
      class="stats"
      :stats="stats"
    />

    <div
      ref="scroller"
      class="scroller"
      @scroll.passive="onScroll"
    >
      <p
        v-if="photos.length === 0"
        class="empty"
      >
        Everything here has been uploaded.
      </p>
      <div
        class="grid"
        :style="{
          height: `${rowCount * rowHeight}px`,
          paddingTop: `${firstRow * rowHeight}px`,
          gridTemplateColumns: `repeat(${columns}, 1fr)`,
          gridAutoRows: `${rowHeight - GAP}px`,
        }"
      >
        <div
          v-for="{ photo, index, slot } in cells"
          :key="slot"
          class="cell"
          :class="{
            selected: isSelected(photo.path),
            seq: entering,
            lifted: drag.active && drag.photos[0] === photo,
          }"
          :style="entering ? { '--i': Math.min(index, 18) } : undefined"
          role="checkbox"
          tabindex="0"
          :aria-checked="isSelected(photo.path)"
          :aria-label="photo.fileName"
          @pointerdown="onPress($event, photo)"
          @click="onCellClick(photo)"
          @dblclick="previewIndex = index"
          @keydown.space.prevent="toggle(photo.path)"
          @keydown.enter="previewIndex = index"
        >
          <div class="cell-photo">
            <PhotoThumb
              :path="photo.path"
              :alt="photo.fileName"
            />
            <span
              v-if="isVideo(photo) || photo.isLive"
              class="badge"
            >
              <Play
                v-if="!photo.isLive"
                :size="9"
                fill="currentColor"
              />
              {{ photo.isLive ? 'LIVE' : photo.extension.slice(1).toUpperCase() }}
            </span>
            <button
              type="button"
              class="cell-preview"
              tabindex="-1"
              aria-label="Preview"
              title="Preview"
              @click.stop="previewIndex = index"
              @dblclick.stop
            >
              <Maximize2 :size="12" />
            </button>
            <span
              class="tick cell-tick"
              :class="{ on: isSelected(photo.path) }"
            ><CheckDraw
              :checked="isSelected(photo.path)"
              :size="12"
            /></span>
          </div>
          <div class="cell-info">
            <span>{{ photo.fileName }}</span>
            <small>{{ formatBytes(photo.size) }}</small>
          </div>
        </div>
      </div>
    </div>

    <footer
      ref="actionBar"
      :class="{ receiving: drag.active && !drag.settling }"
    >
      <div class="summary">
        <strong><Odometer :value="selected.length" /> selected</strong>
        <span>{{ formatBytes(selectedBytes) }}</span>
      </div>
      <button
        ref="albumButton"
        v-magnetic
        type="button"
        class="to-album"
        :class="{ target: drag.target === 'album' }"
        :disabled="starting || selected.length === 0"
        @click="albumFor = selectedPaths()"
      >
        <FolderPlus :size="15" />
        To album
      </button>
      <span
        ref="uploadButton"
        class="upload-slot"
        :class="{ target: drag.target === 'upload' }"
      >
        <ProgressButton
          v-magnetic
          class="upload"
          :busy="starting"
          :disabled="!starting && selected.length === 0"
          @click="starting || uploadNow(selectedPaths())"
        >
          <Upload
            v-if="!starting"
            :size="15"
          />
          {{ starting ? 'Starting…' : 'Upload' }}
        </ProgressButton>
      </span>
    </footer>

    <div
      v-if="drag.active"
      class="ghost"
      :class="{ settling: drag.settling, over: drag.target !== '' }"
      :style="{ transform: `translate(${drag.x}px, ${drag.y}px)` }"
      aria-hidden="true"
    >
      <div
        class="ghost-stack"
        :style="{ rotate: `${drag.tilt}deg` }"
      >
        <PhotoThumb
          v-for="(photo, i) in drag.photos.slice(0, 3)"
          :key="photo.path"
          class="ghost-photo"
          :style="{ '--i': i }"
          :path="photo.path"
          alt=""
        />
        <span
          v-if="drag.photos.length > 1"
          class="ghost-count"
        >{{ drag.photos.length.toLocaleString() }}</span>
      </div>
    </div>

    <PhotoLightbox
      v-if="previewIndex !== null"
      v-model:index="previewIndex"
      :photos="photos"
      :is-selected="isSelected"
      @toggle="toggle"
      @close="previewIndex = null"
    />

    <AlbumSheet
      v-if="albumFor"
      :count="albumFor.length"
      :origin-x="albumOriginX"
      @confirm="confirmAlbum"
      @close="albumFor = null"
    />
  </div>
</template>

<style scoped>
.photos {
  position: relative;
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  overflow: hidden;
  user-select: none;
}

header { display: flex; align-items: center; gap: 10px; padding: 12px 14px 10px; }
.heading { flex: 1; min-width: 0; }
.heading h2 { color: oklch(0.96 0 0); font-size: 16px; font-weight: 700; line-height: 1.25; }
.heading p { color: oklch(0.7 0.02 260); font-size: 11px; font-variant-numeric: tabular-nums; }

.back, .select-all {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  height: 34px;
  border-radius: 10px;
  color: oklch(0.88 0 0);
  background: oklch(1 0 0 / 7%);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: background 150ms, scale 120ms;
}

.back { width: 34px; }
.select-all { gap: 7px; padding: 0 12px 0 9px; }
.back:hover, .select-all:hover { background: oklch(1 0 0 / 13%); }
.back:active, .select-all:active { scale: 0.95; }

.stats { padding: 0 14px 10px; }

/* ---- Grid ---- */
.scroller {
  flex: 1;
  min-height: 0;
  margin: 0 12px;
  overflow: hidden auto;
  scrollbar-gutter: stable;
  scrollbar-width: thin;
}

.empty { padding: 48px 20px; color: oklch(0.7 0.02 260); font-size: 13px; text-align: center; }

.grid {
  display: grid;
  align-content: start;
  gap: 4px;
  box-sizing: border-box;
}

.cell {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  border-radius: 10px;
  background: oklch(0.17 0.01 260);
  cursor: pointer;
  contain: strict;
  transition: scale 200ms cubic-bezier(0.16, 1, 0.3, 1), opacity 200ms;
}

.cell:active { scale: 0.96; }
.cell:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; }
.cell.lifted { opacity: 0.35; scale: 0.94; }

.cell::after {
  position: absolute;
  inset: 0;
  border: 2px solid var(--primary);
  border-radius: inherit;
  opacity: 0;
  content: '';
  pointer-events: none;
  transition: opacity 150ms;
}

.cell.selected::after { opacity: 1; }
.cell-photo { position: relative; flex: 1; min-height: 0; }

.cell-info {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  height: 32px;
  padding: 0 8px;
}

.cell-info span {
  overflow: hidden;
  color: oklch(0.86 0 0);
  font-size: 10px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cell-info small { flex-shrink: 0; color: oklch(0.63 0.02 260); font-size: 9px; }

.tick {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border: 2px solid oklch(1 0 0 / 45%);
  border-radius: 50%;
  color: oklch(0.2 0.03 162);
  transition: background 160ms, border-color 160ms;
}

.tick.on { border-color: var(--primary); background: var(--primary); }

.cell-tick {
  position: absolute;
  top: 6px;
  right: 6px;
  width: 21px;
  height: 21px;
  background: oklch(0 0 0 / 35%);
}

.badge {
  position: absolute;
  bottom: 5px;
  left: 5px;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 5px;
  border-radius: 5px;
  color: white;
  background: oklch(0 0 0 / 62%);
  font-size: 9px;
  font-weight: 700;
}

.cell-preview {
  position: absolute;
  top: 6px;
  left: 6px;
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 7px;
  color: white;
  background: oklch(0 0 0 / 55%);
  opacity: 0;
  cursor: pointer;
  transition: opacity 150ms;
}

.cell:is(:hover, :focus-visible) .cell-preview { opacity: 1; }

/* ---- Actions ---- */
footer {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 14px 14px;
  border-top: 1px solid oklch(1 0 0 / 8%);
  background: oklch(0.16 0.008 265);
}

.summary {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  color: oklch(0.7 0.02 260);
  font-size: 11px;
}

.summary strong {
  display: inline-flex;
  gap: 0.3em;
  color: oklch(0.93 0 0);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.2;
  white-space: nowrap;
}

.to-album {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 38px;
  padding: 0 14px;
  border-radius: 11px;
  color: oklch(0.92 0 0);
  background: oklch(1 0 0 / 10%);
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: background 150ms, scale 200ms, translate 250ms cubic-bezier(0.16, 1, 0.3, 1);
}

.to-album:hover { background: oklch(1 0 0 / 16%); }
.to-album:active { scale: 0.96; }
.to-album:disabled { opacity: 0.45; pointer-events: none; }
.upload-slot { transition: scale 200ms; }
.upload { height: 38px; min-width: 104px; border-radius: 11px; font-size: 13px; }

/* While a photo is being dragged, both buttons show that they accept it. */
.receiving .to-album, .receiving .upload { outline: 2px dashed color-mix(in oklab, var(--primary) 70%, transparent); outline-offset: 3px; }
.to-album.target, .upload-slot.target { scale: 1.08; }

/* ---- Lifted photo ---- */
.ghost {
  position: fixed;
  top: 0;
  left: 0;
  z-index: 40;
  pointer-events: none;
}

.ghost.settling { transition: transform 260ms cubic-bezier(0.16, 1, 0.3, 1); }

.ghost-stack {
  position: relative;
  width: 92px;
  height: 92px;
  margin: -46px 0 0 -46px;
  transition: rotate 200ms ease-out, scale 200ms cubic-bezier(0.3, 1.3, 0.5, 1);
  animation: ghost-lift 220ms cubic-bezier(0.3, 1.3, 0.5, 1);
}

.ghost.over .ghost-stack { scale: 0.62; }
@keyframes ghost-lift { from { scale: 0.7; opacity: 0; } }

.ghost-photo {
  position: absolute !important;
  inset: 0;
  z-index: calc(3 - var(--i));
  border-radius: 12px;
  box-shadow: 0 14px 30px oklch(0 0 0 / 55%);
  transform: rotate(calc(var(--i) * 7deg)) translate(calc(var(--i) * 6px), calc(var(--i) * 3px));
}

.ghost-count {
  position: absolute;
  top: -9px;
  right: -9px;
  z-index: 4;
  min-width: 24px;
  padding: 3px 7px;
  border-radius: 12px;
  color: var(--primary-foreground);
  background: var(--primary);
  font-size: 11px;
  font-weight: 700;
  text-align: center;
}

.back:focus-visible, .select-all:focus-visible, .to-album:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
</style>
