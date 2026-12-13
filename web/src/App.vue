<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  Building2, ChartNoAxesCombined, ChevronDown, ChevronRight, CircleAlert, CircleHelp, Footprints, LayoutGrid, List,
  MapPin, RefreshCw, Star, WashingMachine, Wind, X,
} from '@lucide/vue'
import {
  deviceLabel, formattedTime, kinds, recall, remaining, remember, state, states, useLaundry,
  type Selection, type Location, type Machine,
} from './laundry'
import { useScope } from './scope'
import { finishes } from './finishes'
import ScopePicker from './ScopePicker.vue'
import NextFinish from './NextFinish.vue'
import Trends from './trends/Trends.vue'

const { schools, locations, current, rooms: allRooms, now, error, loading, refresh, select } = useLaundry()
const { scope, setScope, rooms, machines, incomplete, mixed } = useScope(current, allRooms)
const filters = [
  { id: 'all', name: '全部设备', icon: LayoutGrid },
  { id: 'washer', name: '洗衣机', icon: WashingMachine },
  { id: 'dryer', name: '烘干机', icon: Wind },
  { id: 'shoe_washer', name: '洗鞋机', icon: Footprints },
] as const
const kind = ref<Selection>('all')
const showTrends = ref(false)
const trends = ref<InstanceType<typeof Trends>>()
const idleOnly = ref(false)
const collapsed = ref(new Set<string>())
const favorites = ref(new Set(recall('favorites').split(',').filter(Boolean)))
const modal = ref<HTMLDialogElement>()
const panel = ref<'favorites' | 'about' | 'machine'>('about')
const selectedId = ref<number>()
const selected = computed(() => machines.value.find(m => m.id === selectedId.value))
const selectedRoom = computed(() => rooms.value.find(r => r.machines.some(m => m.id === selectedId.value)))
const title = computed(() => current.value && current.value.school.id !== 'scu' ? `${current.value.school.name}洗衣雷达` : '川大洗衣雷达')
watch(title, value => { document.title = value })

const updated = computed(() => machines.value.length ? formattedTime(Math.min(...machines.value.map(m => m.observedAt))) : '')
const savedRooms = computed(() => locations.value.flatMap(location => location.building.rooms
  .filter(room => favorites.value.has(`${location.school.id}/${room.id}`))
  .map(room => ({ location, room }))))
const isIdle = (m: Machine) => state(m) === 'idle'
const matchesKind = (m: Machine) => kind.value === 'all' || m.kind === kind.value
const matchingMachines = computed(() => machines.value.filter(matchesKind))
const idleCount = computed(() => matchingMachines.value.filter(isIdle).length)
const endings = computed(() => finishes(matchingMachines.value, now.value))
const live = computed(() => {
  if (incomplete.value || !matchingMachines.value.length) return
  const { pending, within10, within30 } = endings.value
  return { idle: idleCount.value, total: matchingMachines.value.length, pending, within10, within30, now: now.value }
})
const summaries = computed(() => {
  const all = matchingMachines.value
  const busy = all.filter(m => state(m) === 'running' || state(m) === 'reserved').length
  return [
    { id: 'idle', label: '空闲', count: idleCount.value },
    { id: 'running', label: '使用中', count: busy },
    { id: 'fault', label: incomplete.value ? '其他' : '不可用', count: all.length - idleCount.value - busy },
  ]
})
const visibleRooms = computed(() => rooms.value.map(room => {
  const matching = room.machines.filter(matchesKind)
  const idle = matching.filter(isIdle)
  return { ...room, total: matching.length, idle: idle.length, machines: idleOnly.value ? idle : matching }
}).filter(room => room.machines.length))
const reservationText = { open: '可预约下一轮', disabled: '不可预约', reserved: '已被预约', unknown: '暂无信息' }

function toggle(set: Set<string>, key: string) {
  if (!set.delete(key)) set.add(key)
}
function favoriteKey(id: string) { return `${current.value?.school.id}/${id}` }
function toggleFavorite(key: string) {
  toggle(favorites.value, key)
  remember('favorites', [...favorites.value].join(','))
}
function open(which: typeof panel.value, machine?: Machine) {
  panel.value = which
  selectedId.value = machine?.id
  modal.value?.showModal()
}
function clearFilters() {
  kind.value = 'all'
  idleOnly.value = false
  collapsed.value.clear()
}
watch([kind, idleOnly, scope], () => collapsed.value.clear())
function go(location: Location, room?: string) {
  modal.value?.close()
  if (room) showTrends.value = false
  if (!showTrends.value) clearFilters()
  select(location)
  if (room) setScope([room])
  window.scrollTo(0, 0)
}
function switchPlace(type: keyof Location, event: Event) {
  const id = (event.target as HTMLSelectElement).value
  const match = locations.value.find(l => l[type].id === id && (type === 'school' || l.school.id === current.value?.school.id))
  if (match) go(match)
}
async function refreshView() {
  await refresh()
  trends.value?.reload()
}
</script>

