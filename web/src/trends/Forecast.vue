<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, TrendingUp } from '@lucide/vue'
import { finishTime } from '../finishes'
import { average, matchesLive, percent, type LiveCounts, type Method, type Report } from './history'
import { heatLevel, scale } from './heat'

const props = defineProps<{ report: Report; live?: LiveCounts; demo: boolean }>()
const open = ref(false)
const names: Record<Method, string> = { unchanged: '保持现状', ridge: '滚动回归', recent: '近期加权' }
const status = computed(() => {
  const { report, live } = props
  if (!report.samples) return '尚无历史采样'
  if (!live) return '实时设备数据不完整'
  if (!report.prediction) return '暂无可用的预测数据'
  if (!matchesLive(report.prediction, live)) return '设备状态已变化，等待更新预测'
})
const rows = computed(() => {
  const p = props.report.prediction
  if (!p || status.value) return []
  return p.rows.map(row => ({
    ...row,
    target: finishTime(p.at + row.minutes * 60, p.at),
    share: (row.meanIdle ?? 0) / p.total,
    error: row.scores?.find(s => s.method === row.method)?.mae,
    matched: props.report.forecasts?.find(f => f.minutes === row.minutes && f.total === p.total
      && f.idle === p.idle && f.ending === (row.minutes === 10 ? p.within10 : p.within30)
      && f.unknown === p.unknown),
  }))
})
const usesEndings = computed(() => rows.value.some(row => row.meanIdle !== undefined && row.method !== 'unchanged'))
function errorText(mae: number, detailed = false) {
  const single = props.live?.total === 1
  const value = single ? mae * 100 : mae
  const rounded = value.toFixed(detailed ? 2 : 1)
  const text = value > 0 && Number(rounded) === 0 ? (detailed ? '<0.01' : '<0.1') : rounded
  return `${text} ${single ? '个百分点' : '台'}`
}
</script>

<template>
  <section class="forecast" aria-label="短期空闲估计">
    <div class="heading">
      <h2><TrendingUp />短期空闲预测</h2>
      <small v-if="status" role="status">{{ status }}</small>
      <template v-else-if="live">
        <small>当前 {{ live.idle }} / {{ live.total }} 台空闲</small>
        <button :aria-expanded="open" @click="open = !open">{{ demo ? '模拟回测' : '回测详情' }}<ChevronDown :size="16" /></button>
      </template>
    </div>
    <small v-if="live?.pending && !status" class="quality">{{ live.pending }} 台设备结束时间待确认{{ usesEndings ? '，已纳入估计' : '' }}</small>
    <div v-if="rows.length && live" class="predictions">
      <div v-for="row in rows" :key="row.minutes" class="horizon">
        <div class="line">{{ row.minutes }} 分钟后 <small>{{ row.target }}</small></div>
        <template v-if="row.meanIdle !== undefined">
          <div class="line">
            <b v-if="live.total === 1">空闲率约 {{ percent(row.share) }}</b>
            <b v-else>约 {{ average(row.meanIdle) }} 台</b>
            <small v-if="live.total > 1">空闲率 {{ percent(row.share) }}</small>
          </div>
          <div class="capacity-track" aria-hidden="true">
            <span :style="{ width: percent(row.share), backgroundColor: scale[heatLevel(row.share)] }" />
          </div>
          <small v-if="row.error === undefined" class="learning">初步估计 · 回测不足</small>
          <small v-else>{{ row.method === 'unchanged' ? '按现状 · ' : '' }}回测平均误差 {{ errorText(row.error) }}</small>
        </template>
        <small v-else class="learning">积累中 · {{ row.training }} 组配对</small>
      </div>
    </div>
    <section v-if="open && rows.length && live" class="checks" aria-label="预测回测详情">
      <small>近 7 天 · 起始空闲率{{ live.idle * 2 < live.total ? '低于' : '不低于' }} 50% · 平均绝对误差</small>
      <div class="comparisons">
        <div v-for="row in rows" :key="row.minutes">
          <div class="line">{{ row.minutes }} 分钟后 <small>{{ row.days }} 天 · {{ row.checks }} 组回测</small></div>
          <div v-for="score in row.scores" :key="score.method" class="line" :class="{ chosen: score.method === row.method }">
            {{ names[score.method] }}{{ score.method === row.method ? ' · 采用' : '' }} <span>{{ errorText(score.mae, true) }}</span>
          </div>
          <small v-if="!row.scores">{{ row.training }} 组训练配对，回测数据不足</small>
          <small v-if="row.matched">同星期几相似状态 · {{ row.matched.weeks }} 周平均空闲 {{ average(row.matched.meanIdle) }} 台</small>
        </div>
      </div>
      <small>{{ demo ? '模拟数据，仅供演示。' : '' }}相邻采样可能重叠，历史误差不代表本次误差上限。</small>
    </section>
  </section>
</template>

<style scoped>
.forecast { border-bottom: 1px solid var(--line); padding: 15px 0 18px; font-size: 14px; }
.heading, .line { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; }
.heading h2 { font-size: 17px; }
.heading button { margin-left: auto; min-height: 30px; gap: 4px; color: #23695f; }
.heading button:hover { text-decoration: underline; }
.heading button[aria-expanded=true] svg { transform: rotate(180deg); }
.quality { display: block; margin-top: 7px; color: #915b12; }
.predictions, .comparisons { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 40px; margin-top: 12px; }
.horizon { display: grid; grid-template-columns: 1fr auto; gap: 7px 16px; align-items: center; }
.horizon .line { gap: 6px; }
.horizon .line + .line, .horizon > small { justify-self: end; }
.horizon b { font-size: 18px; }
.learning { color: #915b12; }
.checks { margin-top: 15px; padding-top: 12px; border-top: 1px dashed #d4dde2; }
.comparisons { margin: 8px 0; line-height: 1.9; }
.comparisons .line { justify-content: space-between; }
.chosen { color: #076b52; font-weight: 600; }
@media (max-width: 910px) {
  .predictions, .comparisons { gap: 22px; }
  .horizon { grid-template-columns: minmax(0, 1fr); gap: 6px; }
  .horizon .line + .line, .horizon > small { justify-self: start; }
}
@media (max-width: 760px) {
  .forecast { font-size: 13px; padding-block: 12px; }
  .heading { gap: 4px 8px; }
  .heading h2 { font-size: 16px; }
  .heading > small { font-size: 12px; }
  .predictions { margin-top: 8px; gap: 18px; }
  .horizon b { font-size: 16px; }
  .horizon small, .checks small { font-size: 12px; }
  .comparisons { grid-template-columns: minmax(0, 1fr); gap: 9px; }
}
@media (max-width: 370px) {
  .heading > small { order: 1; width: 100%; }
  .horizon .line + .line { flex-direction: column; align-items: flex-start; }
}
</style>
