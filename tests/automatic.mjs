// A full two-screen question with no host navigation between pick and verdict.
// Use real server time. The phone's clock is deliberately ten seconds ahead.
import assert from 'node:assert/strict'
import { launch } from './launch.mjs'

const button = (page, name) => page.getByRole('button', { name, exact: true })
const revealed = (page) => page.locator('.reading-text').evaluate((el) => el.innerText)

await launch(async (browser, url) => {
  const host = await browser.newPage()
  const phone = await browser.newPage({
    viewport: { width: 375, height: 720 },
    hasTouch: true,
    isMobile: true,
  })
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
  assert.equal(await phone.locator('.buzz-frame,button.buzz').count(), 0)
  await phone.waitForFunction(() =>
    document.querySelector('.reading-text')?.textContent.startsWith('У рояля'),
  )
  await phone.locator('.early-buzz').tap()
  await phone.locator('.blocked-buzz').waitFor()
  await phone.locator('.buzz-frame').waitFor()
  assert.equal(await phone.locator('.blocked-buzz').isDisabled(), true)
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
  await phone.locator('button.buzz').tap()
  await phone.getByLabel('Ваш ответ').fill('Клавиатура')
  await button(phone, 'Отправить ответ').tap()
  await host.getByRole('status').getByText('Клавиатура', { exact: true }).waitFor()
  await button(host, 'Верно').click()
  await phone.locator('.revealed').waitFor()
  await button(host, 'Выше неба за 100').waitFor()
  await phone.locator('.scores').getByText('400', { exact: true }).waitFor()
  console.log(
    'Чтение в два этапа, фальстарт, рамка, ввод ответа и возврат на табло прошли без ручного переключения',
  )
})
