<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronRight } from '@lucide/vue'
import type { Machine } from './laundry'
import { finishTime, type FinishWindow } from './finishes'

const props = defineProps<{ windows: FinishWindow[]; now: number; label: (m: Machine) => string }>()
defineEmits<{ inspect: [machine: Machine] }>()
const bars = computed(() => props.windows.filter(w => w.to !== null))
const later = computed(() => props.windows[props.windows.length - 1])
const peak = computed(() => bars.value.reduce((a, b) => b.events.length > a.events.length ? b : a))
const selected = ref<number>()
const active = computed(() => {
  const chosen = props.windows.find(w => w.from === selected.value && w.events.length)
  return chosen ?? (peak.value.events.length ? peak.value : later.value)
})
</script>

<template>
  <div class="timeline">
    <div class="plot">
      <div class="caption">预计结束台数<small>距现在（分钟）</small></div>
      <div class="intervals" role="group" aria-label="每 5 分钟预计结束台数">
        <button v-for="w in bars" :key="w.from" :disabled="!w.events.length" :aria-pressed="w === active"
          :aria-label="`${w.from} 至 ${w.to} 分钟，预计结束 ${w.events.length} 台`" @click="selected = w.from">
          <span class="bar-area">
            <span v-if="w.events.length" class="fill" :style="{height: `${100 * w.events.length / peak.events.length}%`}">
              <b>{{ w.events.length }}</b>
            </span>
          </span>
          <small>{{ w.from }}–{{ w.to }}</small>
        </button>
        <button v-if="later.events.length" class="later" :aria-pressed="active === later"
          :aria-label="`超过 ${later.from} 分钟，预计结束 ${later.events.length} 台`" @click="selected = later.from">
          <b>{{ later.events.length }}</b><small>更晚</small>
        </button>
      </div>
    </div>
    <section class="batch" aria-live="polite" aria-label="该时段预计结束的设备">
      <div class="caption">{{ active.to ? `${active.from}–${active.to}` : `超过 ${active.from}` }} 分钟<small>{{ active.events.length }} 台预计结束</small></div>
      <div class="finish-list" :key="active.from">
        <button v-for="{ machine, end } in active.events" :key="machine.id" @click="$emit('inspect', machine)">
          <b>{{ finishTime(end, now) }}</b><span>{{ label(machine) }}</span><ChevronRight :size="15" />
        </button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.timeline { flex: 0 0 100%; grid-column: 1 / -1; display: grid; grid-template-columns: minmax(0, 1.8fr) minmax(340px, 1fr); gap: 38px; padding: 12px 0 8px; }
.caption { display: flex; gap: 10px; align-items: baseline; font-size: 15px; font-weight: 600; }
small { font-size: 12px; font-weight: 400; }
.intervals { display: flex; gap: 4px; margin-top: 5px; }
.intervals button { flex: 1; flex-direction: column; gap: 5px; min-width: 0; color: #455c70; font-size: 14px; }
.intervals button:disabled { cursor: default; }
.bar-area { display: flex; justify-content: center; align-items: end; width: 100%; height: 58px; padding-top: 22px; border-bottom: 1px solid #cdd7dc; }
.fill { position: relative; width: 62%; max-width: 54px; min-height: 2px; border-radius: 3px 3px 0 0; background: #96bdec; }
.fill b { position: absolute; bottom: calc(100% + 3px); left: 0; width: 100%; }
.intervals button[aria-pressed=true], .intervals button[aria-pressed=true] small { color: #205fb4; font-weight: 650; }
.intervals button[aria-pressed=true] .fill, .intervals button:hover .fill { background: #367dd8; }
.later { border-left: 1px dashed #cdd7dc; }
.later b { display: grid; align-content: center; height: 58px; }
.batch { border-left: 1px solid var(--line); padding-left: 38px; }
.finish-list { margin-top: 5px; max-height: 108px; overflow: auto; }
.finish-list button { width: 100%; min-height: 36px; padding-block: 4px; text-align: left; color: #23695f; font-size: 14px; gap: 12px; }
.finish-list button:focus-visible { outline-offset: -2px; }
.finish-list button + button { border-top: 1px solid var(--line); }
.finish-list b { white-space: nowrap; color: var(--ink); }
.finish-list span { margin-right: auto; overflow-wrap: anywhere; }
.finish-list button:hover span, .later:hover small { text-decoration: underline; }
@media (max-width: 990px) {
  .timeline { gap: 20px; grid-template-columns: minmax(0, 1.5fr) 300px; }
  .batch { padding-left: 20px; }
}
@media (max-width: 760px) {
  .timeline { grid-template-columns: minmax(0, 1fr); gap: 14px; padding-bottom: 0; }
  .batch { padding: 0; border: none; }
  .intervals { gap: 2px; }
  .caption { font-size: 14px; }
  .finish-list { max-height: 120px; }
  .finish-list button { min-height: 40px; font-size: 13px; }
}
@media (max-width: 370px) {
  .intervals small { font-size: 11px; }
}
</style>
