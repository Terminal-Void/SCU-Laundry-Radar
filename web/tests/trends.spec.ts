import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(page.locator('.machine')).toHaveCount(12)
})

test('hourly chart and heatmap share the filter, including mobile half days', async ({ page, isMobile }) => {
  await page.getByRole('button', { name: '烘干机', exact: true }).click()
  const request = page.waitForResponse('**/ja-1/history?kind=dryer')
  await page.getByRole('button', { name: '空闲趋势' }).click()
  const report = await (await request).json()
  await expect(page.locator('.hourly button')).toHaveCount(24)
  await expect(page.locator('.outlook-row b')).toHaveCount(4)
  await expect(page.locator('.outlook-row b').first()).toHaveText(`${Math.round(report.weekdayOutlook[0].idleShare * 100)}%`)
  await expect(page.locator('.live-capacity')).toContainText('1 / 3 台')
  const refreshed = page.waitForResponse('**/ja-1/history?kind=dryer')
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await refreshed
  await expect(page.locator('.heatmap button:visible')).toHaveCount(isMobile ? 84 : 168)
  if (isMobile) await page.getByRole('button', { name: '上午' }).click()
  await page.getByRole('button', { name: /^周三 07:00/ }).click()
  await expect(page.locator('.week-chart .chart-detail')).toContainText('周三 07:00 至 08:00')
  if (isMobile) await page.getByRole('button', { name: '下午' }).click()
  await page.getByRole('button', { name: /^周日 21:00/ }).click()
  await expect(page.locator('.week-chart .chart-detail')).toContainText('周日 21:00 至 22:00')
  await page.getByRole('button', { name: '洗鞋机', exact: true }).click()
  await page.getByRole('combobox', { name: '楼栋' }).selectOption('ja-2')
  await expect(page.locator('.trends')).toContainText('当前楼栋没有此类设备')
  await expect(page.locator('.week-chart')).toHaveCount(0)
  await page.getByRole('button', { name: '全部设备', exact: true }).click()
  await expect(page.locator('.week-chart')).toBeVisible()
  await page.getByRole('button', { name: '实时设备' }).click()
  await expect(page.locator('.machine')).toHaveCount(3)
})

