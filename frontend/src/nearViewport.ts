import { onMounted, onUnmounted, ref, watch } from 'vue'

export function useNearViewport(rootMargin = '240px') {
  const target = ref<HTMLElement | null>(null)
  const visible = ref(false)
  let observer: IntersectionObserver | null = null

  onMounted(() => {
    if (typeof IntersectionObserver === 'undefined') {
      visible.value = true
      return
    }
    observer = new IntersectionObserver(
      (entries) => {
        if (!entries.some((entry) => entry.isIntersecting)) {
          return
        }
        visible.value = true
        observer?.disconnect()
        observer = null
      },
      { rootMargin },
    )
    if (target.value) {
      observer.observe(target.value)
    }
  })

  watch(target, (element) => {
    if (!observer || visible.value) {
      return
    }
    if (element) {
      observer.observe(element)
    }
  })

  onUnmounted(() => {
    observer?.disconnect()
    observer = null
  })

  return { target, visible }
}
