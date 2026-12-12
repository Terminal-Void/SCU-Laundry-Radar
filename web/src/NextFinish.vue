<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, ChevronRight, Timer } from '@lucide/vue'
import { deviceLabel, remaining, type Machine, type Room } from './laundry'
import { type finishes, finishTime } from './finishes'
import FinishTimeline from './FinishTimeline.vue'

const props = defineProps<{ summary: ReturnType<typeof finishes>; rooms: Room[]; mixed: boolean; now: number }>()
defineEmits<{ inspect: [machine: Machine] }>()
const open = ref(true)
const next = computed(() => props.summary.next)
function label(machine: Machine) {
  const area = props.rooms.find(r => r.machines.some(m => m.id === machine.id))?.name ?? ''
  return `${area} · ${deviceLabel(machine, area)}${props.mixed ? ` · ${machine.operator}` : ''}`
}
</script>

<template>
  <section v-if="next || summary.pending || summary.reserved" class="finishes" aria-label="未预约设备预计结束情况">
    <div class="first">
      <Timer :size="18" />最早预计结束
      <template v-if="next">
        <strong>{{ finishTime(next.end, now) }}</strong>
        <small>{{ remaining(next.machine, now) }}</small>
      </template>
      <small v-else>{{ summary.pending ? '待确认' : '下一轮均已预约' }}</small>
    </div>
    <button v-if="next" class="earliest" aria-label="查看最早预计结束的设备" @click="$emit('inspect', next.machine)">
      <span>{{ label(next.machine) }}</span>
      <ChevronRight :size="15" />
    </button>
    <div v-if="next" class="horizons">
      <span>10 分钟内 <b>{{ summary.within10 }}</b> 台</span>
      <span>30 分钟内 <b>{{ summary.within30 }}</b> 台</span>
      <button v-if="summary.count > 1" :aria-expanded="open" class="toggle" @click="open = !open">
        结束分布<ChevronDown :size="16" />
      </button>
    </div>
    <small v-if="next || summary.pending" class="note">
      <span v-if="summary.pending">{{ summary.pending }} 台待确认</span>
      <span v-if="summary.reserved">已排除 {{ summary.reserved }} 台预约</span>
      <span v-if="next">结束不代表可用</span>
    </small>
    <FinishTimeline v-if="open && summary.count > 1" :windows="summary.windows" :now="now" :label="label"
      @inspect="$emit('inspect', $event)" />
  </section>
</template>

<style scoped>
.finishes, .first, .horizons, .note { display: flex; align-items: center; flex-wrap: wrap; }
.finishes { border-bottom: 1px solid var(--line); gap: 6px 14px; padding: 13px 0; font-size: 14px; font-variant-numeric: tabular-nums; }
.first { gap: 8px; font-weight: 550; }
.first svg { color: var(--accent); }
.first small { font-weight: 400; }
strong { font-size: 18px; }
button { color: #23695f; gap: 4px; text-align: left; overflow-wrap: anywhere; min-height: 30px; }
button:hover { text-decoration: underline; }
.horizons { margin-left: auto; gap: 4px 16px; color: #445864; }
.toggle { font-weight: 550; }
.toggle[aria-expanded=true] svg { transform: rotate(180deg); }
b { color: var(--ink); font-size: 16px; }
.note { gap: 4px 12px; font-size: 12px; }
@media (max-width: 1110px) {
  .finishes { display: grid; grid-template-columns: auto 1fr; padding-block: 12px; gap: 8px 14px; }
  .earliest, .note { justify-self: end; }
  .horizons { margin-left: 0; }
}
@media (max-width: 700px) {
  .finishes { display: flex; font-size: 13px; gap: 4px 12px; }
  .first { width: 100%; }
  .horizons { gap: 10px; width: 100%; }
  .toggle { margin-left: auto; }
  .note { gap: 8px; }
}
</style>
