<script setup lang="ts">
import type { PhoneDevice } from '@/utils/phones'
import DeviceIcon from '../DeviceIcon.vue'

/** Connected devices as a stack of avatars that fans out under the pointer. */
defineProps<{ devices: PhoneDevice[] }>()
</script>

<template>
  <ul
    class="device-fan"
    tabindex="0"
    aria-label="Connected devices"
  >
    <TransitionGroup name="fan">
      <li
        v-for="(device, index) in devices.slice(0, 5)"
        :key="device.id"
        :style="{ '--i': index, zIndex: 10 - index }"
        :title="device.name"
      >
        <DeviceIcon
          :kind="device.kind"
          :size="13"
        />
        <span class="sr-only">{{ device.name }}</span>
      </li>
    </TransitionGroup>
  </ul>
</template>

<style scoped>
.device-fan {
  display: flex;
  border-radius: 14px;
  outline-offset: 3px;
}

li {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  color: white;
  background: linear-gradient(135deg, oklch(0.55 0.13 162), oklch(0.42 0.1 185));
  box-shadow: 0 0 0 2px var(--background);
  transition: margin 380ms cubic-bezier(0.3, 1.3, 0.5, 1), rotate 380ms cubic-bezier(0.3, 1.3, 0.5, 1),
    opacity 200ms, scale 250ms;
}

li + li { margin-left: -14px; }

.device-fan:is(:hover, :focus-visible) li + li { margin-left: 5px; }
.device-fan:is(:hover, :focus-visible) li { rotate: calc((var(--i) - 1) * 5deg); }

.fan-enter-from, .fan-leave-to { opacity: 0; scale: 0.4; }

@media (prefers-reduced-motion: reduce) {
  li { transition: none; }
}
</style>
