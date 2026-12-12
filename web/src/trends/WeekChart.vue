<script setup lang="ts">
import { computed, ref } from 'vue'
import { CalendarDays } from '@lucide/vue'
import { average, hourOf, timeRange, weekdayOf, weekdays, type Stats } from './history'
import { formatShare, heatLevel, scale } from './heat'

const props = defineProps<{ week: Stats[][]; lastAt: number }>()
const lastDay = computed(() => weekdayOf(props.lastAt))
const choice = ref<{ day: number; hour: number }>()
const active = computed(() => choice.value ?? { day: lastDay.value, hour: hourOf(props.lastAt) })
const availability = ref(false)
const hasCounts = computed(() => props.week.some(row => row.some(s => s.availableSamples != null)))
function value(cell: Stats) {
  if (!cell.samples) return null
  if (!availability.value) return cell.idleShare
  return cell.availableSamples == null ? null : cell.availableSamples / cell.samples
}
const cells = computed(() => props.week.map((row, day) => row.map((s, hour) => {
  const time = `${weekdays[day]} ${timeRange(hour)}`
  const share = value(s)
  if (share === null) return { label: `${time} · 无采样`, level: 'none', color: undefined }
  const level = heatLevel(share)
  const detail = availability.value
    ? `有空机 ${formatShare(share)} · ${s.samples} 次采样中 ${s.availableSamples} 次有空机`
    : `空闲率 ${formatShare(share)} · 平均 ${average(s.meanIdle!)} 台空闲 · ${s.samples} 次采样`
  return { label: `${time} · ${detail} · ${s.days} 天`, level, color: scale[level] }
})))
function switchHalf(half: number) {
  choice.value = { day: active.value.day, hour: half * 12 + active.value.hour % 12 }
}
</script>

<template>
  <section class="week-chart" :class="{ afternoon: active.hour >= 12 }">
    <h2><CalendarDays />每周空闲热力图<small>近 28 天</small></h2>
    <div v-if="hasCounts" class="metric" role="group" aria-label="热力图指标">
      <button :aria-pressed="!availability" @click="availability = false">平均空闲率</button>
      <button :aria-pressed="availability" @click="availability = true">有空机采样占比</button>
    </div>
    <div class="week-options">
      <div class="half-day">
        <button :aria-pressed="active.hour < 12" @click="switchHalf(0)">上午</button>
        <button :aria-pressed="active.hour >= 12" @click="switchHalf(1)">下午</button>
      </div>
      <div class="legend"><span data-level="none" />无采样
        <div class="scale">
          <span v-for="color in scale" :key="color" :style="{background: color}" />
          <small>0%</small><small>50%</small><small>100%</small>
        </div>
      </div>
    </div>
    <div class="heatmap" role="group" :aria-label="availability ? '每周分时有空机采样占比' : '每周分时空闲率'">
      <div class="heat-row" v-for="(row, d) in cells" :key="d">
        <small>{{ weekdays[d] }}</small>
        <button v-for="(cell, h) in row" :key="h" :aria-label="cell.label" :data-level="cell.level" :style="{ background: cell.color }"
          :aria-pressed="active.day === d && active.hour === h" @focus="choice = {day:d,hour:h}"
          @click="choice = {day:d,hour:h}" @mouseenter="choice = {day:d,hour:h}" />
      </div>
      <div class="heat-row axis"><span /><small v-for="h in 24" :key="h">{{ h - 1 }}</small></div>
    </div>
    <div class="chart-detail" aria-live="polite">{{ cells[active.day][active.hour].label }}</div>
  </section>
</template>
