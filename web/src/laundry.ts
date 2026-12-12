import { computed, onMounted, onUnmounted, ref } from 'vue'

export interface Place { id: string; name: string }
interface Building extends Place { rooms: Place[] }
interface Campus extends Place { buildings: Building[] }
interface School extends Place { demo: boolean; source?: string; campuses: Campus[] }
export interface Location { school: School; campus: Campus; building: Building }
export const kinds = { washer: '洗衣机', dryer: '烘干机', shoe_washer: '洗鞋机', other: '其他设备' }
export const states = { idle: '空闲', running: '运行中', fault: '故障', offline: '离线', unknown: '未知', stale: '已过期', reserved: '已预约' }
export type Kind = keyof typeof kinds
export type Selection = Kind | 'all'
export interface Machine {
  id: number
  name: string
  operator: string
  kind: Kind
  operation: 'idle' | 'running' | 'fault' | 'offline' | 'unknown'
  reservation: 'open' | 'reserved' | 'disabled' | 'unknown'
  observedAt: number
  estimatedEnd: number | null
  stale: boolean
}
export interface Room extends Place { incomplete: boolean; machines: Machine[] }
interface Snapshot { serverTime: number; maxAge: number; rooms: Room[] }

export function state(m: Machine) {
  if (m.stale) return 'stale'
  if (m.operation === 'idle' && m.reservation === 'reserved') return 'reserved'
  return m.operation
}

export function deviceLabel(machine: Machine, area: string) {
  const name = machine.name.startsWith(`${area} `) ? machine.name.slice(area.length + 1) : machine.name
  return name + kinds[machine.kind]
}

export function remaining(m: Machine, now: number) {
  if (!m.estimatedEnd || state(m) !== 'running') return ''
  const minutes = Math.ceil((m.estimatedEnd - now) / 60)
  return minutes > 0 ? `剩 ${minutes} 分钟` : '待确认'
}

export function formattedTime(time: number) {
  return new Date(time * 1000).toLocaleTimeString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false })
}

export function remember(key: string, value: string) {
  try { localStorage.setItem('laundry.' + key, value) } catch { /* Private browser */ }
}

export function recall(key: string) {
  try { return localStorage.getItem('laundry.' + key) ?? '' } catch { return '' }
}

export async function get<T>(url: string, controller: AbortController): Promise<T> {
  const timer = setTimeout(() => controller.abort(), 9000)
  try {
    const response = await fetch('/api/v1/' + url, { signal: controller.signal })
    if (!response.ok) throw new Error(`HTTP ${response.status}`)
    return await response.json()
  } finally {
    clearTimeout(timer)
  }
}

export function useLaundry() {
  const schools = ref<School[]>([])
  const locations = computed(() => schools.value.flatMap(school => school.campuses.flatMap(campus =>
    campus.buildings.map(building => ({ school, campus, building })))))
  const current = ref<Location>()
  const snapshot = ref<Snapshot>()
  const error = ref(false)
  const loading = ref(false)
  const now = ref(0)
  let offset = 0
  let request: AbortController | undefined

  const rooms = computed(() => (snapshot.value?.rooms ?? []).map(room => ({
    ...room,
    machines: room.machines.map(m => ({
      ...m,
      stale: m.stale || error.value || now.value - m.observedAt >= snapshot.value!.maxAge,
    })),
  })))
  const tick = () => { now.value = Math.floor(Date.now() / 1000) + offset }

  async function refresh() {
    request?.abort()
    const controller = new AbortController()
    request = controller
    loading.value = true
    try {
      if (!current.value) {
        const catalog = await get<School[]>('schools', controller)
        if (controller !== request) return
        schools.value = catalog
        current.value = locations.value.find(l => `${l.school.id}/${l.building.id}` === recall('location')) ?? locations.value[0]
      }
      const { school, building } = current.value
      const data = await get<Snapshot>(`schools/${school.id}/buildings/${building.id}/rooms`, controller)
      if (controller !== request) return
      snapshot.value = data
      offset = data.serverTime - Math.floor(Date.now() / 1000)
      tick()
      error.value = false
    } catch {
      if (controller === request) error.value = true
    } finally {
      if (controller === request) loading.value = false
    }
  }

  function select(location: Location) {
    current.value = location
    remember('location', `${location.school.id}/${location.building.id}`)
    snapshot.value = undefined
    error.value = false
    return refresh()
  }

  function onVisible() {
    tick()
    if (!document.hidden && !loading.value) refresh()
  }
  let clock: number, poll: number
  onMounted(() => {
    refresh()
    clock = window.setInterval(tick, 1000)
    poll = window.setInterval(onVisible, 30000)
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('online', onVisible)
  })
  onUnmounted(() => {
    request?.abort()
    clearInterval(clock)
    clearInterval(poll)
    document.removeEventListener('visibilitychange', onVisible)
    window.removeEventListener('online', onVisible)
  })
  return { schools, locations, current, rooms, now, error, loading, refresh, select }
}
