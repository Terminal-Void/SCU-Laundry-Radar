<script setup lang="ts">
import { computed, ref } from 'vue'
import { average, hourOf, percent, timeRange, type Hour } from './history'
import { formatShare, heatLevel, scale } from './heat'

const props = defineProps<{ hours: Hour[] }>()
const chosen = ref<number>()
const latest = computed(() => props.hours.map(h => h.samples > 0).lastIndexOf(true))
const index = computed(() => chosen.value ?? latest.value)
const peak = computed(() => Math.max(1, Math.ceil(Math.max(...props.hours.map(h => h.meanIdle ?? 0)))))
function details(h: Hour) {
  const time = timeRange(hourOf(h.at))
  if (h.meanIdle === null || h.idleShare === null) return [time, '无采样']
  return [time, `平均 ${average(h.meanIdle)} 台空闲`, `空闲率 ${formatShare(h.idleShare)}`, `${h.samples} 次采样`]
}
</script>

<template>
  <div class="hourly" role="group" aria-label="每小时平均空闲台数" @mouseleave="chosen = undefined">
    <div v-for="line in [1, 0.5, 0]" :key="line" class="guide" :style="{ bottom: percent(line) }">
      <span>{{ peak * line }}</span>
    </div>
    <button v-for="(h, i) in hours" :key="h.at" :aria-label="details(h).join(' · ')" :aria-pressed="index === i"
      @mouseenter="chosen = i" @focus="chosen = i" @click="chosen = i" @blur="chosen = undefined">
      <span v-if="h.meanIdle !== null && h.idleShare !== null" class="hour-fill"
        :style="{ height: percent(h.meanIdle / peak), backgroundColor: scale[heatLevel(h.idleShare)] }" />
      <span v-else class="hour-gap" />
      <small v-if="i % 4 === 0 || i === 23">{{ i === 23 ? '现在' : `${hourOf(h.at)}时` }}</small>
    </button>
  </div>
  <div class="chart-detail" aria-live="polite">
    <template v-if="index < 0">近 24 小时暂无采样</template>
    <template v-else>
      <span v-for="(part, i) in details(hours[index])" :key="i">{{ i ? ' · ' : '' }}{{ part }}</span>
    </template>
  </div>
</template>
