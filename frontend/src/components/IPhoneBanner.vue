<script setup lang="ts">
import { computed } from 'vue'
import { EyeOff, RotateCw, X } from '@lucide/vue'
import { phones, unlockHint, type PhoneDevice } from '@/utils/phones'
import CollapseList from './fx/CollapseList.vue'
import DeviceFan from './fx/DeviceFan.vue'
import ProgressButton from './fx/ProgressButton.vue'
import SwipeRow from './fx/SwipeRow.vue'
import TextDecode from './fx/TextDecode.vue'
import { vMagnetic } from './fx/motion'
import DeviceIcon from './DeviceIcon.vue'

/** The connected phones and cards, each with its own scan button. */
const emit = defineEmits<{ scan: [device: PhoneDevice] }>()

const { state, connectedDevices, visibleDevices, scanPercent, photos, scanOf } = phones

const heading = computed(() => connectedDevices.value.length === 1
  ? 'Connected'
  : `${connectedDevices.value.length} devices connected`)

function status(device: PhoneDevice): string {
  const scan = scanOf(device)
  switch (scan?.phase) {
    case 'waiting': return unlockHint(device)
    case 'listing': return scan.total ? `Found ${scan.total.toLocaleString()} so far` : 'Opening…'
    case 'checking': return `${scan.unsynced.toLocaleString()} new of ${scan.scanned.toLocaleString()} checked`
    case 'done': return `${phones.isConnected(device.id) ? '' : 'Unplugged, '}${photos.value.length.toLocaleString()} new photo${photos.value.length === 1 ? '' : 's'}`
    default: return 'Ready to scan'
  }
}

function buttonText(device: PhoneDevice): string {
  switch (scanOf(device)?.phase) {
    case 'waiting': return 'Waiting…'
    case 'listing': return 'Listing…'
    case 'checking': return `${scanPercent.value}%`
    case 'done': return 'View'
    default: return 'Scan'
  }
}

function press(device: PhoneDevice) {
  const scan = scanOf(device)
  if (!scan) emit('scan', device)
  else state.view = scan.running ? 'scan' : 'photos'
}
</script>

<template>
  <section
    v-if="visibleDevices.length > 0 || state.hidden.length > 0"
    class="devices"
    style="--wails-draggable: none"
  >
    <header
      v-if="connectedDevices.length > 0"
      class="devices-header"
    >
      <DeviceFan :devices="connectedDevices" />
      <TextDecode :text="heading" />
    </header>

    <CollapseList>
      <div
        v-for="device in visibleDevices"
        :key="device.id"
      >
        <SwipeRow
          label="Hide"
          @action="phones.hideDevice(device.id)"
        >
          <div class="device-card">
            <div
              class="device-icon"
              :class="{ waiting: scanOf(device)?.phase === 'waiting' }"
            >
              <DeviceIcon :kind="device.kind" />
            </div>
            <div class="device-text">
              <TextDecode
                class="device-name"
                :text="device.name"
              />
              <span
                class="device-status"
                :class="{ hint: scanOf(device)?.phase === 'waiting' }"
                role="status"
              >{{ status(device) }}</span>
            </div>
            <ProgressButton
              v-magnetic
              :busy="scanOf(device)?.running ?? false"
              :percent="scanOf(device)?.phase === 'checking' ? scanPercent : null"
              @click="press(device)"
            >
              {{ buttonText(device) }}
            </ProgressButton>
            <button
              v-if="scanOf(device)?.phase === 'done' && phones.isConnected(device.id)"
              type="button"
              class="device-close"
              :aria-label="`Scan ${device.name} again`"
              title="Scan again"
              @click="emit('scan', device)"
            >
              <RotateCw :size="13" />
            </button>
            <button
              type="button"
              class="device-close"
              :aria-label="scanOf(device)?.running ? 'Stop scanning' : `Hide ${device.name}`"
              :title="scanOf(device)?.running ? 'Stop scanning' : 'Hide'"
              @click="scanOf(device)?.running ? phones.stopScan() : phones.hideDevice(device.id)"
            >
              <X :size="14" />
            </button>
          </div>
        </SwipeRow>
      </div>
    </CollapseList>

    <button
      v-if="state.hidden.length > 0"
      type="button"
      class="devices-hidden"
      @click="phones.showHidden()"
    >
      <EyeOff :size="12" />
      {{ state.hidden.length }} hidden. Show again
    </button>
  </section>
</template>

<style scoped>
.devices {
  display: flex;
  flex-direction: column;
  width: 100%;
}

.devices-header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 2px 4px 10px;
  color: oklch(0.72 0.02 260);
  font-size: 12px;
  font-weight: 500;
}

.device-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 8px 10px 12px;
  border: 1px solid oklch(1 0 0 / 9%);
  border-radius: 14px;
  background: oklch(0.21 0.012 265);
}

.device-icon {
  display: grid;
  flex-shrink: 0;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  color: white;
  background: linear-gradient(135deg, oklch(0.55 0.15 162), oklch(0.45 0.12 180));
  transition: background 300ms;
}

.device-icon.waiting { background: oklch(0.5 0.11 70); }

.device-text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.device-name {
  color: oklch(0.95 0 0);
  font-size: 13px;
  font-weight: 600;
}

.device-status {
  overflow: hidden;
  color: oklch(0.7 0.02 260);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.device-status.hint {
  color: oklch(0.84 0.12 80);
  white-space: normal;
}

.device-close {
  display: grid;
  flex-shrink: 0;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 8px;
  color: oklch(0.65 0.02 260);
  cursor: pointer;
  transition: background 150ms, color 150ms;
}

.device-close:hover { color: oklch(0.9 0 0); background: oklch(1 0 0 / 10%); }
.device-close:focus-visible, .devices-hidden:focus-visible { outline: 2px solid var(--ring); }

.devices-hidden {
  display: inline-flex;
  align-items: center;
  align-self: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 8px;
  color: oklch(0.7 0.02 260);
  font-size: 11px;
  cursor: pointer;
}

.devices-hidden:hover { background: oklch(1 0 0 / 6%); }
</style>
