import assert from 'node:assert/strict'

const button = (page, name) => page.getByRole('button', { name, exact: true })

async function center(locator, id) {
  const box = await locator.boundingBox()
  return { id, x: Math.floor(box.x + box.width / 2), y: Math.floor(box.y + box.height / 2) }
}

// Hold the finger down through the server's reply. A normal Playwright tap
// often finishes before the controls under the buzzer become active.
async function buzz(phone, trigger, underneath, held) {
  await trigger.waitFor()
  if (process.env.WEBKIT) {
    // Playwright's WebKit only supports a complete tap.
    await trigger.tap()
    return
  }
  const cdp = await phone.context().newCDPSession(phone)
  const point = await center(trigger, 2)
  try {
    const points = []
    if (held) {
      points.push(await center(held, 1))
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: points })
    }
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [...points, point] })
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

    const buzzer = phone.locator('.buzz-control')
    await button(phone, 'Кнопка за 100').tap()
    await button(host, 'Пропустить чтение').click()
    await phone.locator('.buzz-frame').waitFor()
    await buzz(phone, buzzer, '.options button:enabled')
    await phone.getByText('Меркурий').tap()
    await host.getByRole('status').getByText('1. Меркурий').waitFor()
    await button(host, 'Верно').click()
    await button(host, 'Дальше').click()

    await button(phone, 'Кнопка за 200').tap()
    await phone.waitForFunction(() => document.querySelector('.map img')?.naturalWidth === 1000)
    await button(host, 'Пропустить чтение').click()
    await phone.locator('.buzz-frame').waitFor()
    // On the borderless stage this height puts the map directly under
    // the held buzzer. Releasing it must not select a point.
    await phone.setViewportSize({ width: 375, height: 565 })
    await buzz(phone, buzzer, '.map:enabled')
    await phone.setViewportSize({ width: 375, height: 667 })
    await phone.locator('.map:enabled').waitFor()
    assert.equal(await phone.locator('.map .guess').count(), 0)
    await phone.locator('.map').tap()
    await button(host, 'Пауза').click()
    await phone.locator('.pause').waitFor()
    await button(host.locator('.pause'), 'Продолжить').click()
    await phone.locator('.map:enabled').waitFor()
    assert.equal(await phone.locator('.map .guess').count(), 1, 'Пауза стёрла отметку')
    await button(phone, 'Отправить точку').tap()
    await host.getByRole('status').getByText('Отметка на изображении').waitFor()
    await button(host, 'Сбросить нажатие').click()
    await buzzer.tap()
    await phone.locator('.map:enabled').waitFor()
    assert.equal(await phone.locator('.map .guess').count(), 0, 'Осталась отметка предыдущей попытки')
    assert.ok(await button(phone, 'Отправить точку').isDisabled())
    await phone.locator('.map').tap()
    await button(phone, 'Отправить точку').tap()
    await host.getByRole('status').getByText('Отметка на изображении').waitFor()
    await button(host, 'Верно').click()
    const target = phone.locator('.revealed .map .target')
    await target.waitFor()
    const circle = await target.boundingBox()
    const map = await phone.locator('.revealed .map').boundingBox()
    assert.ok(Math.abs(circle.height - map.height * 0.04) < 0.1, 'Неверный диаметр области ответа')
    assert.ok(Math.abs(circle.width - circle.height) < 0.1, 'Верная область растянута')
    await button(host, 'Дальше').click()

    await button(phone, 'Кнопка за 300').tap()
    const launch = button(phone, 'Запустить задание')
    await launch.waitFor()
    const frame = phone.locator('.activity iframe')
    assert.equal(await frame.count(), 0, 'Задание загружено до запуска')
    await launch.tap()
    await frame.contentFrame().getByText('2 + 2 = ?', { exact: true }).waitFor()
    assert.equal(await frame.getAttribute('sandbox'), 'allow-scripts')
    assert.equal(await phone.locator('.time').count(), 0, 'У игрока в задании виден таймер')
    await phone.locator('.activity .buzz-frame').waitFor()
    assert.equal(await phone.locator('.activity-bar .time').count(), 0)
    const activityBuzzer = button(phone.locator('.activity-bar'), 'Ответить')
    assert.equal(
      await activityBuzzer.evaluate((el) => getComputedStyle(el).backgroundColor),
      await buzzer.evaluate((el) => getComputedStyle(el).backgroundColor),
    )
    const left = button(phone, 'ArrowLeft')
    const log = frame.contentFrame().locator('output')
    await left.tap()
    await button(phone, 'KeyQ').tap()
    await button(phone, 'KeyE').tap()
    await log.getByText('KeyE:keyup').waitFor()
    assert.equal(
      (await log.textContent()).trim(),
      'ArrowLeft:keydown ArrowLeft:keyup KeyQ:keydown KeyQ:keyup KeyE:keydown KeyE:keyup',
    )

    await button(host, 'Запустить задание').click()
    await host.locator('.activity iframe').waitFor()
    await host.locator('.activity-bar .time').waitFor()
    await host.locator('.activity .buzz-frame').waitFor()
    await button(host, 'KeyE').focus()
    for (const key of ['Tab', 'Tab', 'Shift+Tab']) {
      await host.keyboard.press(key)
      assert.ok(
        await host.evaluate(
          () => document.activeElement === document.body || !!document.activeElement.closest('.activity'),
        ),
        'Фокус перешёл на закрытые заданием кнопки ведущего',
      )
    }
    await button(host, 'Свернуть задание').click()

    const zoom = button(phone, 'Увеличить задание')
    const fit = button(phone, 'Показать задание целиком')
    const initial = await frame.boundingBox()
    await zoom.tap()
    await fit.waitFor()
    assert.ok((await frame.boundingBox()).width > initial.width, 'Задание не увеличилось')
    await phone.keyboard.press('ArrowLeft')
    await log.getByText('KeyE:keyup ArrowLeft:keydown ArrowLeft:keyup').waitFor()
    await fit.tap()
    await zoom.waitFor()
    assert.ok(Math.abs((await frame.boundingBox()).width - initial.width) < 1, 'Масштаб не восстановился')

    await button(host, 'Пауза').click()
    await phone.locator('.activity').waitFor({ state: 'hidden' })
    await button(host.locator('.pause'), 'Продолжить').click()
    await phone.waitForFunction(() => document.activeElement?.matches('.activity iframe'))
    await phone.keyboard.press('KeyQ')
    await log.getByText('KeyE:keyup ArrowLeft:keydown ArrowLeft:keyup KeyQ:keydown KeyQ:keyup').waitFor()

    await buzz(phone, activityBuzzer)
    await phone.locator('.activity').waitFor({ state: 'hidden' })
    if (!process.env.WEBKIT) {
      await button(host, 'Сбросить нажатие').click()
      await buzzer.waitFor()
      await button(phone, 'Развернуть задание').tap()
      await buzz(phone, activityBuzzer, undefined, left)
      await phone.locator('.activity').waitFor({ state: 'hidden' })
    }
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
