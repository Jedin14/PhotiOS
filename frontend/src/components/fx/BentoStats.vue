<script setup lang="ts">
import Odometer from './Odometer.vue'

/** Stat tiles that assemble themselves one after another. The first is wide. */
defineProps<{
  stats: { label: string, value: number, tone?: 'good' | 'new' | 'bad' }[]
}>()
</script>

<template>
  <div class="bento">
    <div
      v-for="(stat, index) in stats"
      :key="stat.label"
      class="bento-tile"
      :class="stat.tone"
      :style="{ '--i': index }"
    >
      <Odometer
        class="bento-value"
        :value="stat.value"
      />
      <span class="bento-label">{{ stat.label }}</span>
    </div>
  </div>
</template>

<style scoped>
.bento {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: 1fr;
  gap: 6px;
  width: 100%;
}

.bento-tile {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 8px 12px;
  border: 1px solid oklch(1 0 0 / 7%);
  border-radius: 12px;
  background: oklch(1 0 0 / 4%);
  animation: bento-build 480ms cubic-bezier(0.22, 1.2, 0.36, 1) calc(var(--i) * 70ms) both;
}

.bento-tile:first-child {
  grid-column: span 2;
}

.bento-value {
  color: oklch(0.93 0 0);
  font-size: 17px;
  font-weight: 700;
  line-height: 1.3;
}

.good .bento-value { color: oklch(0.76 0.16 162); }
.new .bento-value { color: oklch(0.82 0.14 75); }
.bad .bento-value { color: oklch(0.72 0.18 25); }

.bento-label {
  overflow: hidden;
  color: oklch(0.65 0.02 260);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@keyframes bento-build {
  from { opacity: 0; transform: translateY(10px) scale(0.92); }
}

@media (prefers-reduced-motion: reduce) {
  .bento-tile { animation: none; }
}
</style>
