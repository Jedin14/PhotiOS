<script setup lang="ts">
/** A checkmark that is drawn stroke by stroke when `checked` turns on. */
withDefaults(defineProps<{ checked?: boolean, size?: number }>(), { checked: true, size: 14 })
</script>

<template>
  <svg
    class="check-draw"
    :class="{ checked }"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="3"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path
      d="M5 12.5l4.5 4.5L19 7.5"
      pathLength="1"
    />
  </svg>
</template>

<style scoped>
path {
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
  opacity: 0;
  transition: stroke-dashoffset 120ms ease-in, opacity 0s 120ms;
}

.checked path {
  stroke-dashoffset: 0;
  opacity: 1;
  transition: stroke-dashoffset 260ms cubic-bezier(0.65, 0, 0.35, 1) 40ms, opacity 0s;
}

@media (prefers-reduced-motion: reduce) {
  path, .checked path { transition: none; }
}
</style>
