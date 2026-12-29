// Two players need independent browser storage. Exercise actual reconnection
// and the visible controls for correcting a ruling after a public reveal.
import assert from 'node:assert/strict'

const button = (page, name) => page.getByRole('button', { name, exact: true })
const shows = (page, value) => page.getByText(value, { exact: true }).waitFor()

export async function multiplayer(browser, url) {
  const host = await browser.newPage()
  const phone = () =>
    browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })
  const a = await phone()
  const b = await phone()
  const pages = [host, a, b]
  for (const p of pages) p.setDefaultTimeout(7500)
  async function checkDraft(page, input, value) {
    await input.fill(value)
    await button(host, 'Пауза').click()
    await page.locator('.pause').waitFor()
    await button(host.locator('.pause'), 'Продолжить').click()
    assert.equal(await input.inputValue(), value, 'Черновик исчез после паузы')
  }
  try {
    await host.goto(url)
    await host.getByLabel('Ваше имя').fill('Ведущий')
    await button(host, 'Создать комнату').click()
    await host.waitForURL(/\/\d{4}$/)
    for (const [page, name] of [
      [a, 'Аня'],
      [b, 'Борис'],
    ]) {
      await page.goto(host.url())
      await page.getByLabel('Ваше имя').fill(name)
      await button(page, 'Войти в комнату').tap()
      await shows(host, name)
    }
    await button(host, 'Начать игру').click()
    await button(host, 'Выше неба за 100').click()
    // Skipping the read opens the buzzer for A while B serves a false start.
    const blocked = button(b, 'Ответить')
    await blocked.tap()
    await shows(b, 'Фальстарт')
    await button(host, 'Пропустить чтение').click()
    await b.locator('.buzz-frame').waitFor()
    assert.ok(await blocked.isDisabled(), 'Пропуск чтения снял блокировку за фальстарт')
    await a.locator('.buzz-frame').waitFor()
    await button(a, 'Ответить').tap()
    await checkDraft(a, a.getByLabel('Ваш ответ'), 'Луна')
    await button(a, 'Отправить ответ').tap()
    await shows(host.getByRole('status'), 'Луна')
    await button(host, 'Верно').click()
    await shows(b, 'Солнце')
    await button(host, 'Отменить оценку').click()
    await button(host, 'Неверно').click()
    await shows(b.locator('.scores'), '-100')
    await shows(b, 'Правильный ответ')
    assert.equal(await button(b, 'Ответить').count(), 0)
    await button(host, 'Дальше').click()

    // B is the only player with a positive score, then loses connection
    // just as elimination ends. A must never be offered B's place.
    await button(host, 'Выше неба за 200').click()
    await b.locator('.buzz-frame').waitFor()
    await button(b, 'Ответить').tap()
    await button(host, 'Верно').click()
    await shows(b.locator('.scores'), '200')
    await button(host, 'Меню').click()
    await button(host, 'Следующий раунд').click()
    await button(host, 'Подтвердить').click()
    await button(host, 'География').waitFor()
    await button(host, 'Участники').click()
    await button(host, 'Изменить — Аня').click()
    assert.equal(await button(host, 'Передать ход').count(), 0, 'У Ани нет допуска в финал')
    await button(host, 'Изменить — Борис').click()
    await button(host, 'Передать ход').waitFor()
    await button(host, 'Закрыть').click()
    await button(host, 'География').click()
    await b.goto(url)
    await shows(host.locator('.scores'), 'Нет связи')
    await button(host, 'Выдумки').click()
    await button(host, 'Закончить приём ставок').waitFor()
    await b.goto(host.url())
    await checkDraft(b, b.getByRole('spinbutton'), '100')
    await shows(a, 'Игроки делают ставки')
    assert.equal(await a.getByRole('spinbutton').count(), 0)
    await button(b, 'Поставить').tap()
    await b.getByLabel('Ваш ответ').fill('11 раз')
    await button(b, 'Отправить ответ').tap()
    await shows(host.getByRole('status'), '11 раз')
    await button(host, 'Верно').click()
    await button(host, 'Дальше').click()
    for (const p of pages) {
      await shows(p.locator('.results'), '300')
      await shows(p.locator('.results'), '-100')
    }
    console.log('Фальстарт одного игрока, исправление оценки и возврат финалиста после обрыва проверены')
  } finally {
    await Promise.all(pages.map((p) => p.close()))
  }
}
