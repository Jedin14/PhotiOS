<script setup lang="ts">
import { MemoryStick, Smartphone, TabletSmartphone } from '@lucide/vue'
import { computed } from 'vue'

const props = withDefaults(defineProps<{ kind: string, size?: number }>(), { size: 18 })
const icon = computed(() => ({ iphone: Smartphone, android: TabletSmartphone }[props.kind] ?? MemoryStick))
</script>

<template>
  <component
    :is="icon"
    :size="size"
  />
</template>
