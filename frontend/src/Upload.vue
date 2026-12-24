<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import Button from "./components/ui/button/Button.vue"
import { Progress } from "./components/ui/progress"
import { ScrollArea } from "./components/ui/scroll-area"
import ThreadProgress from "./components/ThreadProgress.vue"
import { uploadManager } from './utils/UploadManager'
import { formatBytes } from './utils/format'
import { useToastFloor } from './utils/toastFloor'
import CheckDraw from './components/fx/CheckDraw.vue'
import CollapseList from './components/fx/CollapseList.vue'
import Odometer from './components/fx/Odometer.vue'
import { X, Clock, Zap, FolderPlus, AlertTriangle } from '@lucide/vue'

const { state } = uploadManager

const cancelBar = ref<HTMLElement | null>(null)
useToastFloor(cancelBar)

// Elapsed time ticker
const elapsedSeconds = ref(0)
let elapsedInterval: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  elapsedInterval = setInterval(() => {
    if (state.startTime > 0) {
      elapsedSeconds.value = Math.floor((Date.now() - state.startTime) / 1000)
    }
  }, 1000)
})

onUnmounted(() => {
  if (elapsedInterval) {
    clearInterval(elapsedInterval)
  }
})

const threadsList = computed(() => {
  return Array.from(state.threads.values())
    .filter(thread => thread.Status !== 'idle')
    .sort((a, b) => a.WorkerID - b.WorkerID)
})

const progressPercent = computed(() => {
  if (state.totalFiles === 0) return 0
  return Math.round((state.uploadedFiles / state.totalFiles) * 100)
})

// Format speed
const speedDisplay = computed(() => {
  if (state.uploadSpeed <= 0) return '--'
  return formatBytes(state.uploadSpeed) + '/s'
})

// Format elapsed time
const elapsedDisplay = computed(() => {
  const seconds = elapsedSeconds.value
  if (seconds < 60) return `${seconds}s`
  const mins = Math.floor(seconds / 60)
  const secs = seconds % 60
  if (mins < 60) return `${mins}m ${secs}s`
  const hours = Math.floor(mins / 60)
  const remainingMins = mins % 60
  return `${hours}h ${remainingMins}m`
})

// Bytes progress display
const bytesDisplay = computed(() => {
  if (state.totalBytes === 0) return ''
  return `${formatBytes(state.uploadedBytes)} / ${formatBytes(state.totalBytes)}`
})

// Album progress display
const albumProgressPercent = computed(() => {
  if (!state.albumStatus || state.albumStatus.TotalItems === 0) return 0
  return Math.round((state.albumStatus.ItemsAdded / state.albumStatus.TotalItems) * 100)
})

function warningFiles(paths: string[]): string {
  return paths.map(path => path.split(/[\\/]/).pop()).filter(Boolean).join(', ')
}
</script>

<template>
  <div class="flex flex-col h-full w-full px-4 pt-6">
    <!-- Header with file count -->
    <div class="text-center mb-3">
      <p class="text-2xl font-bold tabular-nums">
        <Odometer :value="state.uploadedFiles" /><span class="text-muted-foreground font-normal">/</span><span class="text-muted-foreground">{{ state.totalFiles.toLocaleString() }}</span>
      </p>
      <p class="text-xs text-muted-foreground">
        items processed
      </p>
    </div>

    <!-- Stats row -->
    <div class="flex gap-3 justify-center mb-3 text-xs text-muted-foreground">
      <div class="flex items-center gap-1.5">
        <Zap :size="12" />
        <span class="tabular-nums text-foreground">{{ speedDisplay }}</span>
      </div>
      <span class="text-border">|</span>
      <div class="flex items-center gap-1.5">
        <Clock :size="12" />
        <span class="tabular-nums text-foreground">{{ elapsedDisplay }}</span>
      </div>
    </div>

    <!-- Main progress bar -->
    <div class="mb-4">
      <Progress
        :model-value="progressPercent"
        class="h-2.5"
      />
      <div class="flex justify-between mt-1.5 text-xs text-muted-foreground">
        <span v-if="bytesDisplay">{{ bytesDisplay }}</span>
        <span v-else>&nbsp;</span>
        <span class="font-medium inline-flex"><Odometer :value="progressPercent" />%</span>
      </div>
    </div>

    <!-- Album creation progress -->
    <div
      v-if="state.albumStatus && (state.isCreatingAlbum || state.albumStatus.IsComplete)"
      class="mb-3 p-3 rounded-lg border bg-muted/30"
    >
      <div class="flex items-center gap-2 mb-2">
        <FolderPlus
          v-if="state.isCreatingAlbum"
          :size="14"
          class="text-primary"
        />
        <CheckDraw
          v-else
          class="text-primary"
        />
        <span class="text-sm font-medium">
          {{ state.isCreatingAlbum ? 'Adding to album...' : 'Added to album' }}
        </span>
      </div>
      <p class="text-xs text-muted-foreground mb-1.5">
        {{ state.albumStatus.AlbumName }}
      </p>
      <Progress
        :model-value="albumProgressPercent"
        class="h-1.5"
      />
      <p class="text-xs text-muted-foreground mt-1">
        {{ state.albumStatus.ItemsAdded }} / {{ state.albumStatus.TotalItems }} items
      </p>
    </div>

    <CollapseList
      class="max-h-32 overflow-y-auto"
      :gap="6"
    >
      <div
        v-for="(warning, index) in state.warnings"
        :key="`${warning.Code}-${index}`"
      >
        <div class="flex gap-2 rounded-md bg-amber-500/10 px-2.5 py-2 text-amber-700 dark:text-amber-300">
          <AlertTriangle
            :size="14"
            class="mt-0.5 shrink-0"
          />
          <div class="min-w-0">
            <p class="text-xs leading-snug">
              {{ warning.Message }}
            </p>
            <p class="truncate text-[10px] opacity-75">
              {{ warningFiles(warning.Paths) }}
            </p>
          </div>
        </div>
      </div>
    </CollapseList>

    <!-- Thread list - scrollable -->
    <div class="flex-1 min-h-0 mb-3">
      <p class="text-xs text-muted-foreground mb-1.5">
        Active threads ({{ threadsList.length }})
      </p>
      <ScrollArea class="h-[calc(100%-20px)]">
        <div class="space-y-1.5 pr-3">
          <ThreadProgress
            v-for="(thread, index) in threadsList"
            :key="thread.WorkerID"
            class="seq"
            :style="{ '--i': index }"
            :thread="thread"
          />
        </div>
      </ScrollArea>
    </div>

    <!-- Cancel button - fixed at bottom -->
    <div
      ref="cancelBar"
      class="pb-4"
    >
      <Button
        variant="destructive"
        size="sm"
        class="w-full"
        @click="() => uploadManager.cancelUpload()"
      >
        <X
          :size="14"
          class="mr-1"
        />
        Cancel Upload
      </Button>
    </div>
  </div>
</template>
