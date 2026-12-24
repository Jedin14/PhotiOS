import { Events } from '@wailsio/runtime'
import { computed, reactive, shallowRef } from 'vue'
import { toast } from 'vue-sonner'
import { formatBytes } from './format'
import { IPhoneService, type PhoneDevice, type PhonePhoto } from '../../bindings/app/core'

export type { PhoneDevice, PhonePhoto }

export interface PhoneScan {
  id: number
  device: PhoneDevice
  running: boolean
  phase: 'waiting' | 'listing' | 'checking' | 'done'
  total: number
  scanned: number
  unsynced: number
  synced: number
  bytesTotal: number
  bytesDone: number
  bytesPerSecond: number
  checkedTo: number
  largeLeft: number
  converting: boolean
}

const state = reactive({
  devices: [] as PhoneDevice[],
  /** Why phones cannot be detected on this computer, if that is the case. */
  problem: '',
  /** Devices the user dismissed. They return when plugged in again. */
  hidden: [] as string[],
  scan: null as PhoneScan | null,
  view: 'home' as 'home' | 'scan' | 'photos',
})

// Photo lists can hold tens of thousands of items, so they are replaced as a
// whole instead of being tracked item by item.
const found = shallowRef<PhonePhoto[]>([])
const uploaded = shallowRef<ReadonlySet<string>>(new Set())

const photos = computed(() => {
  const done = uploaded.value
  return done.size === 0 ? found.value : found.value.filter(photo => !done.has(photo.path))
})

const connectedDevices = computed(() => state.devices.filter(device => !state.hidden.includes(device.id)))

// A phone that was unplugged after a scan stays listed while there are photos
// from it to upload, since those are already copied to this computer.
const visibleDevices = computed(() => {
  const scanned = state.scan?.device
  if (!scanned || photos.value.length === 0 || isConnected(scanned.id)) return connectedDevices.value
  return [...connectedDevices.value, scanned]
})

function isConnected(id: string): boolean {
  return state.devices.some(device => device.id === id)
}

/** Photos known to be in Google Photos, including those uploaded just now. */
const backedUp = computed(() => (state.scan?.synced ?? 0) + found.value.length - photos.value.length)

const scanPercent = computed(() => {
  const scan = state.scan
  if (!scan || scan.phase !== 'checking' || scan.total === 0) return 0
  // A long video takes as much time as hundreds of photos, so go by size.
  const done = scan.bytesTotal > 0 ? scan.bytesDone / scan.bytesTotal : scan.scanned / scan.total
  return Math.min(99, Math.floor(done * 100))
})

