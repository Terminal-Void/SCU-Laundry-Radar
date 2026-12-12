<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChartColumn, ChartNoAxesCombined, Clock3, History } from '@lucide/vue'
import type { Location, Selection } from '../laundry'
import { average, hourLabel, hourOf, matchesLive, percent, useHistory, weekdayOf, weekdays, type LiveCounts } from './history'
import { heatLevel, scale } from './heat'
import HourlyChart from './HourlyChart.vue'
import Forecast from './Forecast.vue'
import WeekChart from './WeekChart.vue'
import './trends.css'

const props = defineProps<{
  location: Location; scope: string[]; kind: Selection; absent: boolean
  live?: LiveCounts
}>()
const { report, failed, reload } = useHistory(() => {
  const params = new URLSearchParams({ kind: props.kind })
  for (const id of props.scope) params.append('room', id)
  return `schools/${props.location.school.id}/buildings/${props.location.building.id}/history?${params}`
})
defineExpose({ reload })
const sameWeekday = ref(true)
const byWeekday = computed(() => sameWeekday.value && !!report.value?.weekdayOutlook)
const outlook = computed(() => byWeekday.value ? report.value?.weekdayOutlook : report.value?.outlook)
// Countdown boundaries can change the input even between room refreshes.
watch(() => {
  const live = props.live
  if (!live || live.pending || !report.value?.prediction || matchesLive(report.value.prediction, live)) return
  return [live.idle, live.total, live.within10, live.within30].join(':')
}, changed => {
  if (changed && !failed.value && !document.hidden) reload()
})
const dateTime = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false,
})
</script>

<template>
  <section class="trends" :aria-label="scope.length ? '所选区域空闲趋势' : '楼栋空闲趋势'">
    <Forecast v-if="report && !failed && !absent" :report="report" :live="live" :demo="location.school.demo" />
    <div v-if="failed" class="empty" role="alert">
      <History :size="32" />历史记录暂时无法读取<button @click="reload">重新加载</button>
    </div>
    <div v-else-if="!report || !report.samples" class="empty" role="status">
      <ChartNoAxesCombined :size="36" />
      <template v-if="!report">正在读取历史记录</template>
      <template v-else-if="absent">{{ scope.length ? '所选区域' : '当前楼栋' }}没有此类设备</template>
      <template v-else>近 28 天暂无有效采样</template>
    </div>
    <template v-else>
      <div class="trend-top">
        <section class="trend-recent">
          <h2><ChartColumn />近 24 小时<small>平均空闲台数</small></h2>
          <HourlyChart :hours="report.recent" />
        </section>
        <section class="trend-outlook">
          <div class="outlook-heading">
            <h2><Clock3 />同时段对比</h2>
            <div v-if="report.weekdayOutlook" class="metric" role="group" aria-label="往日同时段范围">
              <button :aria-pressed="byWeekday" @click="sameWeekday = true">同星期几</button>
              <button :aria-pressed="!byWeekday" @click="sameWeekday = false">全部日期</button>
            </div>
            <small v-else>近 28 天全部日期</small>
          </div>
          <div v-if="live" class="capacity-row live-capacity">
            <span>当前空闲</span>
            <span>{{ live.idle }} / {{ live.total }} 台</span>
            <span class="capacity-track"><span :style="{ width: percent(live.idle / live.total), backgroundColor: scale[heatLevel(live.idle / live.total)] }" /></span>
            <b>{{ percent(live.idle / live.total) }}</b>
          </div>
          <div class="capacity-row outlook-row" v-for="(h, i) in outlook" :key="h.at" :title="`${h.days} 天 · ${h.samples} 次采样`">
            <span>{{ hourLabel(hourOf(h.at)) }}<small v-if="byWeekday">{{ weekdays[weekdayOf(h.at)] }}</small><small v-else-if="!i">本时段</small><small v-else-if="hourOf(h.at) < hourOf(report.outlook[0].at)">明天</small></span>
            <template v-if="h.days >= report.minDays && h.meanIdle !== null && h.idleShare !== null">
              <span>{{ average(h.meanIdle) }} 台</span>
              <span class="capacity-track"><span :style="{ width: percent(h.idleShare), backgroundColor: scale[heatLevel(h.idleShare)] }" /></span>
              <b>{{ percent(h.idleShare) }}</b>
            </template>
            <template v-else>
              <small>{{ h.days }} / {{ report.minDays }} 天</small>
              <small class="insufficient">样本不足</small>
            </template>
          </div>
          <small class="outlook-caption">{{ byWeekday ? '近 4 周同星期几' : '近 28 天' }} · 平均空闲台数与空闲率</small>
        </section>
      </div>
      <div v-if="report.followUps?.length" class="follow-ups">
        <span>近 28 天无空机且预计有设备结束时</span>
        <span v-for="row in report.followUps" :key="row.minutes">{{ row.minutes }} 分钟后有空机 <b>{{ row.available }} / {{ row.samples }}</b> 次</span>
      </div>
      <WeekChart :week="report.week" :last-at="report.lastAt" />
      <div class="coverage"><History :size="15" />近 28 天共 {{ report.samples }} 次采样<span>最近采样 {{ dateTime.format(report.lastAt * 1000) }}</span></div>
    </template>
  </section>
</template>
