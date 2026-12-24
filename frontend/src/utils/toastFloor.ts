import { computed, onUnmounted, shallowReactive, watchEffect, type Ref } from 'vue'

// Heights of bars pinned to the bottom of the window, most recent last.
const floors = shallowReactive(new Map<symbol, number>())

/** Height that notifications must stay above, or null when nothing is there. */
export const toastFloor = computed(() => Array.from(floors.values()).pop() ?? null)

/**
 * Keeps notifications above an element at the bottom of the window, such as the
 * upload buttons, for as long as the element exists.
 */
export function useToastFloor(element: Ref<HTMLElement | null | undefined>) {
  const key = Symbol('floor')
  watchEffect((onCleanup) => {
    const el = element.value
    if (!el) return
    const measure = () => floors.set(key, el.offsetHeight)
    const observer = new ResizeObserver(measure)
    observer.observe(el, { box: 'border-box' })
    measure()
    onCleanup(() => {
      observer.disconnect()
      floors.delete(key)
    })
  }, { flush: 'post' })
  onUnmounted(() => floors.delete(key))
}