const scanPace = computed(() => {
  const scan = state.scan
  if (!scan || scan.phase !== 'checking' || scan.bytesPerSecond < 10_000) return ''
  const seconds = (scan.bytesTotal - scan.bytesDone) / scan.bytesPerSecond
  const speed = `${formatBytes(scan.bytesPerSecond, 0)}/s`
  if (seconds < 50) return `${speed}, less than a minute left`
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${speed}, about ${minutes} min left`
  return `${speed}, about ${Math.floor(minutes / 60)} h ${minutes % 60} min left`
})

function plural(count: number, noun: string): string {
  return `${count.toLocaleString()} ${noun}${count === 1 ? '' : 's'}`
}

function applyDevices(next: { devices: PhoneDevice[], problem: string }) {
  const devices = next.devices ?? []
  const isNew = (device: PhoneDevice) => !isConnected(device.id)

  // On the home screen the device card says it all.
  if (state.view !== 'home') {
    for (const device of devices.filter(isNew)) toast(`${device.name} connected`)
  }
  state.hidden = state.hidden.filter(id => devices.some(device => device.id === id))
  state.devices = devices
  state.problem = next.problem ?? ''
}

async function startScan(device: PhoneDevice) {
  const id = Date.now()
  found.value = []
  uploaded.value = new Set()
  state.scan = {
    id,
    device,
    running: true,
    phase: 'listing',
    total: 0,
    scanned: 0,
    unsynced: 0,
    synced: 0,
    bytesTotal: 0,
    bytesDone: 0,
    bytesPerSecond: 0,
    checkedTo: 0,
    largeLeft: 0,
    converting: false,
  }
  try {
    await IPhoneService.ScanPhone(device.id, id)
  } catch (error) {
    if (state.scan?.id === id) state.scan = null
    toast.error(`Could not scan ${device.name}`, {
      description: error instanceof Error ? error.message : String(error),
    })
  }
}

/** Stops the scan and keeps the photos found so far. */
function stopScan() {
  const scan = state.scan
  if (photos.value.length > 0 && scan) {
    scan.running = false
    scan.phase = 'done'
    if (state.view === 'scan') state.view = 'photos'
  } else {
    state.scan = null
    state.view = 'home'
    found.value = []
  }
  void IPhoneService.CancelScan()
}

/** The scan to show for a device, if it is running or has photos left to upload. */
function scanOf(device: PhoneDevice): PhoneScan | null {
  const scan = state.scan
  if (scan?.device.id !== device.id) return null
  return scan.running || photos.value.length > 0 ? scan : null
}

function hideDevice(id: string) {
  if (!isConnected(id)) {
    state.scan = null
    found.value = []
  } else if (!state.hidden.includes(id)) state.hidden = [...state.hidden, id]
}

function showHidden() {
  state.hidden = []
}

function listen() {
  Events.On('phones-changed', event => applyDevices(event.data))

  Events.On('phone-scan-progress', (event) => {
    const scan = state.scan
    const update = event.data
    if (!scan || scan.id !== update.scanId) return
    if (update.photos.length > 0) found.value = found.value.concat(update.photos)
    if (!scan.running) return // stopped, and this was still on its way

    const wasListing = scan.phase !== 'checking'
    scan.phase = update.phase as PhoneScan['phase']
    scan.total = update.total
    scan.scanned = update.scanned
    scan.unsynced = update.unsynced
    scan.synced = update.synced
    scan.bytesTotal = update.bytesTotal
    scan.bytesDone = update.bytesDone
    scan.bytesPerSecond = update.bytesPerSecond
    scan.checkedTo = update.checkedTo
    scan.largeLeft = update.largeLeft
    scan.converting = update.converting
    if (wasListing && scan.phase === 'checking' && scan.total > 0 && state.view === 'home') {
      state.view = 'scan'
    }
  })

  Events.On('phone-scan-complete', (event) => {
    const scan = state.scan
    const result = event.data
    if (!scan || scan.id !== result.scanId) return
    scan.running = false
    scan.phase = 'done'
    finishScan(scan, result)
  })

  // Keep uploaded photos from being offered again.
  Events.On('FileStatus', (event) => {
    const { IsError, Skipped, SkipCode, Path, Paths } = event.data
    if (IsError || (Skipped && !SkipCode.startsWith('remote-'))) return
    const next = new Set(uploaded.value)
    for (const path of Paths?.length ? Paths : [Path]) next.add(path)
    uploaded.value = next
  })
}

function finishScan(scan: PhoneScan, result: { total: number, unsynced: number, unreadable: number, unchecked: number, problem: string, detail: string }) {
  const name = scan.device.name
  const hasPhotos = photos.value.length > 0

  // Do not pull the user out of whatever they are doing on another screen.
  if (state.view === 'scan') state.view = hasPhotos ? 'photos' : 'home'

  const notes: string[] = []
  if (result.unreadable > 0) {
    const hint = scan.device.kind === 'iphone' ? ' Photos kept only in iCloud have to be downloaded to the phone first.' : ''
    notes.push(`${plural(result.unreadable, 'item')} could not be read.${hint}`)
  }
  if (result.unchecked > 0) {
    notes.push(`${plural(result.unchecked, 'photo')} could not be checked with Google, so they may already be backed up.`)
  }
  const description = notes.join(' ') || undefined

  switch (result.problem) {
    case '':
      if (result.total === 0 && result.unreadable === 0) toast(`No photos found on ${name}`)
      else if (!hasPhotos && result.unreadable === 0) toast.success(`Everything on ${name} is backed up`)
      else if (description) toast.warning('Scan finished with a few gaps', { description })
      else if (state.view !== 'photos') {
        toast.success(`${plural(result.unsynced, 'new photo')} on ${name}`, {
          action: { label: 'View', onClick: () => { state.view = 'photos' } },
        })
      }
      break
    case 'cancelled':
      break
    case 'disconnected':
      toast.warning(`${name} was unplugged`, {
        description: hasPhotos ? 'You can still upload the photos found so far.' : 'Plug it back in to scan again.',
      })
      break
    case 'locked':
      toast.error(`${name} is not sharing its photos`, { description: unlockHint(scan.device) })
      break
    case 'save-failed':
      toast.error('Not enough room to copy photos', { description: result.detail })
      break
    default:
      toast.error(`Could not finish scanning ${name}`, { description: result.detail })
  }
  if (!hasPhotos) state.scan = null
}

export function unlockHint(device: PhoneDevice): string {
  switch (device.kind) {
    case 'iphone': return 'Unlock it and tap Trust'
    case 'android': return 'Unlock it and set USB to File transfer'
    default: return 'Check that the card is inserted'
  }
}

/** Address of a thumbnail or preview made by the backend. */
export function photoUrl(path: string, size: number): string {
  return `/phone-media?size=${size}&path=${encodeURIComponent(path)}`
}

listen()
// Phones plugged in before the window opened do not send an event.
void IPhoneService.GetPhones().then(applyDevices).catch(error => console.error('Failed to get phones:', error))

export const phones = {
  state,
  photos,
  connectedDevices,
  visibleDevices,
  scanPercent,
  scanPace,
  backedUp,
  isConnected,
  scanOf,
  startScan,
  stopScan,
  hideDevice,
  showHidden,
}
