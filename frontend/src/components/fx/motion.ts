import type { Directive } from 'vue'

export function prefersReducedMotion(): boolean {
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

const REACH = 5 // furthest a button moves, in pixels

interface MagneticElement extends HTMLElement {
  _magnetic?: () => void
}

/**
 * v-magnetic: the button leans towards the pointer and springs back when it
 * leaves. Uses the `translate` property, so it combines with other transforms.
 */
export const vMagnetic: Directive<MagneticElement> = {
  mounted(el) {
    if (!window.matchMedia('(hover: hover) and (pointer: fine)').matches) return
    const move = (event: PointerEvent) => {
      if (prefersReducedMotion() || (el as Partial<HTMLButtonElement>).disabled) return
      const box = el.getBoundingClientRect()
      const x = (event.clientX - box.left) / box.width - 0.5
      const y = (event.clientY - box.top) / box.height - 0.5
      el.style.translate = `${x * 2 * REACH}px ${y * 2 * REACH}px`
    }
    const leave = () => { el.style.translate = '' }
    el.classList.add('fx-magnetic')
    el.addEventListener('pointermove', move)
    el.addEventListener('pointerleave', leave)
    el._magnetic = () => {
      el.removeEventListener('pointermove', move)
      el.removeEventListener('pointerleave', leave)
    }
  },
  unmounted(el) {
    el._magnetic?.()
  },
}
