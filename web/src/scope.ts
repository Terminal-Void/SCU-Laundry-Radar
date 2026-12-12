import { computed, ref, watch, type Ref } from 'vue'
import { recall, remember, state, type Location, type Room, type Selection } from './laundry'

export function incompleteRoom(room: Room) {
  return room.incomplete || room.machines.some(m => m.stale || m.operation === 'unknown')
}

export function availability(room: Room | undefined, kind: Selection) {
  if (!room || incompleteRoom(room)) return '待确认'
  const matching = room.machines.filter(m => kind === 'all' || m.kind === kind)
  if (!matching.length) return '无此类设备'
  return `${matching.filter(m => state(m) === 'idle').length}/${matching.length} 空闲`
}

export function useScope(current: Ref<Location | undefined>, allRooms: Ref<Room[]>) {
  // An empty selection tracks the entire building, even when new areas appear.
  const scope = ref<string[]>([])
  const key = computed(() => current.value && `scope.${current.value.school.id}/${current.value.building.id}`)
  function normalize(ids: string[]) {
    const areas = current.value?.building.rooms ?? []
    return areas.length < 2 ? [] : areas.map(r => r.id).filter(id => ids.includes(id))
  }
  watch(key, value => {
    scope.value = normalize(value ? recall(value).split(',') : [])
  }, { flush: 'sync', immediate: true })
  function setScope(ids: string[]) {
    scope.value = normalize(ids)
    if (key.value) remember(key.value, scope.value.join(','))
  }
  const rooms = computed(() => scope.value.length ? allRooms.value.filter(r => scope.value.includes(r.id)) : allRooms.value)
  const machines = computed(() => rooms.value.flatMap(room => room.machines))
  const incomplete = computed(() => rooms.value.some(incompleteRoom))
  const mixed = computed(() => new Set(machines.value.map(m => m.operator)).size > 1)
  return { scope, setScope, rooms, machines, incomplete, mixed }
}
