<script setup lang="ts">
import { ref } from 'vue'

/** A row that can be swiped left to run an action, such as hiding it. */
defineProps<{ label: string }>()
const emit = defineEmits<{ action: [] }>()

const TRIGGER = 96
const offset = ref(0)
const dragging = ref(false)
let startX = 0
let pointer = -1

function down(event: PointerEvent) {
  if (event.button !== 0 || (event.target as Element).closest('button')) return
  pointer = event.pointerId
  startX = event.clientX
}

function move(event: PointerEvent) {
  if (event.pointerId !== pointer) return
  const distance = event.clientX - startX
  if (!dragging.value) {
    if (distance > -6) return
    dragging.value = true
    ;(event.currentTarget as Element).setPointerCapture(pointer)
  }
  // Pulling past the trigger point gets heavier.
  const pull = Math.max(0, -distance)
  offset.value = -(pull < TRIGGER ? pull : TRIGGER + (pull - TRIGGER) * 0.35)
}

function end(event: PointerEvent) {
  if (event.pointerId !== pointer) return
  pointer = -1
  if (!dragging.value) return
  dragging.value = false
  if (event.type === 'pointerup' && offset.value <= -TRIGGER) emit('action')
  offset.value = 0
}
</script>

<template>
  <div class="swipe-row">
    <div
      class="swipe-action"
      :class="{ armed: offset <= -TRIGGER }"
      :style="{ opacity: offset < 0 ? 1 : 0 }"
      aria-hidden="true"
    >
      {{ label }}
    </div>
    <div
      class="swipe-content"
      :class="{ dragging }"
      :style="{ transform: offset ? `translateX(${offset}px)` : undefined }"
      @pointerdown="down"
      @pointermove="move"
      @pointerup="end"
      @pointercancel="end"
    >
      <slot />
    </div>
  </div>
</template>

<style scoped>
.swipe-row {
  position: relative;
  overflow: hidden;
  border-radius: 14px;
}

.swipe-action {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  padding-right: 26px;
  border-radius: inherit;
  color: oklch(0.8 0 0);
  background: oklch(1 0 0 / 6%);
  font-size: 12px;
  font-weight: 600;
  transition: background 150ms, color 150ms;
}

.swipe-action.armed {
  color: white;
  background: oklch(0.55 0.19 25);
}

.swipe-content {
  position: relative;
  touch-action: pan-y;
  transition: transform 350ms cubic-bezier(0.16, 1, 0.3, 1);
}

.swipe-content.dragging {
  cursor: grabbing;
  transition: none;
}
</style>
