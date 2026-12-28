// SIQ_MEDIA=/absolute/path.siq go test -v -count=1 -run TestPackMediaAudit ./internal/server
// Set WEBKIT=1 for WebKit. SIQ_MEDIA_REPORT optionally writes a spoiler-free JSON report.
// CHECK_FFMPEG=1 retries unsupported formats. CHECK_FFMPEG=all verifies every conversion.
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { writeFileSync } from 'node:fs'
import { chromium, webkit } from 'playwright-core'

const base = new URL(process.argv[2])
assert.ok(['127.0.0.1', '[::1]'].includes(base.hostname))
let input = ''
for await (const chunk of process.stdin) input += chunk
const assets = JSON.parse(input)
const engine = process.env.WEBKIT ? webkit : chromium
const options =
  engine === webkit
    ? {}
    : process.env.CHROME_PATH
      ? { executablePath: process.env.CHROME_PATH }
      : { channel: 'chrome' }
const browser = await engine.launch({ ...options, headless: true })
const report = { engine: engine.name(), version: browser.version(), assets: [] }

async function httpCheck(url, kind) {
  const res = await fetch(url, { redirect: 'error' })
  assert.equal(res.status, 200)
  const type = res.headers.get('content-type')
  assert.ok(type?.startsWith(kind + '/'), 'unexpected MIME: ' + type)
  const body = Buffer.from(await res.arrayBuffer())
  assert.equal(Number(res.headers.get('content-length')), body.length)
  const n = Math.min(32, body.length)
  const part = await fetch(url, { redirect: 'error', headers: { Range: 'bytes=-' + n } })
  assert.equal(part.status, 206)
  assert.equal(
    part.headers.get('content-range'),
    'bytes ' + (body.length - n) + '-' + (body.length - 1) + '/' + body.length,
  )
  assert.equal(part.headers.get('content-type'), type)
  assert.ok(body.subarray(-n).equals(Buffer.from(await part.arrayBuffer())))
  return { type, size: body.length, sha256: createHash('sha256').update(body).digest('hex') }
}

async function decode({ url, kind }) {
  let element
  let stopped = false
  async function check() {
    if (kind === 'image') {
      element = new Image()
      element.src = url
      await element.decode()
      if (!element.naturalWidth || !element.naturalHeight) throw Error('empty image')
      return { width: element.naturalWidth, height: element.naturalHeight }
    }
    element = document.createElement(kind)
    element.muted = true
    element.defaultMuted = true
    element.volume = 0
    element.playsInline = true
    element.preload = 'auto'
    document.body.appendChild(element)
    element.src = url
    await element.play()
    const mid = element.duration * 0.65
    if (!Number.isFinite(mid) || mid <= 0) throw Error('invalid duration')
    element.currentTime = mid
    while (!stopped && (element.seeking || element.readyState < 2 || element.currentTime <= mid)) {
      if (element.error) throw Error('media error ' + element.error.code)
      await new Promise((resolve) => setTimeout(resolve, 25))
    }
    if (kind === 'video' && !element.videoWidth) throw Error('empty video')
    return {
      duration: element.duration,
      width: element.videoWidth,
      height: element.videoHeight,
      audioTracks: element.audioTracks?.length,
      audioBytes: element.webkitAudioDecodedByteCount,
    }
  }
  let timeout
  try {
    return await Promise.race([
      check(),
      new Promise((_, reject) => {
        timeout = setTimeout(() => reject(Error('decode timeout')), 8000)
      }),
    ])
  } catch (e) {
    return { error: e.message, code: element?.error?.code }
  } finally {
    stopped = true
    clearTimeout(timeout)
    element?.pause?.()
    element?.removeAttribute('src')
    element?.load?.()
    element?.remove()
  }
}

async function worker(page) {
  while (assets.length) {
    const { Kind: kind, ID: id, Position: position } = assets.shift()
    const url = base.href + encodeURIComponent(id)
    const result = { kind, position }
    report.assets.push(result)
    try {
      result.http = await httpCheck(url, kind)
      result.native = await page.evaluate(decode, { url, kind })
      if (
        kind !== 'image' &&
        (process.env.CHECK_FFMPEG === 'all' || (result.native.error && process.env.CHECK_FFMPEG))
      ) {
        const converted = url + '?compat=' + kind
        result.convertedHttp = await httpCheck(converted, kind)
        result.converted = await page.evaluate(decode, { url: converted, kind })
      }
    } catch (error) {
      result.error = error.message
    }
    if (result.error || result.native?.error || result.converted?.error)
      console.log(position, kind, result.error || result.native?.error, result.converted?.error)
  }
}
try {
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    isMobile: true,
    hasTouch: true,
    serviceWorkers: 'block',
  })
  await context.route(
    (url) => url.origin !== base.origin,
    (route) => route.abort(),
  )
  // Run conversions sequentially to limit CPU usage during the audit.
  const pages = [await context.newPage()]
  if (!process.env.CHECK_FFMPEG) pages.push(await context.newPage())
  await Promise.all(pages.map((page) => page.goto(base.origin)))
  await Promise.all(pages.map(worker))
  const ok = report.assets.filter((x) => !x.error && !x.native?.error).length
  const converted = report.assets.filter((x) => x.converted && !x.converted.error).length
  console.log(
    report.engine,
    report.version,
    'total',
    report.assets.length,
    'native',
    ok,
    'converted',
    converted,
  )
  assert.ok(report.assets.every((x) => !x.error && (!x.native.error || x.converted) && !x.converted?.error))
} finally {
  if (process.env.SIQ_MEDIA_REPORT)
    writeFileSync(process.env.SIQ_MEDIA_REPORT, JSON.stringify(report, null, 2))
  await browser.close()
}
