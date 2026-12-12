<script setup lang="ts">
import { ChartColumn, ChartNoAxesCombined, Clock3, History } from '@lucide/vue'
import type { Location, Selection } from '../laundry'
import { average, hourLabel, hourOf, percent, useHistory } from './history'
import HourlyChart from './HourlyChart.vue'
import WeekChart from './WeekChart.vue'
import './trends.css'

const props = defineProps<{ location: Location; scope: string[]; kind: Selection; absent: boolean }>()
const { report, failed, reload } = useHistory(() => {
  const params = new URLSearchParams({ kind: props.kind })
  for (const id of props.scope) params.append('room', id)
  return `schools/${props.location.school.id}/buildings/${props.location.building.id}/history?${params}`
})
defineExpose({ reload })
const dateTime = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false,
})
</script>

<template>
  <section class="trends" :aria-label="scope.length ? '所选区域空闲趋势' : '楼栋空闲趋势'">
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
          <h2><Clock3 />同一时段有空机的概率</h2>
          <div class="outlook-row" v-for="(h, i) in report.outlook" :key="h.at">
            <span>{{ hourLabel(hourOf(h.at)) }}<small v-if="!i">本时段</small><small v-else-if="hourOf(h.at) < hourOf(report.outlook[0].at)">明天</small></span>
            <small v-if="h.chance !== null">{{ h.days }} 天 · 平均 {{ average(h.meanIdle!) }} 台</small>
            <small v-else>{{ h.days }} / {{ report.minDays }} 天</small>
            <b v-if="h.chance !== null">{{ percent(h.chance) }}</b>
            <span v-else>样本不足</span>
          </div>
          <small>近 28 天往日同时段，至少 1 台空闲的采样占比</small>
        </section>
      </div>
      <WeekChart :week="report.week" :last-at="report.lastAt" />
      <div class="coverage"><History :size="15" />近 28 天共 {{ report.samples }} 次采样<span>最近采样 {{ dateTime.format(report.lastAt * 1000) }}</span></div>
    </template>
  </section>
</template>
