// Run npm run build first. The server and fixture are local to this test run.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
import { launch } from './launch.mjs'
import { multiplayer } from './multiplayer.mjs'
import { roomControls } from './room-controls.mjs'
import { sessions } from './sessions.mjs'
import { touch } from './touch.mjs'

const button = (page, name) => page.getByRole('button', { name, exact: true })
const text = (page, value) => page.getByText(value, { exact: true }).waitFor()
const cell = (page, price) => button(page, 'Мультимедиа за ' + price)

async function checkWidth(page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
  assert.ok(overflow <= 1, 'Горизонтальная прокрутка на ' + overflow + ' пикселей')
}

async function checkImage(page) {
  await page.waitForFunction(() => {
    const img = document.querySelector('.stage img')
    return img?.complete && img.naturalWidth === 1000 && img.naturalHeight === 260 && img.clientWidth >= 300
  })
  return page.locator('.stage img').getAttribute('src')
}

async function run(browser, url, pack) {
  // browser.newPage creates a fresh browser context with its own local storage.
  const host = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const player = await browser.newPage({
    viewport: { width: 390, height: 844 },
    isMobile: true,
    hasTouch: true,
    deviceScaleFactor: 2,
  })
  const viewer = await browser.newPage({ viewport: { width: 1024, height: 768 } })
  const pages = [host, player, viewer]
  const errors = []
  for (const page of pages) {
    page.setDefaultTimeout(10_000)
    // Observe the short clip before querying the page. A Playwright evaluation
    // during startup can itself grant user activation in WebKit.
    await page.addInitScript(() => {
      if (window !== top) return
      // One media load can involve multiple HTTP Range requests in WebKit.
      window.audioLoads = []
      document.addEventListener(
        'loadstart',
        (event) => {
          if (event.target.matches('.stage audio[src]')) window.audioLoads.push(event.target.src)
        },
        true,
      )
      document.addEventListener(
        'playing',
        (event) => {
          if (event.target.matches('.stage audio')) console.debug('stage audio playing')
        },
        true,
      )
    })
    page.on('pageerror', (error) => errors.push(error.message))
    page.on('response', (response) => {
      if (response.status() >= 400 && response.url().includes('/api/')) {
        errors.push(response.status() + ' ' + response.url())
      }
    })
  }

  await host.goto(url)
  await host.getByLabel('Ваше имя').fill('Дима')
  await host.locator('input[type=file]').setInputFiles(pack)
  await text(host, 'Пять чувств')
  await button(host, 'Создать комнату').click()
  await host.waitForURL(/\/\d{4}$/)
  const code = new URL(host.url()).pathname.slice(1)
  await host.goto(url)
  await button(host, 'Вернуться в комнату ' + code).click()
  await host.waitForURL(/\d{4}$/)
  await host.waitForFunction(() => document.querySelector('img.qr')?.naturalWidth > 0)

  await player.goto(host.url())
  await player.getByLabel('Ваше имя').fill('Аня')
  await checkWidth(player)
  await button(player, 'Войти в комнату').tap()
  await viewer.goto(url)
  await button(viewer, 'Войти по коду').click()
  await viewer.getByLabel('Код комнаты').fill(code)
  await viewer.getByLabel('Ваше имя').fill('Лёша')
  await button(viewer, 'Зритель').click()
  await button(viewer, 'Войти зрителем').click()
  await Promise.all(pages.map((page) => text(page, 'Комната ' + code)))
  await text(host, 'Лёша')
  await checkWidth(player)

  await button(player, 'Чат').tap()
  await player.getByLabel('Сообщение').fill('Можно начинать')
  await button(player, 'Отправить').tap()
  await button(host, 'Чат').click()
  await text(host, 'Можно начинать')
  await button(host, 'Закрыть').click()
  await button(player, 'Закрыть').tap()
  console.log('Загрузка .siq, QR-код, два способа входа и чат прошли проверку')

  await button(host, 'Меню').click()
  const popup = host.context().waitForEvent('page')
  await button(host, 'Открыть табло в новой вкладке').click()
  const display = await popup
  await text(display, 'Комната ' + code)
  await button(host, 'Начать игру').click()
  await cell(display, 100).waitFor()
  assert.ok(await cell(display, 100).isDisabled(), 'Отдельное табло не получило полномочия ведущего')
  await display.reload()
  await cell(display, 100).waitFor()
  await display.close()
  await cell(viewer, 100).waitFor()
  assert.ok(await cell(viewer, 100).isDisabled(), 'Зритель не выбирает вопросы')
  await checkWidth(player)
  await cell(player, 100).tap()
  await button(player, 'Ответить').waitFor()
  const images = await Promise.all(pages.map(checkImage))
  assert.equal(new Set(images).size, 1)
  await host.locator('.stage-head .time').waitFor()
  for (const page of [player, viewer]) assert.equal(await page.locator('.time').count(), 0)
  await checkWidth(player)
  await player.locator('.buzz-frame').waitFor()
  await checkWidth(player)
  await player.getByRole('button', { name: /^Ответить/ }).tap()
  await player.getByLabel('Ваш ответ').fill('Круг')
  await button(player, 'Отправить ответ').tap()
  await text(host.getByRole('status'), 'Круг')
  await button(host, 'Верно').click()
  for (const page of pages) {
    await text(page, 'Правильный ответ')
    assert.notEqual(await checkImage(page), images[0], 'Загружена иллюстрация ответа')
    if (page !== host) assert.equal(await page.locator('.time').count(), 0)
    await text(page.locator('.scores'), '100')
  }
  await button(host, 'Дальше').click()
  console.log('Касание в мобильном режиме, письменный ответ и PNG проверены')

  // Only the host sees an undecodable original. Its real recording and the
  // other browsers' copies stay intact so the server can convert the WAV.
  const checkConversion = !!process.env.CHECK_FFMPEG
  let unsupportedSource
  const originalMedia = (u) =>
    u.origin === url && u.pathname.startsWith('/api/rooms/' + code + '/media/') && !u.search
  if (checkConversion) {
    await host.route(originalMedia, (route) => {
      if (route.request().method() !== 'GET') return route.continue()
      unsupportedSource = route.request().url()
      return route.fulfill({ status: 200, contentType: 'audio/x-unsupported', body: Buffer.alloc(256) })
    })
  }

  // The host chooses. On the phone only the normal join and game interactions
  // have granted permission so far. Reloading would lose it in WebKit.
  await Promise.all([
    ...pages.map((page) => page.waitForEvent('console', (m) => m.text() === 'stage audio playing')),
    cell(host, 200).click(),
  ])
  await Promise.all(
    pages.map((page) =>
      page.waitForFunction(
        (converted) => {
          const audio = document.querySelector('.stage audio')
          if (!audio || audio.readyState < 2 || !Number.isFinite(audio.duration)) return false
          // AAC encoder padding can change the decoded duration by a few frames.
          if (Math.abs(audio.duration - 1.5) > (converted ? 0.1 : 0))
            throw Error('Неверная длительность аудио')
          if (new URL(audio.currentSrc).search !== (converted ? '?compat=audio' : ''))
            throw Error('Воспроизведена не та версия аудио')
          if (audio.controls || document.querySelector('.media-tools')) throw Error('Появился ручной плеер')
          // The clip can already have ended. A seek alone gives no played interval.
          let seconds = 0
          const ranges = audio.played
          for (let i = 0; i < ranges.length; ++i) seconds += ranges.end(i) - ranges.start(i)
          return seconds > 0.1
        },
        checkConversion && page === host,
      ),
    ),
  )
  // The host's duration report should replace the 15 s fallback.
  await button(player, 'Ответить').waitFor()
  await player.locator('.buzz-frame').waitFor()
  await player.waitForFunction(() => document.querySelector('.stage audio')?.paused)
  assert.equal(await player.locator('.time').count(), 0)
  if (checkConversion) {
    await host.unroute(originalMedia)
    const original = await player.locator('.stage audio').evaluate((audio) => audio.currentSrc)
    assert.equal(unsupportedSource, original, 'Исходная дорожка не была подменена у ведущего')
    const compatible = original + '?compat=audio'
    assert.deepEqual(
      await host.evaluate(() => window.audioLoads),
      [original, compatible],
      'Ожидался один автоматический переход с WAV на M4A',
    )
    const result = await player.request.get(compatible, {
      headers: { Range: 'bytes=0-31' },
    })
    assert.equal(result.status(), 206)
    assert.equal(result.headers()['content-type'], 'audio/mp4')
    const bytes = await result.body()
    assert.equal(bytes.toString('ascii', 4, 8), 'ftyp')
    assert.match(result.headers()['content-range'], /^bytes 0-31\/\d+$/)
    assert.equal(bytes.length, 32)
    console.log('Автоматический переход на M4A и HTTP Range проверены')
  }
  await button(host, 'Показать ответ').click()
  await player.locator('.revealed').waitFor()
  await player.reload()
  await text(player.locator('.scores'), '100')
  await button(host, 'Дальше').click()
  console.log('Автозапуск аудио на трёх устройствах и счёт после переподключения проверены')

  await cell(player, 300).tap()
  for (const page of pages) {
    const frame = page.locator('.stage iframe')
    await text(frame.contentFrame(), '?')
    assert.equal(await frame.getAttribute('sandbox'), '', 'Ограничения HTML не включены')
    await checkWidth(page)
  }
  await button(host, 'Показать ответ').click()
  await button(host, 'Дальше').click()
  console.log('HTML изолирован на всех трёх устройствах')

  await button(player, 'Особый случай за 100').tap()
  await text(player, 'Без риска')
  await button(host, 'Верно').click()
  await text(player.locator('.scores'), '300')
  await button(host, 'Отменить оценку').click()
  await button(host, 'Неверно').click()
  await text(player, 'Правильный ответ')
  await text(player.locator('.scores'), '100')
  await button(host, 'Дальше').click()

  await button(player, 'Особый случай за 200').tap()
  await button(player, 'Аня').tap()
  await player.getByRole('spinbutton').fill('200')
  await button(player, 'Выбрать').tap()
  await button(host, 'Пропустить чтение').click()
  await text(player, 'Из какого клубня обычно готовят драники?')
  await button(host, 'Верно').click()
  await text(player.locator('.scores'), '300')
  await button(host, 'Дальше').click()

  await button(player, 'Особый случай за 300').tap()
  await button(player, 'Ва-банк').tap()
  await button(host, 'Пропустить чтение').click()
  await text(player, 'Как называется столица Исландии?')
  await button(host, 'Верно').click()
  await text(player.locator('.scores'), '600')
  await button(host, 'Дальше').click()
  console.log('Вопрос без риска, отмена оценки, кот в мешке и аукцион проверены')

  await button(player, 'Календарь').tap()
  await player.getByRole('spinbutton').fill('50')
  await button(player, 'Поставить').tap()
  await player.getByLabel('Ваш ответ').fill('45')
  assert.equal(await player.locator('.time').count(), 0)
  await button(player, 'Отправить ответ').tap()
  await text(host.getByRole('status'), '45')
  await button(host, 'Верно').click()
  await button(host, 'Дальше').click()
  for (const page of pages) {
    await text(page, 'Итоги игры')
    await text(page, '650')
  }
  assert.deepEqual(errors, [])
  console.log('Финал, ставка, итоговые очки и синхронизация результатов проверены')
}

await launch(async (browser, url, work) => {
  const pack = join(work, 'media.siq')
  execFileSync('go', ['run', './tests/fixture', pack], { stdio: 'inherit' })
  await run(browser, url, pack)
  const touchPack = join(work, 'touch.siq')
  execFileSync('go', ['run', './tests/fixture', '-touch', touchPack], { stdio: 'inherit' })
  await touch(browser, url, touchPack)
  await multiplayer(browser, url)
  await roomControls(browser, url)
  await sessions(browser, url)
})
