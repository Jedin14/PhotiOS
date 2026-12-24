<script setup lang="ts">
/** A list whose items fold away when removed, so the rest slides up smoothly. */
withDefaults(defineProps<{ gap?: number }>(), { gap: 8 })
</script>

<template>
  <TransitionGroup
    tag="div"
    name="collapse"
    appear
    class="collapse-list"
    :style="{ '--gap': `${gap}px` }"
  >
    <slot />
  </TransitionGroup>
</template>

<style>
/* Items need a single child element, which is what gets clipped. */
.collapse-list > * {
  display: grid;
  grid-template-rows: 1fr;
  padding-bottom: var(--gap);
}

.collapse-list > * > * {
  min-height: 0;
  min-width: 0;
}

.collapse-enter-active,
.collapse-leave-active {
  transition: grid-template-rows 320ms cubic-bezier(0.16, 1, 0.3, 1),
    padding-bottom 320ms cubic-bezier(0.16, 1, 0.3, 1),
    opacity 200ms ease-out;
}

.collapse-enter-active > *,
.collapse-leave-active > * { overflow: hidden; }

.collapse-enter-from,
.collapse-leave-to {
  grid-template-rows: 0fr !important;
  padding-bottom: 0 !important;
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .collapse-enter-active,
  .collapse-leave-active { transition-duration: 1ms; }
}
</style>
