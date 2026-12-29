import assert from 'node:assert/strict'
import { launch } from './launch.mjs'

const button = (page, name) => page.getByRole('button', { name, exact: true })
const click = (page, name) => button(page, name).click()
const shows = (page, text) => page.getByText(text, { exact: true }).waitFor()
const join = async (page, name) => {
  await page.getByLabel('Ваше имя').fill(name)
  await click(page, 'Войти в комнату')
  await shows(page, name + ' (вы)')
}

export async function sessions(browser, url) {
  const hosting = await browser.newContext()
  const playing = await browser.newContext()
  const blocked = await browser.newContext()
  for (const context of [hosting, playing, blocked]) context.setDefaultTimeout(7500)
  try {
    const host = await hosting.newPage()
    await host.goto(url)
    await host.getByLabel('Ваше имя').fill('Ведущий')
    await click(host, 'Создать комнату')
    await shows(host, 'Ведущий (вы)')
    const link = host.url()
    const code = link.slice(-4)

    // An explicit choice of name and role must not open the saved host seat.
    const spectator = await hosting.newPage()
    await spectator.goto(url)
    await click(spectator, 'Войти по коду')
    await spectator.getByLabel('Ваше имя').fill('Гость')
    await spectator.getByLabel('Код комнаты').fill(code)
    await click(spectator, 'Зритель')
    await click(spectator, 'Войти зрителем')
    await shows(spectator, 'Гость (вы)')
    await spectator.reload()
    await shows(spectator, 'Гость (вы)')
    await host.reload()
    await shows(host, 'Ведущий (вы)')

    const a = await playing.newPage()
    const b = await playing.newPage()
    await Promise.all([a.goto(link), b.goto(link)])
    await a.route(
      '**/join',
      async (route) => {
        await route.fetch()
        await route.abort()
      },
      { times: 1 },
    )
    await a.getByLabel('Ваше имя').fill('Анна')
    await click(a, 'Войти в комнату')
    await a.getByRole('alert').waitFor()
    assert.equal(await host.getByText('Анна', { exact: true }).count(), 0)
    await Promise.all([join(a, 'Анна'), join(b, 'Борис')])
    await Promise.all([a.reload(), b.reload()])
    await shows(a, 'Анна (вы)')
    await shows(b, 'Борис (вы)')

    await b.close()
    const home = await playing.newPage()
    await home.goto(url)
    const back = 'Вернуться в комнату ' + code
    await button(home, back).waitFor()
    await click(a, 'Меню')
    await click(a, 'Выйти из комнаты')
    await click(a, 'Подтвердить')
    await a.waitForURL(url + '/')
    await click(home, back)
    await shows(home, 'Борис (вы)')

    await blocked.addInitScript(() => {
      for (const key of ['localStorage', 'sessionStorage']) {
        Object.defineProperty(window, key, {
          get() {
            throw new DOMException('Storage disabled', 'SecurityError')
          },
        })
      }
    })
    const phone = await blocked.newPage()
    let presses = 0,
      connections = 0
    await phone.routeWebSocket('**/ws', (socket) => {
      const server = socket.connectToServer()
      connections++
      socket.onMessage((message) => {
        if (JSON.parse(message).action === 'buzz' && ++presses === 1) return
        server.send(message)
      })
    })
    await phone.goto(link)
    await join(phone, 'Лена')
    await click(host, 'Начать игру')
    await click(host, 'Выше неба за 100')
    await click(host, 'Пропустить чтение')
    await phone.locator('.buzz-frame').waitFor()
    await click(phone, 'Ответить')
    await phone.clock.setFixedTime(new Date(Date.now() + 8300))
    await phone.evaluate(() => window.dispatchEvent(new Event('online')))
    await phone.getByRole('button', { name: /^Ответить/ }).click()
    await phone.getByLabel('Ваш ответ').waitFor()
    assert.equal(presses, 2)
    assert.equal(connections, 2)
    console.log('Вкладки, повтор входа и кнопка после восстановления связи проверены')
  } finally {
    await Promise.all([hosting.close(), playing.close(), blocked.close()])
  }
}

if (import.meta.main) await launch(sessions)