<template>
  <header>
    <div class="wrap bar">
      <div class="brand"><span class="mark"><WashingMachine :size="24" /></span>{{ title }}</div>
      <span v-if="current?.school.demo" class="demo">模拟数据</span>
      <span v-else-if="current?.school.source" class="demo source">{{ current.school.source }}</span>
      <button class="favorites" aria-label="我的收藏" @click="open('favorites')">
        <Star :size="19" /><span>我的收藏</span>
      </button>
      <button class="icon about" title="关于洗衣雷达" aria-label="关于洗衣雷达" @click="open('about')"><CircleHelp :size="21" /></button>
    </div>
  </header>
  <section class="overview" aria-label="楼栋概况">
    <div class="wrap overview-inner">
      <div v-if="current" class="location">
        <MapPin :size="26" />
        <template v-if="schools.length > 1">
          <label>{{ current.school.name }}<ChevronDown /><select :value="current.school.id" aria-label="学校" @change="switchPlace('school', $event)">
            <option v-for="s in schools" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select></label><span>/</span>
        </template>
        <strong v-if="current.school.campuses.length === 1">{{ current.campus.name }}</strong>
        <label v-else>{{ current.campus.name }}<ChevronDown /><select :value="current.campus.id" aria-label="校区" @change="switchPlace('campus', $event)">
          <option v-for="c in current.school.campuses" :key="c.id" :value="c.id">{{ c.name }}</option>
        </select></label><span>/</span>
        <strong v-if="current.campus.buildings.length === 1">{{ current.building.name }}</strong>
        <label v-else>{{ current.building.name }}<ChevronDown /><select :value="current.building.id" aria-label="楼栋" @change="switchPlace('building', $event)">
          <option v-for="b in current.campus.buildings" :value="b.id" :key="b.id">{{ b.name }}</option>
        </select></label>
      </div>
      <ScopePicker v-if="current && current.building.rooms.length > 1" :key="`${current.school.id}/${current.building.id}`"
        :areas="current.building.rooms" :rooms="allRooms" :scope="scope" :kind="kind" @apply="setScope" />
      <div class="stats">
        <div v-for="item in summaries" :key="item.id" :class="item.id"><i />{{ item.label }}<strong>{{ machines.length ? item.count : '-' }}</strong><small>台</small></div>
      </div>
    </div>
  </section>
  <main class="wrap">
    <div class="toolbar">
      <div class="views" role="group" aria-label="视图">
        <button :aria-pressed="!showTrends" @click="showTrends = false"><List :size="17" />实时设备</button>
        <button :aria-pressed="showTrends" @click="showTrends = true"><ChartNoAxesCombined :size="17" />空闲趋势</button>
      </div>
      <nav aria-label="设备类型">
        <button v-for="tab in filters" :key="tab.id" :aria-pressed="kind === tab.id" @click="kind = tab.id">
          <component :is="tab.icon" :size="18" />{{ tab.name }}
        </button>
      </nav>
      <div class="tools">
        <button v-if="!showTrends" class="switch" role="switch" :aria-checked="idleOnly" @click="idleOnly = !idleOnly">只看空闲<span /></button>
        <span class="time">{{ error ? '刷新失败' : updated ? `${updated} 更新` : '暂未更新' }}</span>
        <button class="icon refresh" :title="showTrends ? '刷新设备和趋势' : '刷新设备状态'" :aria-label="showTrends ? '刷新设备和趋势' : '刷新设备状态'" :disabled="loading" @click="refreshView"><RefreshCw :size="17" :class="{ spin: loading }" /></button>
      </div>
    </div>
    <p v-if="error || incomplete" class="warning" role="alert"><CircleAlert :size="17" />{{ error ? '连接失败，设备状态暂不可用' : '部分设备数据缺失或已过期，未计入空闲' }}</p>
    <NextFinish :key="`${current?.school.id}/${current?.building.id}/${scope}/${kind}`"
      :summary="endings" :rooms="rooms" :mixed="mixed" :now="now" @inspect="open('machine', $event)" />
    <Trends v-if="showTrends && current" ref="trends" :location="current" :kind="kind" :scope="scope"
      :live="live"
      :absent="!incomplete && machines.length > 0 && !matchingMachines.length" />
    <template v-else>
    <section v-for="room in visibleRooms" :id="`room-${room.id}`" :key="room.id" class="room">
      <div class="room-title">
        <h2>{{ room.name }}</h2>
        <button class="icon star" :class="{ saved: favorites.has(favoriteKey(room.id)) }" :aria-pressed="favorites.has(favoriteKey(room.id))"
          :title="favorites.has(favoriteKey(room.id)) ? '取消收藏' : '收藏洗衣房'" :aria-label="`收藏${room.name}`" @click="toggleFavorite(favoriteKey(room.id))"><Star :size="19" /></button>
        <span class="count"><b>{{ room.idle }}</b> / {{ room.total }} 台空闲</span>
        <button class="icon fold" :title="collapsed.has(room.id) ? '展开' : '收起'" :aria-label="`展开或收起${room.name}`" :aria-expanded="!collapsed.has(room.id)" @click="toggle(collapsed,room.id)">
          <ChevronDown :size="19" />
        </button>
      </div>
      <div v-if="!collapsed.has(room.id)" class="grid">
        <button v-for="machine in room.machines" :key="machine.id" class="machine" @click="open('machine',machine)">
          <span class="appliance" :class="machine.kind" aria-hidden="true" />
          <span class="machine-info">
            <strong>{{ deviceLabel(machine, room.name) }}</strong>
            <small v-if="mixed" class="operator">{{ machine.operator }}</small>
            <span class="machine-status"><span class="badge" :class="state(machine)"><i />{{ states[state(machine)] }}</span>
              <small v-if="remaining(machine, now)">{{ remaining(machine, now) }}</small>
            </span>
          </span>
        </button>
      </div>
    </section>
    <div v-if="!visibleRooms.length" class="empty" role="status">
      <WashingMachine :size="36" />
      <span v-if="loading">正在获取设备状态</span>
      <button v-else-if="error || !machines.length" @click="refresh">重新加载</button>
      <template v-else>{{ idleOnly ? '暂无符合条件的空闲设备' : scope.length ? '所选区域没有此类设备' : '当前楼栋没有此类设备' }}<button @click="clearFilters">查看全部设备</button></template>
    </div>
    </template>
  </main>
  <footer class="wrap">{{ current?.school.demo ? '模拟数据 · 楼栋与设备状态仅供演示' : '设备状态以现场为准' }}</footer>

  <dialog ref="modal" aria-labelledby="dialog-title" @click.self="modal?.close()">
    <div class="sheet">
      <div class="sheet-header">
        <h2 id="dialog-title">{{ panel === 'favorites' ? '我的收藏' : panel === 'machine' ? '设备详情' : '关于洗衣雷达' }}</h2>
        <button class="icon" aria-label="关闭" title="关闭" @click="modal?.close()"><X :size="20" /></button>
      </div>
      <template v-if="panel === 'favorites'">
        <div v-if="!savedRooms.length" class="empty"><Star :size="32" />暂无收藏的洗衣房</div>
        <div v-for="{ location, room } in savedRooms" :key="`${location.school.id}/${room.id}`" class="favorite-row">
          <button @click="go(location, room.id)">
            <Building2 :size="20" /><span>{{ location.building.name }} · {{ room.name }}<small>{{ location.school.name }} · {{ location.campus.name }}</small></span><ChevronRight :size="18" />
          </button>
          <button class="icon saved" title="取消收藏" aria-label="取消收藏" @click="toggleFavorite(`${location.school.id}/${room.id}`)"><Star :size="19" /></button>
        </div>
      </template>
      <template v-else-if="panel === 'machine'">
        <template v-if="selected">
          <div class="detail"><span class="appliance" :class="selected.kind" />
            <div><h3>{{ selected.name }}{{ kinds[selected.kind] }}</h3><small>{{ current?.building.name }} · {{ selectedRoom?.name }}</small></div>
          </div>
          <dl><dt>当前状态</dt><dd class="badge" :class="state(selected)"><i />{{ states[state(selected)] }}</dd>
            <template v-if="selected.operator"><dt>运营商</dt><dd>{{ selected.operator }}</dd></template>
            <template v-if="!selected.stale && selected.operation === 'running'">
              <dt>预计结束</dt><dd>{{ selected.estimatedEnd && selected.estimatedEnd > now ? formattedTime(selected.estimatedEnd) : '待确认' }}</dd>
              <dt>下一轮</dt><dd>{{ reservationText[selected.reservation] }}</dd>
            </template>
            <dt>最近更新</dt><dd>{{ formattedTime(selected.observedAt) }}</dd>
          </dl>
        </template>
        <p v-else>设备已不在当前列表中</p>
      </template>
      <template v-else>
        <p>{{ title }}是学生开发的非官方查询服务。收藏、楼栋和查看范围仅保存在当前浏览器。</p>
        <p v-if="current?.school.demo">当前为演示环境，楼栋、洗衣房和设备均为模拟数据，尚未连接真实运营商。</p>
        <p v-else-if="current?.school.source">设备状态来自{{ current.school.source }}，可能存在更新延迟。</p>
        <p>预计结束时间不代表设备已空闲，实际可用情况以现场为准。</p>
      </template>
    </div>
  </dialog>
</template>
