import assert from 'node:assert/strict'

const button = (page, name) => page.getByRole('button', { name, exact: true })

async function staleConfirmation(page) {
  await page.getByText('Ход изменился. Выберите действие заново.').waitFor()
  assert.ok(await button(page, 'Подтвердить').isDisabled())
  await button(page, 'Отмена').click()
}

export async function roomControls(browser, url) {
  const tabs = await browser.newContext()
  tabs.setDefaultTimeout(7500)
  try {
    const host = await tabs.newPage()
    const other = await tabs.newPage()
    // Drop the first chat message in transit, before the server sees it.
    let drop = true
    await host.routeWebSocket('**/ws', (ws) => {
      const server = ws.connectToServer()
      ws.onMessage((data) => {
        if (drop && JSON.parse(data).action === 'chat') {
          drop = false
          return ws.close()
        }
        server.send(data)
      })
    })
    await host.goto(url)
    await host.getByLabel('Ваше имя').fill('Ведущий')
    await button(host, 'Создать комнату').click()
    await host.waitForURL(/\/\d{4}$/)
    await other.goto(host.url())

    await button(host, 'Правила').click()
    await host.getByLabel('Знаков в секунду').fill('10')
    await button(other, 'Правила').click()
    await other.getByLabel('Знаков в секунду').fill('40')
    await button(other, 'Сохранить').click()
    await host.waitForFunction(() => document.querySelector('input[min="5"]')?.value === '40')
    await host.getByLabel('Автоматический ход вопроса').uncheck()
    await button(host, 'Сохранить').click()
    await button(host, 'Играть одному').click()

    await button(other, 'Меню').click()
    await button(other, 'Следующий раунд').click()
    await button(host, 'Выше неба за 100').click()
    await staleConfirmation(other)
    await button(host, 'Участники').click()
    await button(host, 'Изменить — Ведущий').click()
    await host.getByLabel('Счёт', { exact: true }).fill('777')
    await button(other, 'Разрешить ответы').click()
    await other.locator('.buzz-frame').waitFor()
    await button(other, 'Ответить').click()
    await button(other, 'Верно').click()
    await host.waitForFunction(() => document.querySelector('input[name="points"]')?.value === '100')
    await button(host, 'Закрыть').click()

    await button(host, 'Меню').click()
    await button(host, 'Вернуть вопрос на табло').click()
    await button(other, 'Дальше').click()
    await button(other, 'Выше неба за 200').click()
    await staleConfirmation(host)

    await button(host, 'Чат').click()
    const input = host.getByLabel('Сообщение')
    await input.fill('Сохранилось')
    await button(host, 'Отправить').click()
    await host.locator('.ping.down').waitFor({ state: 'attached' })
    await host.locator('.ping.down').waitFor({ state: 'detached' })
    assert.equal(await input.inputValue(), 'Сохранилось')
    await button(host, 'Отправить').click()
    await host.getByText('Сохранилось', { exact: true }).waitFor()
    await host.waitForFunction(() => document.querySelector('input[aria-label="Сообщение"]')?.value === '')
    console.log('Изменения из второй вкладки, подтверждения хода и повторная отправка в чат проверены')
  } finally {
    await tabs.close()
  }
}
