// Browser walkthrough for the supplied four-round SIQ 5 pack. Run explicitly
// with its path. No question text, keys, screenshots or archive copies are saved.
import assert from 'node:assert/strict'
import { resolve } from 'node:path'
import { setTimeout as wait } from 'node:timers/promises'
import { webkit } from 'playwright-core'
import { launch } from './launch.mjs'

const file = process.argv[2] || process.env.SIQ_TEST_FILE
assert.ok(file, 'Укажите файл пака после --')
const button = (p, name) => p.getByRole('button', { name, exact: true })
const snapshot = (p) => p.evaluate(() => window.snapshot)
const stateAt = async (page, turn) => {
  await page.waitForFunction((t) => window.snapshot?.turn >= t, turn, { polling: 15 })
  return snapshot(page)
}

async function client(browser, width, errors) {
  const page = await browser.newPage({
    viewport: { width, height: width > 600 ? 900 : 844 },
    isMobile: width < 600,
    hasTouch: true,
  })
  page.setDefaultTimeout(7500)
  page.on('pageerror', () => errors.push('JavaScript'))
  page.on('response', (res) => {
    if (res.status() >= 400 && res.url().includes('/api/')) errors.push('HTTP ' + res.status())
  })
  await page.addInitScript(() => {
    if (window.top !== window) return
    window.WebSocket = class extends WebSocket {
      constructor(...args) {
        super(...args)
        window.socket = this
        this.addEventListener('message', (event) => {
          const message = JSON.parse(event.data)
          if (message.type === 'state') {
            if (message.state.turn !== window.snapshot?.turn) window.firstDeadline = message.state.deadline
            window.snapshot = message.state
          }
          if (message.type === 'error') window.auditError = message.error
        })
      }
    }
  })
  return page
}

// The host drives the public protocol. Players tap the actual UI.
let nextCommand = 0
async function send(host, action, fields = {}) {
  // Leave room for heartbeats and automatic playback-length reports.
  await wait(Math.max(0, nextCommand - Date.now()))
  nextCommand = Date.now() + 105
  const before = await host.evaluate(
    ({ action, fields }) => {
      const { turn, actions } = window.snapshot
      if (!actions?.includes(action)) throw new Error('Недоступная команда ' + action)
      window.socket.send(JSON.stringify({ turn, action, ...fields }))
      return turn
    },
    { action, fields },
  )
  if (action === 'score') {
    await host.waitForFunction(
      ({ player, amount }) => window.snapshot.players.find((p) => p.id === player).score === amount,
      fields,
    )
    return snapshot(host)
  }
  return stateAt(host, before + 1)
}

async function inspect(page, turn, reveal) {
  const result = await page.waitForFunction(
    ({ turn, reveal }) => {
      const s = window.snapshot
      if (s.turn !== turn) return false
      if (window.auditError) throw new Error(window.auditError)
      const q = s.question
      if (!q || !document.querySelector('.stage')) return false
      if (document.querySelector('.time')) throw Error('У игрока виден обратный отсчёт')
      if (s.phase === 'buzz' && !document.querySelector('.buzz-frame')) return false
      if (
        !reveal &&
        (q.right || q.wrong || q.target || q.showmanComments || s.players.some((p) => p.suggested != null))
      )
        throw Error('Ключ до разбора')
      if (document.querySelector('.stage .media-error')) throw Error('Ошибка плеера')
      for (const item of (reveal ? q.answer : q.content) || []) {
        if (item.placement === 'replic') throw Error('Показана приватная реплика')
        if (item.type === 'text') {
          if (
            !Array.from(document.querySelectorAll('.stage .prompt')).some(
              (el) => el.textContent === item.text,
            )
          )
            return false
        } else if (item.interactive) {
          if (!document.querySelector('.play-activity') || document.querySelector('.activity iframe'))
            return false
        } else {
          const media = Array.from(document.querySelectorAll('.stage img, .stage video, .stage audio')).find(
            (el) => el.src.includes(item.url),
          )
          if (!media) return false
          if (media instanceof HTMLMediaElement) {
            if (media.controls) throw Error('Появился ручной плеер')
            // A short clip can finish before inspection. In the default
            // mode all question tracks also pause as soon as reading ends.
            if (!item.option) {
              const ranges = media.played
              if (!ranges.length || ranges.end(0) <= ranges.start(0)) return false
              if (!reveal && s.phase !== 'read' && s.settings.falseStarts === 'all' && !media.paused)
                return false
            }
          }
          if (!(media.naturalWidth || media.readyState >= 2)) return false
        }
      }
      if (reveal && !document.querySelector('.stage.revealed')) return false
      if (q.answerType === 'point' && reveal && !document.querySelector('.map .target')) return false
      if (
        !reveal &&
        q.answerOptions?.length &&
        document.querySelectorAll('.options button').length !== q.answerOptions.length
      )
        return false
      if (document.documentElement.scrollWidth > innerWidth + 1)
        throw Error('Страница шире экрана ' + innerWidth)
      return true
    },
    { turn, reveal },
    // On the first request FFmpeg has up to 45 seconds to convert a clip.
    { polling: 25, timeout: 55000 },
  )
  await result.dispose()
}

