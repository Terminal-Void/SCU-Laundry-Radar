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
  await expect(page.locator('.outlook-row b').first()).toHaveText(`${Math.round(report.outlook[0].chance * 100)}%`)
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

test('cold start and missing samples do not imply zero chance', async ({ page }) => {
  await page.route('**/ja-1/history?kind=all', route => route.fulfill({ json: { samples: 0 } }))
  await page.getByRole('button', { name: '空闲趋势' }).click()
  await expect(page.locator('.trends')).toContainText('近 28 天暂无有效采样')
  await page.route('**/ja-1/history?kind=washer', async route => {
    const data = await (await route.fetch()).json()
    const empty = { days: 0, samples: 0, chance: null, idleShare: null, meanIdle: null }
    data.outlook = data.outlook.map((h: { at: number }) => ({ ...h, ...empty }))
    data.recent[0] = { ...data.recent[0], ...empty }
    data.recent[1].meanIdle = 0
    data.week[0][0] = empty
    data.week[0][1].idleShare = 0
    await route.fulfill({ json: data })
  })
  await page.getByRole('button', { name: '洗衣机', exact: true }).click()
  await expect(page.getByText('样本不足')).toHaveCount(4)
  await expect(page.locator('.hourly button').first()).toHaveAccessibleName(/无采样/)
  await expect(page.locator('.hourly button').nth(1)).toHaveAccessibleName(/平均 0 台空闲/)
  await expect(page.locator('.heatmap button').first()).toHaveAttribute('data-level', 'none')
  await expect(page.locator('.heatmap button').nth(1)).toHaveAttribute('data-level', '0')
})
