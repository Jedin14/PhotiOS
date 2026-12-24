<script setup lang="ts">
/** A button that turns into its own progress bar while it works. */
defineProps<{
  busy: boolean
  /** 0 to 100, or null when the amount of work is not known yet. */
  percent?: number | null
}>()
</script>

<template>
  <button
    type="button"
    class="progress-button"
    :class="{ busy, unknown: busy && percent == null }"
    style="--wails-draggable: none"
  >
    <span
      class="progress-button-fill"
      :style="{ transform: `scaleX(${busy && percent != null ? percent / 100 : 0})` }"
    />
    <span class="progress-button-label"><slot /></span>
  </button>
</template>

<style scoped>
.progress-button {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 32px;
  min-width: 84px;
  padding: 0 14px;
  overflow: hidden;
  border-radius: 9px;
  color: var(--primary-foreground);
  background: var(--primary);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: background 250ms, color 250ms, border-radius 350ms cubic-bezier(0.16, 1, 0.3, 1),
    scale 120ms, translate 250ms cubic-bezier(0.16, 1, 0.3, 1);
}

.progress-button:active { scale: 0.96; }
.progress-button:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
.progress-button:disabled { opacity: 0.5; cursor: default; }

.progress-button.busy {
  border-radius: 16px;
  color: var(--foreground);
  background: color-mix(in oklab, var(--primary) 18%, transparent);
}

.progress-button-fill {
  position: absolute;
  inset: 0;
  background: color-mix(in oklab, var(--primary) 45%, transparent);
  transform-origin: left;
  transition: transform 300ms ease-out;
}

/* A soft sweep while the amount of work is unknown. */
.unknown .progress-button-fill {
  transform: none !important;
  background: linear-gradient(90deg, transparent, color-mix(in oklab, var(--primary) 45%, transparent), transparent);
  animation: progress-button-sweep 1.3s ease-in-out infinite;
}

@keyframes progress-button-sweep {
  from { translate: -100% 0; }
  to { translate: 100% 0; }
}

.progress-button-label {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-variant-numeric: tabular-nums;
}

@media (prefers-reduced-motion: reduce) {
  .unknown .progress-button-fill { animation: none; }
}
</style>
