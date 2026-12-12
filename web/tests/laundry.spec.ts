import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(page.locator('.machine')).toHaveCount(12)
  await expect(page.getByText('模拟数据', { exact: true })).toBeVisible()
})

test('student can inspect a running dryer and find an idle one', async ({ page }) => {
  await page.getByRole('button', { name: '烘干机', exact: true }).click()
  await expect(page.locator('.machine')).toHaveCount(3)
  await expect(page.locator('.stats .idle strong')).toHaveText('1')
  await page.locator('.machine').filter({ hasText: '07 号烘干机' }).click()
  await expect(page.getByRole('dialog')).toContainText('不可预约')
  await page.getByRole('button', { name: '关闭' }).click()
  await page.getByRole('switch').click()
  await expect(page.locator('.machine')).toHaveCount(1)
  await expect(page.locator('.machine')).toContainText('06 号烘干机')
  await page.getByRole('combobox', { name: '楼栋' }).selectOption('ja-2')
  await page.getByRole('switch').click()
  await expect(page.getByText('暂无符合条件的空闲设备')).toBeVisible()
  await page.getByRole('button', { name: '查看全部设备' }).click()
  await expect(page.locator('.machine')).toHaveCount(3)
})

test('location and favorite persist; favorite navigates back across campuses', async ({ page }) => {
  await page.getByRole('button', { name: '收藏三楼洗衣房' }).click()
  await page.getByLabel('校区').selectOption('wangjiang')
  await expect(page.locator('.machine')).toHaveCount(4)
  await page.reload()
  await expect(page.getByLabel('校区')).toHaveValue('wangjiang')
  await page.getByRole('button', { name: '我的收藏' }).click()
  await page.getByRole('dialog').getByRole('button', { name: /三楼洗衣房/ }).click()
  await expect(page.getByLabel('校区')).toHaveValue('jiangan')
  await expect(page.locator('.machine')).toHaveCount(4)
  await expect(page.getByRole('button', { name: '选择查看范围：三楼洗衣房' })).toBeVisible()
  await expect(page.getByRole('button', { name: '收藏三楼洗衣房' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('三楼洗衣房', { exact: true })).toBeInViewport()
})

test('failed refresh cannot keep old idle machines available', async ({ page }) => {
  const url = '**/buildings/ja-1/rooms'
  const refresh = page.getByRole('button', { name: '刷新设备状态' })
  await page.route(url, route => route.abort())
  await refresh.click()
  await expect(page.getByRole('alert')).toContainText('连接失败')
  await expect(page.locator('.machine .stale')).toHaveCount(12)
  await expect(page.locator('.finishes')).toHaveCount(0)
  await page.getByRole('switch').click()
  await expect(page.locator('.machine')).toHaveCount(0)
  await page.unroute(url)
  await refresh.click()
  await expect(page.locator('.machine')).toHaveCount(5)
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('next finish follows live estimates, area and kind without inventing idle devices', async ({ page }) => {
  let updated = false
  await page.route('**/buildings/ja-1/rooms', async route => {
    const data = await (await route.fetch()).json()
    const now = Date.parse('2026-12-13T23:55:00+08:00') / 1000
    data.serverTime = now
    const machines = data.rooms.flatMap((r: { machines: unknown[] }) => r.machines)
    for (const m of machines) m.observedAt = now
    machines[1].estimatedEnd = now + (updated ? 35 : 10) * 60
    machines[3].estimatedEnd = now + 2 * 60 // reserved
    machines[4].estimatedEnd = now + (updated ? 6 : 30) * 60
    machines[6].estimatedEnd = now
    machines[8].estimatedEnd = null
    machines[10].reservation = 'unknown'
    machines[10].estimatedEnd = now + 60
    await route.fulfill({ json: data })
  })
  const info = page.locator('.finishes')
  await page.getByRole('button', { name: '刷新设备状态' }).click()
  await expect(info).toContainText('明天 00:05')
  await expect(info).toContainText('10 分钟内 1 台')
  await expect(info).toContainText('30 分钟内 2 台')
  await expect(info).toContainText('3 台待确认')
  await expect(info).toContainText('已排除 1 台预约')
  await page.getByRole('switch').click()
  await info.getByRole('button', { name: '查看最早预计结束的设备' }).click()
  await expect(page.getByRole('dialog')).toContainText('02 号洗衣机')
  await page.getByRole('button', { name: '关闭' }).click()
  await page.getByRole('button', { name: '空闲趋势' }).click()
  const timeline = info.locator('.timeline')
  await expect(timeline.getByRole('button', { name: '5 至 10 分钟，预计结束 1 台', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await timeline.getByRole('button', { name: '25 至 30 分钟，预计结束 1 台' }).click()
  await expect(timeline.locator('.finish-list')).toContainText('明天 00:25')
  updated = true
  await page.getByRole('button', { name: '刷新设备和趋势' }).click()
  await expect(info).toContainText('明天 00:01')
  await expect(info).toContainText('05 号洗衣机')
  await expect(info).toContainText('30 分钟内 1 台')
  await expect(timeline.locator('.finish-list')).toContainText('明天 00:01')
  await timeline.getByRole('button', { name: '超过 30 分钟，预计结束 1 台' }).click()
  await expect(timeline.locator('.finish-list')).toContainText('明天 00:30')
  await expect(page.locator('.stats .idle strong')).toHaveText('5')
  await page.getByRole('button', { name: '烘干机', exact: true }).click()
  await expect(info).toContainText('2 台待确认')
  await expect(info.getByRole('button')).toHaveCount(0)
  await page.getByRole('button', { name: /选择查看范围/ }).click()
  await page.getByRole('checkbox', { name: '三楼洗衣房' }).check()
  await page.getByRole('button', { name: '确定' }).click()
  await expect(info).toContainText('1 台待确认')
  await expect(page.locator('.stats .idle strong')).toHaveText('0')
})

test('finish windows show the largest batch in time order and respect the current scope', async ({ page }) => {
  await page.route('**/buildings/ja-1/rooms', async route => {
    const data = await (await route.fetch()).json()
    const machines = data.rooms.flatMap((r: { machines: unknown[] }) => r.machines)
    for (const [i, minutes] of [[1, 5], [3, 1], [4, 15], [6, 14], [8, 11], [10, 40]]) {
      machines[i].estimatedEnd = data.serverTime + minutes * 60
    }
    await route.fulfill({ json: data })
  })
  await page.getByRole('button', { name: '刷新设备状态' }).click()
  const toggle = page.getByRole('button', { name: '结束分布' })
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  const timeline = page.locator('.timeline')
  await expect(timeline.getByRole('button', { name: '10 至 15 分钟，预计结束 3 台' })).toHaveAttribute('aria-pressed', 'true')
  await expect(timeline.locator('.finish-list button')).toContainText(['三楼洗衣房 · 09 号洗衣机', '一楼洗衣房 · 07 号烘干机', '一楼洗衣房 · 05 号洗衣机'])
  await timeline.getByRole('button', { name: /三楼洗衣房 · 09 号洗衣机/ }).click()
  await expect(page.getByRole('dialog')).toContainText('09 号洗衣机')
  await page.getByRole('button', { name: '关闭' }).click()
  await timeline.getByRole('button', { name: '0 至 5 分钟，预计结束 1 台', exact: true }).click()
  await expect(timeline.locator('.finish-list')).toContainText('02 号洗衣机')
  await page.getByRole('button', { name: '空闲趋势' }).click()
  await expect(timeline.locator('.finish-list')).toContainText('02 号洗衣机')
  await toggle.click()
  await expect(timeline).toHaveCount(0)
  await toggle.click()
  await expect(timeline).toBeVisible()
  await page.getByRole('button', { name: /选择查看范围/ }).click()
  await page.getByRole('checkbox', { name: '三楼洗衣房' }).check()
  await page.getByRole('button', { name: '确定' }).click()
  await expect(timeline.locator('.finish-list button')).toHaveCount(1)
  await expect(timeline.locator('.finish-list')).toContainText('三楼洗衣房 · 09 号洗衣机')
  await page.getByRole('button', { name: '烘干机', exact: true }).click()
  await expect(timeline).toHaveCount(0)
  await expect(page.locator('.finishes')).toContainText('三楼洗衣房 · 11 号烘干机')
})

test('elapsed ETA does not make a machine idle', async ({ page }) => {
  await page.route('**/buildings/ja-1/rooms', async route => {
    const res = await route.fetch()
    const data = await res.json()
    data.rooms[0].machines[1].estimatedEnd = data.serverTime - 60
    await route.fulfill({ json: data })
  })
  await page.getByRole('button', { name: '刷新设备状态' }).click()
  await expect(page.locator('.machine').nth(1)).toContainText('待确认')
  await expect(page.locator('.machine').nth(1)).toContainText('运行中')
  await expect(page.locator('.stats .idle strong')).toHaveText('5')
})

test('changing buildings cancels an outstanding request and clears the old list', async ({ page }) => {
  const next = '**/buildings/ja-2/rooms'
  await page.route(next, () => {})
  const building = page.getByRole('combobox', { name: '楼栋' })
  const started = page.waitForRequest(next)
  await building.selectOption('ja-2')
  await started
  await expect(page.locator('.machine')).toHaveCount(0)
  const cancelled = page.waitForEvent('requestfailed', r => r.url().includes('/ja-2/rooms'))
  await building.selectOption('ja-1')
  await cancelled
  await expect(page.locator('.machine')).toHaveCount(12)
  await expect(page.getByRole('alert')).toHaveCount(0)
})
