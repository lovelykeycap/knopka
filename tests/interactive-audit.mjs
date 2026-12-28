// Explicit opt-in for the trusted 120-question test pack only.
// node tests/interactive-audit.mjs path.siq   (optional WEBKIT=1 or DESKTOP=1)
// No media, screenshots, question text or answer keys are written out.
import assert from 'node:assert/strict'
import { resolve } from 'node:path'
import { setTimeout as wait } from 'node:timers/promises'
import { launch } from './launch.mjs'

const file = process.argv[2] || process.env.SIQ_TEST_FILE
assert.ok(file, 'Укажите путь к тестовому паку')
const mobile = !process.env.DESKTOP
const autoStart = (page) => page.getByLabel('Запускать задания этого пака автоматически', { exact: true })
// Question number, 1-based position, start target, running state and countdown.
const scenarios = [
  [37, '1.7.1', '#startBtn', '#game'],
  [38, '1.7.2', '#startBtn', '#game'],
  [39, '1.7.3', '#playBtn', '#c'],
  [40, '1.7.4', '#start-btn', '#screen-game.active'],
  [41, '1.7.5', '#btn-start', '#screen-game.active'],
  [42, '1.7.6', '#startBtn', 'canvas#game', 9],
  [98, '3.4.2', '#startBtn', '#gameScreen.active'],
  [109, '3.6.1', '#startBtn', '#game'],
  [110, '3.6.2', '#start-btn', '#hud'],
  [111, '3.6.3', '#gameCanvas', '#gameCanvas'],
  [112, '3.6.4', '#startBtn', '#gameScreen.active'],
  [113, '3.6.5', '#startBtn', '#vsScreen'],
  [114, '3.6.6', '#PlayButton', '#Stage.GameRunning', 6],
  [118, '4.4.1', '#startBtn', 'canvas#game', 4],
]

function observe() {
  if (window === top) {
    localStorage.setItem('sound', 'off')
    window.WebSocket = class extends WebSocket {
      constructor(...args) {
        super(...args)
        window.socket = this
        this.addEventListener('message', (event) => {
          const message = JSON.parse(event.data)
          if (message.type === 'state') window.snapshot = message.state
        })
      }
    }
  }
  window.inputs = new Set()
  for (const type of ['keydown', 'keyup', 'pointerdown']) {
    addEventListener(type, (e) => inputs.add(type + (e.code || '')), true)
  }
  // Additional mute independent of the app. Preserve the Web Audio clock.
  const play = HTMLMediaElement.prototype.play
  HTMLMediaElement.prototype.play = function () {
    this.muted = true
    return play.call(this)
  }
  const connect = AudioNode.prototype.connect
  AudioNode.prototype.connect = function (node, ...args) {
    if (node instanceof AudioDestinationNode) {
      window.audioClock = this.context
      const mute = this.context.createGain()
      mute.gain.value = 0
      connect.call(mute, node)
      node = mute
    }
    return connect.call(this, node, ...args)
  }
  window.tones = 0
  const oscillator = BaseAudioContext.prototype.createOscillator
  BaseAudioContext.prototype.createOscillator = function () {
    tones++
    return oscillator.call(this)
  }
}

async function drag(page, from, to) {
  if (mobile && !process.env.WEBKIT) {
    const cdp = await page.context().newCDPSession(page)
    const touch = (type, touchPoints) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints })
    await touch('touchStart', [from])
    for (let i = 1; i <= 8; i++) {
      const x = from.x + ((to.x - from.x) * i) / 8
      const y = from.y + ((to.y - from.y) * i) / 8
      await touch('touchMove', [{ x, y }])
    }
    await touch('touchEnd', [])
    await cdp.detach()
  } else {
    // Playwright's WebKit touchscreen only exposes taps.
    if (mobile) await page.touchscreen.tap(from.x, from.y)
    await page.mouse.move(from.x, from.y)
    await page.mouse.down()
    await page.mouse.move(to.x, to.y, { steps: 10 })
    await page.mouse.up()
  }
}