async function submit(page, q) {
  switch (q.answerType) {
    case 'select': {
      const i = q.answerOptions.findIndex((o) =>
        q.right.some((v) => v === o.key || v === o.text || v.startsWith(o.key + '. ')),
      )
      assert.ok(i >= 0, 'Нет подходящего варианта')
      await page.locator('.options button').nth(i).tap()
      break
    }
    case 'point': {
      const map = page.locator('.map').first()
      await map.scrollIntoViewIfNeeded()
      const rect = await map.boundingBox()
      const img = await map.locator('img').boundingBox()
      assert.ok(
        Math.abs(rect.width - img.width) < 2 && Math.abs(rect.height - img.height) < 2,
        'Смещение картинки',
      )
      await page.touchscreen.tap(rect.x + rect.width * q.target.x, rect.y + rect.height * q.target.y)
      await page.locator('.mark-point').tap()
      break
    }
    default: {
      const input = page.getByLabel('Ваш ответ')
      let answer = 'Проверка'
      if (q.answerType === 'number') {
        assert.equal(await input.getAttribute('inputmode'), 'decimal')
        answer = String(Number(q.right[0].replace(',', '.')) + Math.min(q.answerDeviation || 0, 0.5)).replace(
          '.',
          ',',
        )
      }
      await input.fill(answer)
      await button(page, 'Отправить ответ').tap()
    }
  }
}

async function question(host, players, s, n, stats) {
  if (s.phase === 'give') s = await send(host, 'give', { player: s.players.find((p) => p.eligible).id })
  if (s.phase === 'bet') {
    for (const p of players.values()) {
      await p.getByRole('spinbutton').fill('1')
      await button(p, 'Поставить').tap()
    }
    s = await stateAt(host, s.turn + 1)
  }
  while (s.phase === 'read') {
    await Promise.all([...players.values()].map((p) => inspect(p, s.turn, false)))
    if (s.actions.includes('playback')) {
      // Check the measured reading window before using the host skip.
      // The unmeasured fallback is 15 s. It ends on an integer second,
      // whereas the measured track includes 500 ms of lead-out.
      await host.waitForFunction(
        () => {
          const track = document.querySelector('.stage video, .stage audio')
          const s = window.snapshot
          return (
            track?.duration > 0 &&
            s.duration !== 15000 &&
            s.duration >= Math.ceil(track.duration) * 1000 + 500
          )
        },
        null,
        { polling: 25 },
      )
      stats.playback++
    }
    const current = await snapshot(host)
    s = current.turn === s.turn ? await send(host, s.actions.includes('open') ? 'open' : 'next') : current
  }
  const q = s.question
  const group = s.phase === 'write'
  stats[q.answerType || 'regular'] = (stats[q.answerType || 'regular'] || 0) + 1
  if (q.content?.some((item) => item.interactive)) stats.html++
  await Promise.all([...players.values()].map((p) => inspect(p, s.turn, false)))
  if (s.actions.includes('playback')) {
    await host.waitForFunction(
      () => {
        const track = document.querySelector('.stage video, .stage audio')
        return (
          track?.duration > 0 &&
          window.snapshot.deadline >= window.firstDeadline + Math.ceil(track.duration) * 1000
        )
      },
      null,
      { polling: 25 },
    )
    stats.playback++
  }
  if (s.phase === 'buzz') {
    await button([...players.values()][n % players.size], 'Ответить').tap()
    s = await stateAt(host, s.turn + 1)
  }
  if (group || q.answerType) {
    const targets = group ? [...players.values()] : [players.get(s.question.active)]
    for (const page of targets) await submit(page, q)
    s = await stateAt(host, s.turn + 1)
  }
  do {
    assert.ok(['answer', 'judge'].includes(s.phase))
    if (q.answerType) {
      assert.ok(
        s.players.find((p) => p.id === s.question.active).suggested === true,
        'Неверная оценка приложения',
      )
      await host.locator('.answering .yes').waitFor()
    }
    s = await send(host, 'correct')
  } while (s.phase === 'judge')
  assert.equal(s.phase, 'reveal')
  while (s.phase === 'reveal') {
    await Promise.all([...players.values()].map((p) => inspect(p, s.turn, true)))
    s = await send(host, 'next')
  }
  return s
}

