<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { Building2, Check, ChevronDown, Layers, X } from '@lucide/vue'
import { kinds, type Place, type Room, type Selection } from './laundry'
import { availability } from './scope'

const props = defineProps<{ areas: Place[]; rooms: Room[]; scope: string[]; kind: Selection }>()
const emit = defineEmits<{ apply: [ids: string[]] }>()
const dialog = ref<HTMLDialogElement>()
const draft = ref<string[]>()
const label = computed(() => {
  if (!props.scope.length) return '整栋'
  if (props.scope.length > 2) return `已选 ${props.scope.length} 个区域`
  return props.areas.filter(a => props.scope.includes(a.id)).map(a => a.name).join('、')
})
const options = computed(() => {
  const snapshots = new Map(props.rooms.map(room => [room.id, room]))
  return props.areas.map(area => ({ ...area, status: availability(snapshots.get(area.id), props.kind) }))
})

async function open() {
  draft.value = [...props.scope]
  await nextTick()
  dialog.value?.showModal()
  dialog.value?.querySelector('input:checked')?.scrollIntoView({ block: 'nearest' })
}
</script>

<template>
  <button class="scope-trigger" aria-haspopup="dialog" :aria-label="`选择查看范围：${label}`" @click="open">
    <Layers :size="17" /><span>查看范围：{{ label }}</span><ChevronDown :size="16" />
  </button>
  <dialog ref="dialog" aria-labelledby="scope-title" @close="draft = undefined" @click.self="dialog?.close()">
    <div v-if="draft" class="picker">
      <div class="sheet-header">
        <h2 id="scope-title">查看范围 <small>可多选</small></h2>
        <button class="icon" aria-label="取消" title="取消" @click="dialog?.close()"><X :size="20" /></button>
      </div>
      <div class="picker-bar">
        <button :aria-pressed="!draft.length" @click="draft = []"><Building2 :size="16" />整栋</button>
        <small>{{ kind === 'all' ? '全部设备' : kinds[kind] }} · 空闲 / 总数</small>
      </div>
      <div class="areas" :class="{ few: areas.length < 5 }">
        <label v-for="area in options" :key="area.id">
          <input v-model="draft" type="checkbox" :value="area.id" :aria-label="area.name" />
          <Check v-if="draft.includes(area.id)" :size="14" />
          {{ area.name }}<small>{{ area.status }}</small>
        </label>
      </div>
      <div class="picker-actions">
        <span>{{ draft.length ? `已选 ${draft.length} 个区域` : `整栋 · ${areas.length} 个区域` }}</span>
        <button @click="emit('apply', draft); dialog?.close()">确定</button>
      </div>
    </div>
  </dialog>
</template>

<style scoped>
.scope-trigger { font-size: 14px; min-height: 35px; padding: 6px 10px; gap: 6px; border-radius: 6px; background: #ffffffb8; border: 1px solid #efd3c5; max-width: 48%; text-align: left; overflow-wrap: anywhere; font-weight: 500; }
.scope-trigger svg:first-child { color: var(--accent); }
dialog { width: min(512px, 94%); }
.picker { padding: 16px 22px 20px; max-height: min(88dvh, 760px); display: flex; flex-direction: column; }
h2 small { font-weight: 400; margin-left: 6px; }
.picker-bar, .picker-actions { display: flex; align-items: center; justify-content: space-between; gap: 6px; font-size: 14px; }
.picker-bar button, label { background: #f8fafb; border: 1px solid var(--line); border-radius: 6px; }
.picker-bar button { min-height: 36px; padding: 0 14px; }
.areas { overflow-y: auto; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 9px; margin: 8px -4px 14px; padding: 4px; overscroll-behavior: contain; }
.areas.few { grid-template-columns: repeat(2, minmax(0, 1fr)); }
label { position: relative; display: grid; justify-items: center; align-content: center; padding: 10px; gap: 4px; min-height: 64px; font-size: 15px; font-weight: 600; cursor: pointer; text-align: center; overflow-wrap: anywhere; }
label small { font-size: 12px; font-weight: 400; font-variant-numeric: tabular-nums; }
label svg { position: absolute; right: 3px; top: 3px; stroke-width: 3; }
input { position: absolute; opacity: 0; inset: 0; margin: 0; width: 100%; height: 100%; cursor: pointer; }
label:not(:has(:focus-visible)) { outline: none; }
label:has(:checked), .picker-bar button[aria-pressed=true] { color: #bf3d29; background: #fff3ee; border-color: #ed7764; }
.picker-actions { border-top: 1px solid var(--line); padding-top: 14px; color: var(--muted); }
.picker-actions button { background: var(--accent); color: white; font-weight: 600; width: 102px; min-height: 40px; border-radius: 6px; }
@media (hover: hover) {
  .scope-trigger:hover, .picker-bar button:hover, label:hover { border-color: var(--accent); }
  .picker-actions button:hover { background: #c03c29; }
}
@media (max-width: 609px) {
  .scope-trigger { max-width: 100%; font-size: 13px; }
  .picker { padding: 12px 16px 16px; }
  .areas { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 7px; }
  label { padding: 7px 5px; min-height: 58px; font-size: 14px; }
}
</style>
