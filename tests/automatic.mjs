// A full two-screen question with no host navigation between pick and verdict.
// Use real server time. The phone's clock is deliberately ten seconds ahead.
import assert from 'node:assert/strict'
import { launch } from './launch.mjs'

const button = (page, name) => page.getByRole('button', { name, exact: true })
const revealed = (page) => page.locator('.reading-text').evaluate((el) => el.innerText)

async function observeBuzzer(page) {
  const control = button(page, 'Ответить')
  const original = await control.elementHandle()
  const appearance = () =>
    control.evaluate((el, original) => {
      if (el !== original) throw Error('Кнопка была заменена при появлении рамки')
      const { backgroundColor, color, boxShadow, opacity } = getComputedStyle(el)
      const { x, y, width, height } = el.getBoundingClientRect()
      return { label: el.innerText, backgroundColor, color, boxShadow, opacity, x, y, width, height }
    }, original)
  const before = await appearance()
  assert.equal(await page.locator('.buzz-frame').count(), 0)
  assert.equal(before.backgroundColor, 'rgb(98, 101, 107)')
  return async () => {
    await page.locator('.buzz-frame').waitFor()
    assert.deepEqual(await appearance(), before, 'Рамка изменила вид или положение кнопки')
    await original.dispose()
  }
}

await launch(async (browser, url) => {
  const host = await browser.newPage()
  const phone = await browser.newPage({
    viewport: { width: 375, height: 720 },
    hasTouch: true,
    isMobile: true,
  })
  async function checkClocks() {
    assert.equal(await phone.locator('.time').count(), 0, 'У игрока виден обратный отсчёт')
    await host.locator('.stage-head .time').waitFor()
  }
  await phone.addInitScript(() => {
    const now = Date.now
    Date.now = () => now() + 10000
  })
  for (const p of [host, phone]) p.setDefaultTimeout(9500)
  await host.goto(url)
  await host.getByLabel('Ваше имя').fill('Ведущий')
  await button(host, 'Создать комнату').click()
  await host.waitForURL(/\/\d{4}$/)
  await phone.goto(host.url())
  await phone.getByLabel('Ваше имя').fill('Игрок')
  await button(phone, 'Войти в комнату').tap()
  await host.getByText('Игрок', { exact: true }).first().waitFor()
  await button(host, 'Начать игру').click()
  await button(host, 'Двойной смысл за 400').click()
  await phone.locator('.reading-hidden').waitFor({ state: 'attached' })
  const partial = await revealed(phone)
  assert.ok(partial.length > 0 && partial.length < (await phone.locator('.prompt').textContent()).length)
  await phone.waitForFunction(
    (len) => document.querySelector('.reading-text')?.innerText.length > len,
    partial.length,
  )
  assert.equal(await phone.locator('.buzz-frame').count(), 0)
  await button(phone, 'Ответить').waitFor()
  await checkClocks()
  // Press halfway through the second fragment so the personal penalty
  // reliably overlaps the frame, even on a busy test machine.
  await phone.waitForFunction(() => {
    const text = document.querySelector('.reading-text')
    return text?.textContent.startsWith('У рояля') && text.innerText.length >= 20
  })
  await button(phone, 'Ответить').tap()
  await phone.getByText('Фальстарт', { exact: true }).waitFor()
  assert.ok(await button(phone, 'Ответить').isDisabled())
  await checkClocks()
  await phone.locator('.buzz-frame').waitFor()
  assert.ok(await button(phone, 'Ответить').isDisabled())
  await checkClocks()
  for (const page of [phone, host]) {
    const frame = page.locator('.buzz-frame')
    await frame.waitFor()
    assert.ok(
      await frame.evaluate((el) => {
        const r = el.getBoundingClientRect()
        return r.x === 0 && r.y === 0 && r.width >= innerWidth - 1 && r.height >= innerHeight - 1
      }),
    )
    await page.waitForFunction(
      () => Number(document.querySelector('.buzz-frame-time')?.getAttribute('stroke-dashoffset')) < -0.01,
    )
  }
  await button(phone, 'Ответить').tap()
  await phone.getByLabel('Ваш ответ').fill('Клавиатура')
  await checkClocks()
  await button(phone, 'Отправить ответ').tap()
  await host.getByRole('status').getByText('Клавиатура', { exact: true }).waitFor()
  await button(host, 'Верно').click()
  await phone.locator('.revealed').waitFor()
  await checkClocks()
  await button(host, 'Выше неба за 100').waitFor()
  await phone.locator('.scores').getByText('400', { exact: true }).waitFor()

  await button(host, 'Меню').click()
  await button(host, 'Начать заново').click()
  await button(host, 'Подтвердить').click()
  await button(host, 'Правила').click()
  await host.getByLabel('Ведущий тоже играет').check()
  await button(host, 'Сохранить').click()
  await host.getByText('Ведущий и игрок', { exact: true }).waitFor()
  await button(host, 'Начать игру').click()
  await button(host, 'Выше неба за 100').click()
  const observers = await Promise.all([host, phone].map(observeBuzzer))
  assert.equal(await host.locator('.time').count(), 0, 'Играющий ведущий видит таймер чтения')
  await Promise.all(observers.map((check) => check()))
  assert.equal(await host.locator('.time').count(), 0, 'Играющий ведущий видит таймер нажатия')
  console.log(
    'Чтение в два этапа, фальстарт, рамка, ввод ответа и возврат на табло прошли без ручного переключения',
  )
})
