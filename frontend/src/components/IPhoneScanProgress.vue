<script setup lang="ts">
import { computed } from 'vue'
import { ArrowLeft } from '@lucide/vue'
import { phones, unlockHint } from '@/utils/phones'
import Button from './ui/button/Button.vue'
import CheckDraw from './fx/CheckDraw.vue'
import Odometer from './fx/Odometer.vue'
import PhotoThumb from './fx/PhotoThumb.vue'
import TextDecode from './fx/TextDecode.vue'
import { vMagnetic } from './fx/motion'

/** Full-screen progress of the running scan. */
const { state, photos, scanPercent, scanPace } = phones

const CIRCUMFERENCE = 2 * Math.PI * 54

const title = computed(() => {
  switch (state.scan?.phase) {
    case 'waiting': return 'Waiting for your phone'
    case 'listing': return 'Looking for photos'
    case 'done': return 'Done'
    default: return 'Comparing with Google Photos'
  }
})

const coverage = computed(() => {
  const scan = state.scan
  if (scan?.phase !== 'checking') return ''
  if (scan.largeLeft > 0) {
    return `All photos are done. ${scan.largeLeft.toLocaleString()} large video${scan.largeLeft === 1 ? '' : 's'} left.`
  }
  if (scan.checkedTo === 0 || photos.value.length === 0) return ''
  const date = new Date(scan.checkedTo).toLocaleDateString(undefined, { dateStyle: 'medium' })
  return `Done back to ${date}. You can stop here and keep what was found.`
})

// Originals and converted copies count as different photos. If the converted ones
// are already in Google Photos, switching would upload everything twice, so the
// tip is only for people who are just starting.
const suggestOriginals = computed(() => {
  const scan = state.scan
  return !!scan && scan.phase === 'checking' && scan.converting
    && scan.scanned >= 20 && scan.synced < scan.scanned * 0.05
})

const latest = computed(() => photos.value.slice(-4).reverse())
</script>

<template>
  <div class="scan">
    <button
      type="button"
      class="scan-back"
      @click="state.view = 'home'"
    >
      <ArrowLeft :size="16" />
      Keep scanning in the background
    </button>

    <div
      v-if="state.scan"
      class="scan-body"
    >
      <div class="scan-ring">
        <svg viewBox="0 0 140 140">
          <circle
            cx="70"
            cy="70"
            r="54"
            class="ring-track"
          />
          <circle
            cx="70"
            cy="70"
            r="54"
            class="ring-fill"
            :stroke-dasharray="CIRCUMFERENCE"
            :stroke-dashoffset="CIRCUMFERENCE * (1 - scanPercent / 100)"
          />
        </svg>
        <div class="scan-ring-center">
          <CheckDraw
            v-if="state.scan.phase === 'done'"
            :size="44"
          />
          <template v-else-if="state.scan.phase === 'checking'">
            <span class="scan-number"><Odometer :value="scanPercent" />%</span>
          </template>
          <template v-else>
            <Odometer
              class="scan-number"
              :value="state.scan.total"
            />
            <span class="scan-unit">found</span>
          </template>
        </div>
      </div>

      <div class="scan-text">
        <h2><TextDecode :text="title" /></h2>
        <p v-if="state.scan.phase === 'waiting'">
          {{ unlockHint(state.scan.device) }}
        </p>
        <p v-else>
          {{ state.scan.scanned.toLocaleString() }} of {{ state.scan.total.toLocaleString() }} on {{ state.scan.device.name }}
        </p>
        <p v-if="scanPace">
          {{ scanPace }}
        </p>
      </div>

      <TransitionGroup
        tag="div"
        name="latest"
        class="scan-latest"
        aria-hidden="true"
      >
        <PhotoThumb
          v-for="photo in latest"
          :key="photo.path"
          class="scan-latest-item"
          :path="photo.path"
          alt=""
        />
      </TransitionGroup>

      <p
        v-if="coverage"
        class="scan-coverage"
      >
        {{ coverage }}
      </p>
      <p
        v-if="suggestOriginals"
        class="scan-tip"
      >
        This iPhone may be converting every photo, which is slow. For next time, open its Photos settings and set
        <strong>Transfer to Mac or PC</strong> to <strong>Keep Originals</strong>.
      </p>
    </div>

    <div class="scan-actions">
      <Button
        v-if="photos.length > 0"
        v-magnetic
        class="gap-1"
        @click="state.view = 'photos'"
      >
        Show <Odometer :value="photos.length" /> new
      </Button>
      <Button
        variant="ghost"
        @click="phones.stopScan()"
      >
        {{ photos.length > 0 ? 'Stop and keep these' : 'Stop scanning' }}
      </Button>
    </div>
  </div>
</template>

<style scoped>
.scan {
  display: flex;
  flex-direction: column;
  align-items: center;
  width: 100%;
  height: 100%;
  padding: 14px 16px 22px;
}

.scan-back {
  display: inline-flex;
  align-items: center;
  align-self: flex-start;
  gap: 7px;
  padding: 7px 10px;
  border-radius: 9px;
  color: oklch(0.78 0.01 260);
  font-size: 12px;
  cursor: pointer;
}

.scan-back:hover { background: oklch(1 0 0 / 7%); }
.scan-back:focus-visible { outline: 2px solid var(--ring); }

.scan-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 20px;
  min-height: 0;
}

.scan-ring { position: relative; width: 156px; height: 156px; }
.scan-ring svg { width: 100%; height: 100%; rotate: -90deg; }
circle { fill: none; stroke-width: 7; }
.ring-track { stroke: oklch(1 0 0 / 7%); }

.ring-fill {
  stroke: var(--primary);
  stroke-linecap: round;
  transition: stroke-dashoffset 500ms cubic-bezier(0.4, 0, 0.2, 1);
}

.scan-ring-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  color: oklch(0.96 0 0);
}

.scan-number { display: inline-flex; font-size: 30px; font-weight: 700; line-height: 1.2; }
.scan-unit { color: oklch(0.65 0.02 260); font-size: 12px; }

.scan-text { max-width: 320px; text-align: center; }
.scan-text h2 { color: oklch(0.95 0 0); font-size: 17px; font-weight: 650; }

.scan-text p {
  margin-top: 2px;
  color: oklch(0.7 0.02 260);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}

.scan-coverage {
  max-width: 300px;
  color: oklch(0.78 0.01 260);
  font-size: 12px;
  text-align: center;
}

.scan-tip {
  max-width: 340px;
  padding: 10px 14px;
  border: 1px solid oklch(0.8 0.12 80 / 22%);
  border-radius: 12px;
  color: oklch(0.86 0.09 85);
  background: oklch(0.8 0.12 80 / 9%);
  font-size: 12px;
  line-height: 1.45;
}

.scan-latest {
  position: relative;
  display: flex;
  justify-content: center;
  height: 68px;
}

.scan-latest-item {
  width: 68px !important;
  height: 68px !important;
  margin-inline: 4px;
  border-radius: 12px;
}

.latest-move, .latest-enter-active { transition: transform 420ms cubic-bezier(0.16, 1, 0.3, 1), opacity 300ms; }
.latest-leave-active { position: absolute; right: 0; transition: transform 300ms, opacity 200ms; }
.latest-enter-from { opacity: 0; transform: translateX(-40px) scale(0.8); }
.latest-leave-to { opacity: 0; transform: scale(0.8); }

.scan-actions { display: flex; flex-direction: column; gap: 6px; min-width: 200px; }

@media (prefers-reduced-motion: reduce) {
  .latest-move, .latest-enter-active, .latest-leave-active, .ring-fill { transition: none; }
}
</style>
