<script setup lang="ts">
import { computed, ref } from 'vue'
import { CalendarDays } from '@lucide/vue'
import { average, hourOf, percent, timeRange, type Stats } from './history'

const props = defineProps<{ week: Stats[][]; lastAt: number }>()
const weekdays = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
const lastDay = computed(() => (new Date((props.lastAt + 8 * 3600) * 1000).getUTCDay() + 6) % 7)
const choice = ref<{ day: number; hour: number }>()
const active = computed(() => choice.value ?? { day: lastDay.value, hour: hourOf(props.lastAt) })
function level(cell: Stats) {
  return cell.idleShare === null ? 'none' : Math.ceil(cell.idleShare * 4)
}
function label(day: number, hour: number) {
  const s = props.week[day][hour]
  const time = `${weekdays[day]} ${timeRange(hour)}`
  return s.idleShare === null ? `${time} · 无采样` :
    `${time} · 空闲率 ${percent(s.idleShare)} · 平均 ${average(s.meanIdle!)} 台空闲 · ${s.days} 天 ${s.samples} 次采样`
}
function switchHalf(half: number) {
  choice.value = { day: active.value.day, hour: half * 12 + active.value.hour % 12 }
}
</script>

<template>
  <section class="week-chart" :class="{ afternoon: active.hour >= 12 }">
    <h2><CalendarDays />每周空闲热力图<small>近 28 天平均空闲率</small></h2>
    <div class="week-options">
      <div class="half-day">
        <button :aria-pressed="active.hour < 12" @click="switchHalf(0)">上午</button>
        <button :aria-pressed="active.hour >= 12" @click="switchHalf(1)">下午</button>
      </div>
      <div class="legend"><span data-level="none" />无采样<em />低<span v-for="i in 5" :key="i" :data-level="i-1" />高</div>
    </div>
    <div class="heatmap" role="group" aria-label="每周分时空闲率">
      <div class="heat-row" v-for="(row, d) in week" :key="d">
        <small>{{ weekdays[d] }}</small>
        <button v-for="(cell, h) in row" :key="h" :aria-label="label(d, h)" :data-level="level(cell)"
          :aria-pressed="active.day === d && active.hour === h" @focus="choice = {day:d,hour:h}"
          @click="choice = {day:d,hour:h}" @mouseenter="choice = {day:d,hour:h}" />
      </div>
      <div class="heat-row axis"><span /><small v-for="h in 24" :key="h">{{ h - 1 }}</small></div>
    </div>
    <div class="chart-detail" aria-live="polite">{{ label(active.day, active.hour) }}</div>
  </section>
</template>
