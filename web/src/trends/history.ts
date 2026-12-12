import { onUnmounted, ref, shallowRef, watch } from 'vue'
import { get } from '../laundry'

export interface Stats {
  samples: number
  days: number
  meanIdle: number | null
  idleShare: number | null
  chance: number | null
}
export interface Hour extends Stats { at: number }
interface Report {
  recent: Hour[]
  week: Stats[][]
  outlook: Hour[]
  samples: number
  lastAt: number
  minDays: number
}

export const percent = (value: number) => `${Math.round(value * 100)}%`
export const hourOf = (timestamp: number) => new Date((timestamp + 8 * 3600) * 1000).getUTCHours()
export const hourLabel = (hour: number) => String(hour).padStart(2, '0') + ':00'
export const timeRange = (hour: number) => `${hourLabel(hour)} 至 ${hourLabel(hour + 1)}`
export const average = (value: number) => String(Number(value.toFixed(1)))

export function useHistory(path: () => string) {
  const report = shallowRef<Report>()
  const failed = ref(false)
  let request: AbortController | undefined
  async function reload() {
    if (request) return
    const controller = new AbortController()
    request = controller
    failed.value = false
    try {
      const data = await get<Report>(path(), controller)
      if (request === controller) report.value = data
    } catch {
      if (request === controller) failed.value = true
    } finally {
      if (request === controller) request = undefined
    }
  }
  function cancel() {
    request?.abort()
    request = undefined
  }
  watch(path, () => {
    cancel()
    report.value = undefined
    reload()
  }, { immediate: true })
  const poll = () => { if (!document.hidden) reload() }
  const timer = window.setInterval(poll, 60000)
  document.addEventListener('visibilitychange', poll)
  onUnmounted(() => {
    cancel()
    clearInterval(timer)
    document.removeEventListener('visibilitychange', poll)
  })
  return { report, failed, reload }
}