async function exercise(page, [n, , start, running, seconds = 5]) {
  const button = (selector) => (mobile ? page.locator(selector).tap() : page.locator(selector).click())
  const iframe = page.locator('.stage:not(.revealed) .activity iframe')
  // Opt in on #37, open #38 without a tap, then require consent again from #39.
  if (n === 38) {
    await iframe.waitFor()
    assert.ok(await autoStart(page).isChecked(), 'Выбор автозапуска не сохранился')
  } else {
    await page.getByRole('button', { name: 'Запустить задание', exact: true }).waitFor()
    assert.equal(await autoStart(page).isChecked(), false)
    if (n === 37) await autoStart(page).check()
    assert.equal(await iframe.count(), 0, 'Задание загружено до запуска')
    await button('.play-activity')
  }
  assert.equal(await iframe.getAttribute('sandbox'), 'allow-scripts')
  const frame = await (await iframe.elementHandle()).contentFrame()
  const first = (selector) => frame.locator(selector).first()
  // Map CSS coordinates through the transform applied by the quiz.
  async function point(selector) {
    const { u, v } = await first(selector).evaluate((el) => {
      const r = el.getBoundingClientRect()
      if (el.classList.contains('arrow-hit')) {
        const group = el.closest('.arrow-group')
        for (let x = r.x; x <= r.right; x += 3)
          for (let y = r.y; y <= r.bottom; y += 3)
            if (group.contains(document.elementFromPoint(x, y)))
              return { u: x / innerWidth, v: y / innerHeight }
      }
      return { u: (r.x + r.width / 2) / innerWidth, v: (r.y + r.height / 2) / innerHeight }
    })
    const b = await iframe.boundingBox()
    return { x: b.x + u * b.width, y: b.y + v * b.height }
  }
  async function press(selector) {
    const { x, y } = await point(selector)
    if (mobile) await page.touchscreen.tap(x, y)
    else await page.mouse.click(x, y)
  }
  await first(start).waitFor()
  await wait(seconds * 1000 + 400)
  if (n !== 111) await frame.waitForFunction((s) => !document.querySelector(s).disabled, start)
  await press(start)
  await first(running).waitFor()
  await wait(400)
  if (n === 37) {
    const select = first('#game select')
    const next = await select.evaluate((el) => (el.selectedIndex === 1 ? 0 : 1))
    await select.selectOption({ index: next })
    assert.equal(await select.evaluate((el) => el.selectedIndex), next)
  } else if (n === 38) {
    await press('#board .cell:empty')
    await first('#board .cell:not(:empty)').waitFor()
  } else if (n === 40 || n === 113) {
    if (n === 113) await wait(3200)
    for (const key of n === 40 ? ['KeyQ'] : ['ArrowRight', 'KeyJ']) {
      await button('.keypad [aria-label="' + key + '"]')
      await frame.waitForFunction((k) => inputs.has('keydown' + k) && inputs.has('keyup' + k), key)
    }
  } else if (n === 41) {
    await frame.waitForFunction(() => !document.querySelector('#grid.disabled,#grid .disabled,#grid .lit'))
    await wait(900)
    await press('#grid > *')
    await first('#grid .correct,#grid .wrong,#screen-end.active').waitFor()
  } else if (n === 42 || n === 118) {
    const time = await frame.evaluate(() => audioClock.currentTime)
    await frame.evaluate(() => inputs.clear())
    await press(running)
    await frame.waitForFunction((t) => inputs.has('pointerdown') && audioClock.currentTime > t + 0.1, time)
  } else if (n === 98) {
    await drag(page, await point('.leader-card'), await point('.drop-zone'))
    await first('.filled,.placed').waitFor()
  } else if (n === 109) {
    const before = await frame.evaluate(() => tones)
    await press('#pressBtn')
    await frame.waitForFunction((count) => tones > count, before)
  } else if (n === 111) {
    await frame.waitForFunction(() => state === S.AIM)
    await press(start)
    await frame.waitForFunction(() => state !== S.AIM)
  } else if (n === 112) {
    const count = await frame.locator('.arrow-group').count()
    await press('.arrow-hit')
    await frame.waitForFunction(
      (c) =>
        document.querySelectorAll('.arrow-group').length !== c || !!document.querySelector('.lost,.blocked'),
      count,
    )
  } else {
    if (n === 110) {
      const from = await point('canvas:not(#particles-bg)')
      await drag(page, from, { x: from.x + 45, y: from.y + 20 })
    } else await press(running)
    const timer = first({ 39: '#timer', 110: '#hud-time', 114: '#TimeLabel' }[n])
    const elapsed = await timer.evaluate(async (el) => {
      const before = el.textContent
      await new Promise((resolve) => setTimeout(resolve, 1300))
      return before !== el.textContent
    })
    assert.ok(elapsed)
  }
  assert.equal(await page.locator('.activity-error').count(), 0)
}

