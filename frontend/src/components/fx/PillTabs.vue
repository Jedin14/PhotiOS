<script setup lang="ts" generic="T extends string">
import type { Component } from 'vue'
import { computed } from 'vue'

/** Tabs with a single highlight that glides to the selected one. */
const props = defineProps<{ tabs: { value: T, label: string, icon?: Component }[] }>()
const model = defineModel<T>({ required: true })

const index = computed(() => Math.max(0, props.tabs.findIndex(tab => tab.value === model.value)))

function step(by: number, event: KeyboardEvent) {
  const next = (index.value + by + props.tabs.length) % props.tabs.length
  model.value = props.tabs[next].value
  const buttons = (event.currentTarget as Element).querySelectorAll<HTMLElement>('[role=tab]')
  buttons[next]?.focus()
}
</script>

<template>
  <div
    class="pill-tabs"
    role="tablist"
    :style="{ '--count': tabs.length, '--index': index }"
    @keydown.left.prevent="step(-1, $event)"
    @keydown.right.prevent="step(1, $event)"
  >
    <span
      class="pill-tabs-glide"
      aria-hidden="true"
    />
    <button
      v-for="tab in tabs"
      :key="tab.value"
      type="button"
      role="tab"
      :aria-selected="tab.value === model"
      :tabindex="tab.value === model ? 0 : -1"
      @click="model = tab.value"
    >
      <component
        :is="tab.icon"
        v-if="tab.icon"
        :size="13"
      />
      {{ tab.label }}
    </button>
  </div>
</template>

<style scoped>
.pill-tabs {
  position: relative;
  display: grid;
  grid-template-columns: repeat(var(--count), 1fr);
  padding: 3px;
  border-radius: 10px;
  background: oklch(0.13 0.01 260);
}

.pill-tabs-glide {
  position: absolute;
  top: 3px;
  bottom: 3px;
  left: 3px;
  width: calc((100% - 6px) / var(--count));
  border-radius: 7px;
  background: oklch(0.27 0.01 260);
  box-shadow: 0 1px 4px oklch(0 0 0 / 30%);
  transform: translateX(calc(100% * var(--index)));
  transition: transform 380ms cubic-bezier(0.3, 1.3, 0.5, 1);
}

button {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 7px 6px;
  border-radius: 7px;
  color: oklch(0.7 0 0);
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: color 200ms;
}

button[aria-selected=true] { color: oklch(0.96 0 0); }
button:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; }

@media (prefers-reduced-motion: reduce) {
  .pill-tabs-glide { transition: none; }
}
</style>
