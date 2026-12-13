import { onUnmounted, ref, shallowRef, watch } from 'vue'
import { get } from '../laundry'

export interface Stats {
  samples: number
  availableSamples?: number
  days: number
  meanIdle: number | null
  idleShare: number | null
}
export interface Hour extends Stats { at: number }
export interface LiveCounts {
  now: number; idle: number; total: number; pending: number; within10: number; within30: number
}
interface Forecast {
  minutes: 10 | 30; total: number; idle: number; ending: number; unknown: number; weeks: number; meanIdle: number
}
export type Method = 'unchanged' | 'ridge' | 'recent'
export interface Estimate {
  minutes: 10 | 30; training: number; checks: number; days: number
  meanIdle?: number; method?: Method; scores?: { method: Method; mae: number }[]
}
interface Prediction {
  at: number; total: number; idle: number; within10: number; within30: number; unknown: number; rows: Estimate[]
}
export interface Report {
  recent: Hour[]
  week: Stats[][]
  outlook: Hour[]
  weekdayOutlook?: Hour[]
  forecasts?: Forecast[]
  prediction?: Prediction
  followUps?: { minutes: number; samples: number; available: number }[]
  samples: number
  lastAt: number
  minDays: number
}

export function matchesLive(p: Prediction | undefined, live: LiveCounts) {
  return p && p.idle === live.idle && p.total === live.total && p.unknown === live.pending
    && p.within10 === live.within10 && p.within30 === live.within30
    && Math.abs(live.now - p.at) < 90
}

export const weekdays = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
export const weekdayOf = (timestamp: number) => (new Date((timestamp + 8 * 3600) * 1000).getUTCDay() + 6) % 7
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
