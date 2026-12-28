import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { existsSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { chromium, webkit } from 'playwright-core'

function address(server) {
  return new Promise((resolve, reject) => {
    const timeout = setTimeout(() => reject(Error('Сервер не сообщил адрес')), 10_000)
    let output = ''
    server.stdout.on('data', (chunk) => {
      output += chunk
      const match = output.match(/http:\/\/localhost:(\d+)/)
      if (match) {
        clearTimeout(timeout)
        resolve(match[0])
      }
    })
    server.once('error', reject)
    server.once('exit', (code) => {
      clearTimeout(timeout)
      reject(Error('Сервер остановился с кодом ' + code))
    })
  })
}

export async function launch(run) {
  assert.ok(existsSync('web/dist/index.html'), 'Сначала выполните npm run build')
  const work = mkdtempSync(join(tmpdir(), 'knopka-test-'))

  const binary =
    process.env.KNOPKA_BINARY || join(work, process.platform === 'win32' ? 'knopka.exe' : 'knopka')
  let server, browser
  try {
    if (!process.env.KNOPKA_BINARY) execFileSync('go', ['build', '-o', binary, '.'], { stdio: 'inherit' })
    server = spawn(binary, ['-port', '0', '-open=false', '-local'], { stdio: ['ignore', 'pipe', 'inherit'] })
    const url = await address(server)
    const options = process.env.CHROME_PATH
      ? { executablePath: process.env.CHROME_PATH }
      : { channel: 'chrome' }
    browser = process.env.WEBKIT
      ? await webkit.launch({ headless: true })
      : await chromium.launch({ ...options, headless: true })
    await run(browser, url, work)
  } finally {
    await browser?.close()
    if (server && server.exitCode === null && server.signalCode === null) {
      const stopped = once(server, 'exit')
      server.kill()
      await stopped
    }
    rmSync(work, { recursive: true, force: true })
  }
}