await launch(async (browser, url) => {
  assert.match(url, /^http:\/\/localhost:\d+$/)
  const context = await browser.newContext({
    viewport: mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    isMobile: mobile,
    hasTouch: mobile,
    serviceWorkers: 'block',
  })
  const errors = []
  await context.route('**/*', (route) => {
    if (new URL(route.request().url()).origin === url) return route.continue()
    errors.push('Внешний запрос')
    return route.abort()
  })
  const externalSocket = (u) => u.origin !== url.replace('http:', 'ws:')
  await context.routeWebSocket(externalSocket, (ws) => ws.close())
  await context.addInitScript(observe)
  const page = await context.newPage()
  page.setDefaultTimeout(8000)
  page.on('pageerror', () => errors.push('JavaScript'))
  await page.goto(url)
  await page.getByLabel('Ваше имя').fill('Проверка')
  await page.locator('input[type=file]').setInputFiles(resolve(file), { timeout: 60000 })
  await page.locator('.pack-title .restriction').first().waitFor({ timeout: 30000 })
  await page.getByRole('button', { name: 'Создать комнату' }).click()
  await page.waitForFunction(() => window.snapshot?.phase === 'lobby')
  assert.equal(await page.evaluate(() => snapshot.package.questions), 120)
  const send = async (action, fields = {}) => {
    const prev = await page.evaluate(
      ({ action, fields }) => {
        const { turn } = snapshot
        socket.send(JSON.stringify({ turn, action, ...fields }))
        return turn
      },
      { action, fields },
    )
    await page.waitForFunction((t) => snapshot.turn > t, prev)
    return page.evaluate(() => snapshot.phase)
  }
  await send('start')
  let round = 1
  for (const scenario of scenarios) {
    const [n, position] = scenario
    console.log('Интерактивное задание №' + n)
    const [r, t, q] = position.split('.').map(Number)
    while (round < r) {
      await send('round')
      round++
    }
    let phase
    if (r === 4) {
      for (let theme = 0; theme < 6; theme++) if (theme !== t - 1) await send('eliminate', { theme })
      phase = await send('bet', { amount: 1 })
    } else phase = await send('pick', { theme: t - 1, question: q - 1 })
    while (phase === 'read')
      phase = await send(await page.evaluate(() => (snapshot.actions.includes('open') ? 'open' : 'next')))
    await exercise(page, scenario)
    const reply = page.locator('.activity-bar').getByRole('button', { name: 'Ответить', exact: true })
    if (mobile) await reply.tap()
    else await reply.click()
    await page.locator('.activity').waitFor({ state: 'hidden' })
    if (n === 38) await autoStart(page).uncheck()
    await page.getByLabel('Ваш ответ').fill('Проверка')
    await page.getByRole('button', { name: 'Отправить ответ' }).click()
    await page.waitForFunction(
      () =>
        window.snapshot.actions?.includes('correct') &&
        window.snapshot.players.some((player) => player.answer === 'Проверка'),
    )
    phase = await send('correct')
    assert.equal(phase, 'reveal')
    while (phase === 'reveal') phase = await send('next')
  }
  assert.deepEqual(errors, [])
  console.log('Проверены все 14 интерактивных заданий')
})
