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
    await ctx.route(
      (u) => u.origin !== url,
      (route) => {
        errors.push('Внешний запрос')
        return route.abort()
      },
    )
    await ctx.routeWebSocket(
      (u) => u.origin !== url.replace('http:', 'ws:'),
      (ws) => ws.close(),
    )
    if (mobile && process.env.CHECK_FFMPEG && !process.env.WEBKIT) {
      // Exercise mixed rooms even on Macs where Chrome supports AV1.
      await page.addInitScript(() => {
        const supports = HTMLMediaElement.prototype.canPlayType
        HTMLMediaElement.prototype.canPlayType = function (type) {
          return type.includes('av01') ? '' : supports.call(this, type)
        }
      })
    }
    await page.addInitScript(() => {
      if (window !== top) return
      document.addEventListener(
        'playing',
        (event) => {
          if (event.target.matches('.stage video')) console.debug('stage video playing')
        },
        true,
      )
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
  await host.locator('.pack-title .restriction').first().waitFor({ timeout: 60000 })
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
    if (p === phone) assert.equal(await p.locator('.time').count(), 0)
    // The pack can set a short countdown before accepting input.
    await p.locator('.activity .buzz-frame').waitFor()
    if (p === host) await p.locator('.activity-bar .time').waitFor()
    else assert.equal(await p.locator('.activity-bar .time').count(), 0)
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
  await button(phone.locator('.activity-bar'), 'Ответить').tap()
  await phone.getByLabel('Ваш ответ').fill('Проверка')
  await button(phone, 'Отправить ответ').tap()
  await host.locator('.activity').waitFor({ state: 'hidden' })
  await host.getByRole('status').getByText('Проверка', { exact: true }).waitFor()
  await button(host, 'Верно').click()
  await phone.locator('.revealed').waitFor()
  await host.locator('.board').waitFor()
  console.log('Интерактив №37 у ведущего и игрока, ответ, оценка и автоматический возврат на табло проверены')
  const [elapsed] = await Promise.all([
    (async () => {
      await cell(0, 0).click()
      await phone.locator('.reading-hidden').waitFor({ state: 'attached' })
      await phone.locator('.stage video').waitFor()
      return Date.now()
    })(),
    ...pages.map((p) => p.waitForEvent('console', (m) => m.text() === 'stage video playing')),
  ])
  for (const p of pages) {
    await p.waitForFunction(() => {
      const video = document.querySelector('.stage video')
      if (!video || !video.videoWidth || video.clientWidth < 300 || !video.clientHeight) return false
      if (video.controls) throw Error('У видео виден ручной плеер')
      return video.played.length && video.played.end(0) > video.played.start(0)
    })
  }
  await host.locator('.stage-head .time').waitFor()
  assert.equal(await phone.locator('.time').count(), 0)
  const clip = await phone.locator('.stage video').boundingBox()
  const buzzer = await button(phone, 'Ответить').boundingBox()
  assert.ok(clip.y + clip.height <= buzzer.y, 'Кнопка закрывает видео')
  await phone.touchscreen.tap(clip.x + clip.width / 2, clip.y + clip.height / 2)
  await phone.waitForFunction(
    (time) => {
      const video = document.querySelector('.stage video')
      return video && !video.paused && video.currentTime > time + 0.25
    },
    await phone.locator('.stage video').evaluate((el) => el.currentTime),
  )
  await host.waitForFunction(() => document.querySelector('.stage video')?.duration > 0)
  const duration = await host.locator('.stage video').evaluate((el) => el.duration)
  assert.ok(Number.isFinite(duration))
  await phone.locator('.buzz-frame').waitFor({ timeout: duration * 1000 + 5500 })
  assert.ok(Date.now() - elapsed >= duration * 1000 - 500)
  await phone.waitForFunction(() => document.querySelector('.stage video')?.paused)
  await button(phone, 'Ответить').tap()
  await phone.getByLabel('Ваш ответ').waitFor()
  await button(host, 'Верно').click()
  await phone.locator('.revealed').waitFor()
  console.log('№1 прошёл без пропуска, видео длилось', duration, 'с до открытия кнопки')
  if (process.env.CHECK_FFMPEG) {
    await host.locator('.board').waitFor()
    // Music 200 is AV1 with an Opus track. Observe autoplay before evaluating
    // anything in the page, so WebKit does not receive a synthetic gesture.
    await Promise.all([
      ...pages.map((p) =>
        p.waitForEvent('console', {
          predicate: (m) => m.text() === 'stage video playing',
          timeout: 55000,
        }),
      ),
      cell(2, 1).click(),
    ])
    const sources = await Promise.all(
      pages.map((p) =>
        p.locator('.stage video').evaluate((v) => {
          if (v.paused || v.muted || !v.volume || v.audioTracks?.length === 0)
            throw Error('Видео запустилось без звука')
          return v.currentSrc
        }),
      ),
    )
    assert.equal(sources[0], sources[1])
    assert.equal(new URL(sources[0]).search, '?compat=auto')
    const clip = await host.request.get(sources[0], { headers: { Range: 'bytes=0-65535' } })
    assert.equal(clip.status(), 206)
    const header = await clip.body()
    assert.ok(header.includes('avc1') && header.includes('mp4a'))
    assert.notEqual(clip.headers().etag, (await host.request.head(sources[0].split('?')[0])).headers().etag)
    console.log('«Музыка» за 200 автоматически запустилась в H.264/AAC у ведущего и игрока')
  }
  assert.deepEqual(errors, [])
})
