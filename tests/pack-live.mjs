// Run only against the trusted test package. The browser never skips a fragment.
import assert from 'node:assert/strict'
import { launch } from './launch.mjs'
const file = process.argv[2] || process.env.SIQ_TEST_FILE
assert.ok(file, 'Укажите путь к тестовому паку')
const button = (p, name) => p.getByRole('button', { name, exact: true })
await launch(async (browser, url) => {
  // Guard outbound navigation even if the embedded document contains a URL.
  const errors = []
  async function device(mobile) {
    const page = await browser.newPage({
      viewport: mobile ? { width: 375, height: 720 } : { width: 1280, height: 800 },
      hasTouch: mobile,
      isMobile: mobile,
      serviceWorkers: 'block',
    })
    const ctx = page.context()
    await ctx.route('**/*', (route) => {
      if (new URL(route.request().url()).origin === url) return route.continue()
      errors.push('Внешний запрос')
      return route.abort()
    })
    await ctx.routeWebSocket(
      (u) => u.origin !== url.replace('http:', 'ws:'),
      (ws) => ws.close(),
    )
    await page.addInitScript(() => {
      if (top === window) localStorage.setItem('sound', 'off')
    })
    page.on('pageerror', () => errors.push('JavaScript'))
    page.setDefaultTimeout(12500)
    return page
  }
  const host = await device(false)
  const phone = await device(true)
  await host.goto(url)
  await host.getByLabel('Ваше имя').fill('Ведущий')
  await host.locator('input[type=file]').setInputFiles(file, { timeout: 60000 })
  await host.locator('.pack-title .restriction').first().waitFor({ timeout: 30000 })
  await button(host, 'Создать комнату').click()
  await host.waitForURL(/\/\d{4}$/)
  await phone.goto(host.url())
  await phone.getByLabel('Ваше имя').fill('Участник')
  await button(phone, 'Войти в комнату').tap()
  await host.getByText('Участник', { exact: true }).first().waitFor()
  await button(host, 'Начать игру').click()
  const cell = (theme, index) => host.locator('.board-row').nth(theme).locator('.cells button').nth(index)
  await cell(6, 0).click()
  const pages = [host, phone]
  async function start(p) {
    const launch = p.locator('.play-activity')
    await launch.waitFor()
    assert.equal(await p.locator('.activity iframe').count(), 0)
    if (p === phone) await launch.tap()
    else await launch.click()
    const iframe = p.locator('.activity iframe')
    const game = p.frameLocator('.activity iframe')
    const play = game.locator('#startBtn')
    await play.waitFor()
    // The pack can set a short countdown before accepting input.
    await p.locator('.buzz-frame').waitFor()
    await game.locator('#startBtn:enabled').waitFor()
    const box = await iframe.boundingBox()
    const pt = await play.evaluate((el) => {
      const r = el.getBoundingClientRect()
      const x = r.left + r.width / 2,
        y = r.top + r.height / 2
      return {
        visible: el.contains(document.elementFromPoint(x, y)),
        x: x / innerWidth,
        y: y / innerHeight,
        w: r.width / innerWidth,
        h: r.height / innerHeight,
      }
    })
    assert.ok(pt.visible && pt.w * box.width >= 40 && pt.h * box.height >= 24)
    const x = box.x + pt.x * box.width,
      y = box.y + pt.y * box.height
    assert.ok(await iframe.evaluate((el, { x, y }) => el === document.elementFromPoint(x, y), { x, y }))
    if (p === phone) await phone.touchscreen.tap(x, y)
    else await host.mouse.click(x, y)
    const select = game.locator('#game select').first()
    await select.waitFor()
    const next = await select.evaluate((el) => (el.selectedIndex === 1 ? 0 : 1))
    await select.selectOption({ index: next })
    assert.equal(await select.evaluate((el) => el.selectedIndex), next)
  }
  await Promise.all(pages.map(start))
  await phone.locator('.activity-bar .danger').tap()
  await phone.getByLabel('Ваш ответ').fill('Проверка')
  await button(phone, 'Отправить ответ').tap()
  await host.locator('.activity').waitFor({ state: 'hidden' })
  await host.getByRole('status').getByText('Проверка', { exact: true }).waitFor()
  await button(host, 'Верно').click()
  await phone.locator('.revealed').waitFor()
  await host.locator('.board').waitFor()
  console.log('Интерактив №37 у ведущего и игрока, ответ, оценка и автоматический возврат на табло проверены')
  await cell(0, 0).click()
  await phone.locator('.reading-hidden').waitFor({ state: 'attached' })
  await phone.locator('video').waitFor()
  const elapsed = Date.now()
  await host.waitForFunction(() => document.querySelector('.stage video')?.duration > 0)
  const duration = await host.locator('.stage video').evaluate((el) => el.duration)
  assert.ok(Number.isFinite(duration))
  await phone.locator('.buzz-frame').waitFor({ timeout: duration * 1000 + 5500 })
  assert.ok(Date.now() - elapsed >= duration * 1000 - 500)
  await phone.locator('button.buzz').tap()
  await phone.getByLabel('Ваш ответ').waitFor()
  await button(host, 'Верно').click()
  await phone.locator('.revealed').waitFor()
  assert.deepEqual(errors, [])
  console.log('№1 прошёл без пропуска, видео длилось', duration, 'с до открытия кнопки')
})
