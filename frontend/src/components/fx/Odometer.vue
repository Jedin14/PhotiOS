<script setup lang="ts">
import { computed } from 'vue'

/** A number whose digits roll to their new value. */
const props = defineProps<{ value: number }>()

const text = computed(() => Math.max(0, Math.round(props.value)).toLocaleString())
// Keyed from the right, so the ones stay the ones when the number grows.
const characters = computed(() =>
  Array.from(text.value, (character, index) => ({ character, key: text.value.length - index })))
</script>

<template>
  <span
    class="odometer"
    role="text"
    :aria-label="text"
  >
    <template
      v-for="{ character, key } in characters"
      :key="key"
    >
      <span
        v-if="character >= '0' && character <= '9'"
        class="odometer-window"
        aria-hidden="true"
      >
        <span
          class="odometer-reel"
          :style="{ transform: `translateY(${-10 * Number(character)}%)` }"
        ><span
          v-for="digit in 10"
          :key="digit"
        >{{ digit - 1 }}</span></span>
      </span>
      <span
        v-else
        aria-hidden="true"
      >{{ character }}</span>
    </template>
  </span>
</template>

<style scoped>
.odometer {
  display: inline-flex;
  font-variant-numeric: tabular-nums;
  vertical-align: bottom;
}

.odometer-window {
  display: inline-block;
  height: 1lh;
  overflow: hidden;
}

.odometer-reel {
  display: flex;
  flex-direction: column;
  transition: transform 450ms cubic-bezier(0.16, 1, 0.3, 1);
}

.odometer-reel > span {
  height: 1lh;
  text-align: center;
}

@media (prefers-reduced-motion: reduce) {
  .odometer-reel { transition: none; }
}
</style>