test('delayed reports are cancelled and failed requests are recoverable', async ({ page }) => {
  const delayed = '**/ja-1/history?kind=all'
  await page.route(delayed, () => {})
  const started = page.waitForRequest(delayed)
  await page.getByRole('button', { name: '空闲趋势' }).click()
  await started
  const cancelled = page.waitForEvent('requestfailed', r => r.url().includes('history?kind=all'))
  await page.route('**/ja-1/history?kind=washer', route => route.abort(), { times: 1 })
  await page.getByRole('button', { name: '洗衣机', exact: true }).click()
  await cancelled
  await expect(page.getByRole('alert')).toContainText('历史记录暂时无法读取')
  await page.getByRole('button', { name: '重新加载' }).click()
  await expect(page.locator('.week-chart')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('historical capacity distinguishes half idle from always having a free machine', async ({ page }) => {
  await page.route('**/ja-1/history?kind=all', async route => {
    const data = await (await route.fetch()).json()
    const at = Date.parse('2026-12-13T23:00:00+08:00') / 1000
    data.weekdayOutlook = [.5, .75, 0, 1].map((idleShare, i) => ({
      at: at + i * 3600, samples: 12, days: i === 3 ? 2 : 4,
      chance: idleShare ? 1 : 0, idleShare, meanIdle: 12 * idleShare,
    }))
    data.outlook = data.weekdayOutlook.map((h: object) => ({ ...h, idleShare: .25, meanIdle: 3, days: 25 }))
    await route.fulfill({ json: data })
  })
  await page.getByRole('button', { name: '空闲趋势' }).click()
  const live = page.locator('.live-capacity')
  await expect(live).toContainText('5 / 12 台')
  await expect(live.locator('b')).toHaveText('42%')
  const rows = page.locator('.outlook-row')
  await expect(rows.locator('b')).toHaveText(['50%', '75%', '0%'])
  await expect(rows.first()).toContainText('6 台')
  await expect(rows.first()).toContainText(/23:00.*周日/)
  await expect(rows.nth(1)).toContainText(/00:00.*周一.*9 台/)
  await expect(rows.last()).toContainText('样本不足')
  await page.getByRole('button', { name: '全部日期' }).click()
  await expect(rows.nth(1)).toContainText(/00:00.*明天.*3 台.*25%/)
  await page.getByRole('button', { name: '同星期几' }).click()
  await page.route('**/buildings/ja-1/rooms', route => route.abort())
  const refreshed = page.waitForResponse('**/ja-1/history?kind=all')
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await refreshed
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(live).toHaveCount(0)
  await expect(rows.first()).toContainText('6 台')
})

test('cold start and missing samples do not imply zero capacity', async ({ page }) => {
  await page.route('**/ja-1/history?kind=all', route => route.fulfill({ json: { samples: 0 } }))
  await page.getByRole('button', { name: '空闲趋势' }).click()
  await expect(page.locator('.trends')).toContainText('近 28 天暂无有效采样')
  await expect(page.locator('.forecast')).toContainText('尚无历史采样')
  await page.route('**/ja-1/history?kind=washer', async route => {
    const data = await (await route.fetch()).json()
    delete data.forecasts
    delete data.prediction
    const empty = { days: 0, samples: 0, chance: null, idleShare: null, meanIdle: null }
    data.weekdayOutlook = data.outlook.map((h: { at: number }) => ({ ...h, ...empty }))
    data.recent[0] = { ...data.recent[0], ...empty }
    data.recent[1].meanIdle = 0
    data.week[0][0] = empty
    data.week[0][1].idleShare = 0
    await route.fulfill({ json: data })
  })
  await page.getByRole('button', { name: '洗衣机', exact: true }).click()
  await expect(page.getByText('样本不足')).toHaveCount(4)
  await expect(page.locator('.forecast')).toContainText('暂无可用的预测数据')
  await expect(page.locator('.hourly button').first()).toHaveAccessibleName(/无采样/)
  await expect(page.locator('.hourly button').nth(1)).toHaveAccessibleName(/平均 0 台空闲/)
  await expect(page.locator('.heatmap button').first()).toHaveAttribute('data-level', 'none')
  await expect(page.locator('.heatmap button').nth(1)).toHaveAttribute('data-level', '0')
})

test('half idle is yellow and distinct from how often there is any idle device', async ({ page, isMobile }) => {
  await page.route('**/ja-1/history?kind=all', async route => {
    const data = await (await route.fetch()).json()
    const shares = [0, .1, .25, .499, .5, .501, .7, .9, 1, .5]
    data.followUps = [{ minutes: 10, samples: 12, available: 9 }]
    shares.forEach((idleShare, i) => {
      data.week[0][i] = { days: 1, samples: 2, chance: null, idleShare, meanIdle: idleShare * 2, availableSamples: i === 9 ? 1 : i ? 2 : 0 }
      Object.assign(data.recent[i], data.week[0][i])
    })
    await route.fulfill({ json: data })
  })
  await page.getByRole('button', { name: '空闲趋势' }).click()
  if (isMobile) await page.getByRole('button', { name: '上午' }).click()
  const cells = page.locator('.heatmap button')
  await expect(page.locator('.follow-ups')).toContainText('10 分钟后有空机 9 / 12 次')
  for (let i = 0; i < 9; i++) await expect(cells.nth(i)).toHaveAttribute('data-level', String(i))
  await expect(cells.nth(4)).toHaveCSS('background-color', 'rgb(255, 230, 107)')
  const bars = page.locator('.hourly button')
  await bars.nth(4).click()
  await expect(page.locator('.trend-recent .chart-detail')).toContainText('空闲率 50%')
  for (let i = 0; i < 9; i++) {
    const color = await cells.nth(i).evaluate(el => getComputedStyle(el).backgroundColor)
    await expect(bars.nth(i).locator('.hour-fill')).toHaveCSS('background-color', color)
  }
  await cells.nth(4).click()
  await page.getByRole('button', { name: '有空机采样占比' }).click()
  await expect(cells.nth(4)).toHaveAttribute('data-level', '8')
  await expect(cells.nth(9)).toHaveAttribute('data-level', '4')
  await expect(page.locator('.week-chart .chart-detail')).toContainText('2 次采样中 2 次有空机')
  await page.getByRole('button', { name: '平均空闲率' }).click()
  await expect(page.locator('.week-chart .chart-detail')).toContainText('空闲率 50%')
})

test('demo loads both forecasts through the unmodified history endpoint', async ({ page }) => {
  const request = page.waitForResponse('**/ja-1/history?kind=all')
  await page.getByRole('button', { name: '空闲趋势' }).click()
  const report = await (await request).json()
  const forecast = page.getByRole('region', { name: '短期空闲估计' })
  for (const minutes of [10, 30]) {
    expect(report.forecasts.some((f: {minutes: number; weeks: number}) => f.minutes === minutes && f.weeks >= report.minDays)).toBe(true)
    const row = report.prediction.rows.find((r: { minutes: number }) => r.minutes === minutes)
    expect(row.scores).toHaveLength(3)
    expect(row.days).toBeGreaterThanOrEqual(3)
    expect(row.meanIdle).toBeGreaterThanOrEqual(0)
    expect(row.meanIdle).toBeLessThanOrEqual(report.prediction.total)
    await expect(forecast).toContainText(`${minutes} 分钟后`)
  }
  await expect(forecast.getByText(/回测平均误差/)).toHaveCount(2)
  await forecast.getByRole('button', { name: '模拟回测' }).click()
  const details = forecast.getByRole('region', { name: '预测回测详情' })
  await expect(details).toContainText('起始空闲率低于 50%')
  await expect(details.locator('.chosen')).toHaveCount(2)
  await expect(details).toContainText('模拟数据，仅供演示')
  await expect(details).toContainText('同星期几相似状态')
  await forecast.getByRole('button', { name: '模拟回测' }).click()
  await expect(details).toHaveCount(0)
  await expect(forecast.locator('b')).toHaveCount(2)
  const washers = page.waitForResponse('**/ja-1/history?kind=washer')
  await page.getByRole('button', { name: '洗衣机', exact: true }).click()
  await washers
  await expect(forecast.locator('b')).toHaveCount(2)
})

test('short-term estimates follow live counts and distinguish unverified results from missing pairs', async ({ page }) => {
  const now = Date.parse('2026-12-13T23:47:00+08:00') / 1000
  let revised = false, uncertain = false, accumulating = false, outdated = false
  await page.route('**/buildings/ja-1/rooms', async route => {
    const data = await (await route.fetch()).json()
    data.serverTime = now
    const machines = data.rooms.flatMap((r: { machines: unknown[] }) => r.machines)
    for (const m of machines) {
      m.observedAt = now
      if (m.operation === 'running') m.estimatedEnd = now + 1200
    }
    machines[1].estimatedEnd = now + (revised ? 1200 : 420)
    if (uncertain) machines[4].estimatedEnd = null
    await route.fulfill({ json: data })
  })
  await page.route('**/ja-1/history?kind=all', async route => {
    const data = await (await route.fetch()).json()
    data.outlook[0].at = now - 47 * 60
    data.prediction = {
      at: now, total: 12, idle: 5, within10: revised ? 0 : 1,
      within30: uncertain ? 4 : 5, unknown: uncertain && !outdated ? 1 : 0,
      rows: [
        { minutes: 10, ...(revised ? { training: 12 } : { training: 100, meanIdle: 4.75, method: 'ridge' }), days: 1, checks: 0 },
        { minutes: 30, ...(accumulating ? { training: 8 } : { training: 90, meanIdle: 6.25, method: 'ridge' }), days: 1, checks: 5 },
      ],
    }
    await route.fulfill({ json: data })
  })
  await page.getByRole('button', { name: '刷新设备状态' }).click()
  await page.getByRole('button', { name: '空闲趋势' }).click()
  const predictions = page.locator('.forecast b')
  await expect(predictions).toHaveText(['约 4.8 台', '约 6.3 台'])
  await expect(page.locator('.forecast')).toContainText('明天 00:17')
  await expect(page.locator('.forecast')).toContainText('初步估计 · 回测不足')
  revised = true
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await expect(predictions).toHaveText(['约 6.3 台'])
  await expect(page.locator('.forecast')).toContainText('积累中 · 12 组配对')
  uncertain = true
  const refreshed = page.waitForResponse('**/ja-1/history?kind=all')
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await refreshed
  await expect(page.locator('.forecast')).toContainText('1 台设备结束时间待确认，已纳入估计')
  await expect(predictions).toHaveText(['约 6.3 台'])
  await expect(page.locator('.live-capacity')).toContainText('5 / 12 台')
  accumulating = true
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await expect(page.locator('.forecast')).toContainText('积累中 · 8 组配对')
  await expect(page.locator('.quality')).toHaveText('1 台设备结束时间待确认')
  accumulating = false
  outdated = true
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await expect(page.locator('.forecast')).toContainText('等待更新预测')
  await expect(predictions).toHaveCount(0)
  await page.unrouteAll({ behavior: 'wait' })
})

test('a single dryer uses rates and percentage-point errors, and stale predictions disappear', async ({ page }) => {
  await page.getByRole('button', { name: /选择查看范围/ }).click()
  await page.getByRole('checkbox', { name: '三楼洗衣房' }).check()
  await page.getByRole('button', { name: '确定' }).click()
  await page.getByRole('button', { name: '烘干机', exact: true }).click()
  await page.getByRole('button', { name: '空闲趋势' }).click()
  const forecast = page.locator('.forecast')
  await expect(forecast.locator('b')).toHaveText([/空闲率约 \d+%/, /空闲率约 \d+%/])
  await expect(forecast).toContainText('个百分点')
  const path = '**/ja-1/history?kind=dryer&room=ja-1-f3'
  await page.route(path, async route => {
    const data = await (await route.fetch()).json()
    data.prediction.at -= 120
    await route.fulfill({ json: data })
  })
  const retried = page.waitForResponse(path)
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await retried
  await expect(forecast).toContainText('等待更新预测')
  await expect(forecast.locator('b')).toHaveCount(0)
  await page.unrouteAll({ behavior: 'wait' })
})