await launch(async (browser, url) => {
  const errors = []
  const host = await client(browser, 1440, errors)
  const players = new Map()
  const devices = []
  const stats = { html: 0, playback: 0 }
  let n = 0
  try {
    await host.goto(url)
    await host.getByLabel('Ваше имя').fill('Ведущий')
    await host.locator('input[type=file]').setInputFiles(resolve(file), { timeout: 60000 })
    await host.locator('.pack-title .restriction').first().waitFor({ timeout: 30000 })
    await button(host, 'Создать комнату').click()
    await host.waitForURL(/\/\d{4}$/)
    for (const width of [390, 360]) {
      // WebKit suspends background video. Use independent processes like physical phones.
      const device = process.env.WEBKIT ? await webkit.launch({ headless: true }) : browser
      if (device !== browser) devices.push(device)
      const p = await client(device, width, errors)
      await p.goto(host.url())
      await p.getByLabel('Ваше имя').fill('Игрок ' + width)
      await button(p, 'Войти в комнату').tap()
      players.set((await stateAt(p, 1)).me, p)
    }
    const lobby = await snapshot(host)
    assert.equal(lobby.package.questions, 120)
    assert.ok(!lobby.package.warnings?.length)
    await host.waitForFunction(() => document.querySelector('.pack-title .cover')?.naturalWidth)
    assert.equal(lobby.settings.falseStarts, 'all')
    if (process.env.SIMULTANEOUS) {
      // The optional second pass covers the interruptible playback mode.
      await button(host, 'Правила').click()
      const mode = host.locator('select[name=falseStarts]')
      await mode.selectOption('off')
      await button(host, 'Сохранить').click()
      await host.waitForFunction(() => window.snapshot.settings.falseStarts === 'off')
    }
    let s = await send(host, 'start')
    while (s.phase === 'board') {
      const theme = s.board.findIndex((t) => t.cells.some((c) => !c.used))
      const cell = s.board[theme].cells.findIndex((c) => !c.used)
      n++
      s = await question(host, players, await send(host, 'pick', { theme, question: cell }), n, stats)
      if (n % 10 === 0 || n === 114) console.log(n, 'вопросов пройдено')
    }
    assert.equal(n, 114)
    for (let target = 0; target < 6; target++) {
      if (target) {
        await send(host, 'reset')
        await send(host, 'start')
        for (const id of players.keys()) await send(host, 'score', { amount: 100, player: id })
        for (let i = 0; i < 3; i++) s = await send(host, 'round')
      }
      for (let theme = 0; theme < 6; theme++)
        if (theme !== target) s = await send(host, 'eliminate', { theme })
      n++
      s = await question(host, players, s, n, stats)
      assert.equal(s.phase, 'finished')
    }
    assert.deepEqual(errors, [])
    assert.deepEqual(stats, { html: 14, playback: 61, regular: 106, select: 9, number: 1, point: 4 })
    console.log(n, 'вопросов, все 6 финалов, два мобильных игрока', stats)
  } catch (error) {
    console.error(
      'Вопрос №' + n,
      await Promise.all(
        [host, ...players.values()].map((p) =>
          p.evaluate(() => [
            window.snapshot?.phase,
            window.snapshot?.turn,
            window.auditError,
            ...Array.from(document.querySelectorAll('.stage video, .stage audio'), (m) => [
              m.readyState,
              m.paused,
              m.currentTime,
              m.played.length,
              m.controls,
              m.error?.code,
            ]),
          ]),
        ),
      ),
    )
    throw error
  } finally {
    await Promise.all(devices.map((d) => d.close()))
  }
})
