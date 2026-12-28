import assert from 'node:assert/strict'

const button = (page, name) => page.getByRole('button', { name, exact: true })

// Hold the finger down through the server's reply. A normal Playwright tap
// often finishes before the controls under the buzzer become active.
async function buzz(phone, trigger, underneath) {
  await trigger.waitFor()
  if (process.env.WEBKIT) {
    // Playwright's WebKit only supports a complete tap.
    await trigger.tap()
    return
  }
  const cdp = await phone.context().newCDPSession(phone)
  const box = await trigger.boundingBox()
  const point = { x: Math.floor(box.x + box.width / 2), y: Math.floor(box.y + box.height / 2) }
  try {
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [point] })
    await phone.locator('.answering[role=status]').waitFor()
    if (underneath) {
      const covered = await phone.evaluate(
        ({ x, y, selector }) => !!document.elementFromPoint(x, y)?.closest(selector),
        { ...point, selector: underneath },
      )
      assert.ok(covered, 'Под пальцем должен быть доступный элемент ' + underneath)
    }
    const clicks = await phone.evaluateHandle(() => {
      const targets = []
      document.addEventListener('click', (e) => targets.push(e.target.tagName), { once: true, capture: true })
      return targets
    })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    assert.deepEqual(await clicks.jsonValue(), [], 'Отпускание кнопки вызвало дополнительный клик')
    await clicks.dispose()
  } finally {
    await cdp.detach()
  }
}

export async function touch(browser, url, pack) {
  const host = await browser.newPage()
  const phone = await browser.newPage({
    viewport: { width: 375, height: 667 },
    isMobile: true,
    hasTouch: true,
    deviceScaleFactor: 2,
  })
  for (const page of [host, phone]) page.setDefaultTimeout(7500)
  try {
    await host.goto(url)
    await host.getByLabel('Ваше имя').fill('Дима')
    await host.locator('input[type=file]').setInputFiles(pack)
    await host.getByText('Проверка касаний', { exact: true }).waitFor()
    await button(host, 'Создать комнату').click()
    await host.waitForURL(/\/\d{4}$/)
    await phone.goto(host.url())
    await phone.getByLabel('Ваше имя').fill('Нина')
    await button(phone, 'Войти в комнату').tap()
    await button(host, 'Начать игру').click()

    const buzzer = phone.locator('button.buzz')
    await button(phone, 'Кнопка за 100').tap()
    await button(host, 'Пропустить чтение').click()
    await buzz(phone, buzzer, '.options button:enabled')
    await phone.getByText('Меркурий').tap()
    await host.getByRole('status').getByText('1. Меркурий').waitFor()
    await button(host, 'Верно').click()
    await button(host, 'Дальше').click()

    await button(phone, 'Кнопка за 200').tap()
    await phone.waitForFunction(() => document.querySelector('.map img')?.naturalWidth === 1000)
    await button(host, 'Пропустить чтение').click()
    await buzz(phone, buzzer, '.map:enabled')
    await phone.locator('.map:enabled').waitFor()
    assert.equal(await phone.locator('.map .guess').count(), 0)
    await phone.locator('.map').tap()
    await button(phone, 'Отправить точку').tap()
    await host.getByRole('status').getByText('Отметка на изображении').waitFor()
    await button(host, 'Верно').click()
    await button(host, 'Дальше').click()

    await button(phone, 'Кнопка за 300').tap()
    const launch = button(phone, 'Запустить задание')
    await launch.waitFor()
    const frame = phone.locator('.activity iframe')
    assert.equal(await frame.count(), 0, 'Задание загружено до запуска')
    await launch.tap()
    await frame.contentFrame().getByText('2 + 2 = ?', { exact: true }).waitFor()
    assert.equal(await frame.getAttribute('sandbox'), 'allow-scripts')
    const zoom = button(phone, 'Увеличить задание')
    const fit = button(phone, 'Показать задание целиком')
    const initial = await frame.boundingBox()
    await zoom.tap()
    await fit.waitFor()
    assert.ok((await frame.boundingBox()).width > initial.width, 'Задание не увеличилось')
    await fit.tap()
    await zoom.waitFor()
    assert.ok(Math.abs((await frame.boundingBox()).width - initial.width) < 1, 'Масштаб не восстановился')
    await buzz(phone, button(phone.locator('.activity-bar'), 'Ответить'))
    await phone.locator('.activity').waitFor({ state: 'hidden' })
    await phone.getByLabel('Ваш ответ').fill('4')
    await button(phone, 'Отправить ответ').tap()
    await host.getByRole('status').getByText('4', { exact: true }).waitFor()
    for (const key of ['Space', 'Enter']) {
      await button(host, 'Сбросить нажатие').click()
      await buzzer.press(key)
      await phone.getByLabel('Ваш ответ').waitFor()
    }
    console.log('Кнопка проверена с вариантами ответа, картой, интерактивом и клавиатурой')
  } finally {
    await Promise.all([host.close(), phone.close()])
  }
}
