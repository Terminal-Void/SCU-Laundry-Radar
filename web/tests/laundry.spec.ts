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
  await page.getByRole('button', { name: /07 号烘干机/ }).click()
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
  await page.getByRole('switch').click()
  await expect(page.locator('.machine')).toHaveCount(0)
  await page.unroute(url)
  await refresh.click()
  await expect(page.locator('.machine')).toHaveCount(5)
  await expect(page.getByRole('alert')).toHaveCount(0)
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
