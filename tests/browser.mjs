// Run npm run build first. The server and fixture are local to this test run.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
import { launch } from './launch.mjs'
import { multiplayer } from './multiplayer.mjs'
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
    return img?.complete && img.naturalWidth === 1000 && img.naturalHeight === 260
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
  await button(player, 'Ждите рамку').waitFor()
  const images = await Promise.all(pages.map(checkImage))
  assert.equal(new Set(images).size, 1)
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
    await text(page.locator('.scores'), '100')
  }
  await player.reload()
  await text(player.locator('.scores'), '100')
  await button(host, 'Дальше').click()
  console.log('Касание в мобильном режиме, письменный ответ, PNG и счёт после переподключения проверены')

  await cell(player, 200).tap()
  await Promise.all(
    pages.map((page) =>
      page.waitForFunction(() => {
        const audio = document.querySelector('.stage audio')
        return audio?.readyState >= 2 && audio.duration === 1.5
      }),
    ),
  )
  if (process.env.CHECK_FFMPEG) {
    const original = await player.locator('.stage audio').getAttribute('src')
    const result = await player.request.get(url + original + '?compat=audio', {
      headers: { Range: 'bytes=0-31' },
    })
    assert.equal(result.status(), 206)
    assert.equal(result.headers()['content-type'], 'audio/mp4')
    assert.equal((await result.body()).toString('ascii', 4, 8), 'ftyp')
    await player.locator('.media-tools summary').tap()
    await button(player, 'Преобразовать на компьютере ведущего').tap()
    await player.waitForFunction(() => {
      const m = document.querySelector('.stage audio')
      return m?.src.includes('?compat=audio') && m.readyState >= 2
    })
    console.log('Совместимая звуковая дорожка M4A и HTTP Range проверены')
  }
  await player.locator('.stage audio').evaluate((audio) => audio.play())
  await player.waitForFunction(() => document.querySelector('audio').currentTime > 0.1)
  // The host's WAV duration report should replace the 15 s fallback.
  await player.locator('button.buzz').waitFor()
  await button(host, 'Показать ответ').click()
  await button(host, 'Дальше').click()

  await cell(player, 300).tap()
  for (const page of pages) {
    const frame = page.locator('.stage iframe')
    await text(frame.contentFrame(), '?')
    assert.equal(await frame.getAttribute('sandbox'), '', 'Ограничения HTML не включены')
    await checkWidth(page)
  }
  await button(host, 'Показать ответ').click()
  await button(host, 'Дальше').click()
  console.log('Медиа во всех трёх контекстах загружены, WAV воспроизведён, HTML изолирован')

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
})
