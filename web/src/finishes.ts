import { formattedTime, state, type Machine } from './laundry'

interface Finish { machine: Machine; end: number }
export interface FinishWindow { from: number; to: number | null; events: Finish[] }
const step = 5
const horizon = 30

export function finishes(machines: Machine[], now: number) {
  const events: Finish[] = []
  let pending = 0, reserved = 0
  for (const machine of machines) {
    if (state(machine) !== 'running') continue
    if (machine.reservation === 'reserved') {
      reserved++
      continue
    }
    const end = machine.estimatedEnd
    if (!end || end <= now || machine.reservation === 'unknown') {
      pending++
      continue
    }
    events.push({ machine, end })
  }
  events.sort((a, b) => a.end - b.end)

  // Each window includes its upper bound. The last, open-ended group is not a 5-minute bar.
  const windows: FinishWindow[] = []
  for (let from = 0; from <= horizon; from += step) {
    windows.push({ from, to: from === horizon ? null : from + step, events: [] })
  }
  for (const event of events) {
    const index = Math.ceil((event.end - now) / (step * 60)) - 1
    windows[Math.min(index, windows.length - 1)].events.push(event)
  }
  const within = (minutes: number) => windows.reduce((n, w) => n + (w.from < minutes ? w.events.length : 0), 0)
  return { next: events[0], count: events.length, windows, within10: within(10), within30: within(30), pending, reserved }
}

export function finishTime(end: number, now: number) {
  const day = (t: number) => Math.floor((t + 8 * 3600) / 86400)
  const days = day(end) - day(now)
  const prefix = days === 0 ? '' : days === 1 ? '明天 ' : `${days} 天后 `
  return prefix + formattedTime(end).slice(0, 5)
}
