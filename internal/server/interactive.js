// Runs only in the opaque-origin, user-activated frame. The parent never
// accepts answers, points, navigation requests or executable code from it.
;(() => {
  const post = (event, data = {}) => parent.postMessage({ channel: 'knopka-frame', event, ...data }, '*')
  const decode = (value) => new TextDecoder().decode(Uint8Array.from(atob(value), (c) => c.charCodeAt(0)))
  let muted = true
  const outputs = new Map()
  const updateAudio = () => {
    for (const el of document.querySelectorAll('audio,video')) el.muted = muted
    for (const [context, output] of outputs) {
      if (context.state === 'closed') outputs.delete(context)
      else output.gain.value = muted ? 0 : 1
    }
  }
  if (window.AudioContext) {
    const Native = window.AudioContext
    window.AudioContext = class extends Native {
      constructor(...args) {
        super(...args)
        // Some activities use currentTime as their clock. Muting must
        // leave that clock running even when there is no audible output.
        const output = this.createGain()
        output.gain.value = muted ? 0 : 1
        output.connect(super.destination)
        outputs.set(this, output)
      }
      get destination() {
        return outputs.get(this) || super.destination
      }
    }
  }
  const NativeAudio = window.Audio
  const audio = new Set()
  window.Audio = class extends NativeAudio {
    constructor(...args) {
      super(...args)
      this.muted = muted
      audio.add(this)
    }
  }
  document.addEventListener(
    'play',
    (e) => {
      if (muted && e.target instanceof HTMLMediaElement) e.target.muted = true
    },
    true,
  )
  addEventListener('message', (e) => {
    if (e.source !== parent || e.data?.channel !== 'knopka-control') return
    const { event, code, key } = e.data
    if (event === 'sound') {
      muted = !e.data.sound
      updateAudio()
      for (const el of audio) el.muted = muted
    }
    if (event === 'keydown' || event === 'keyup') {
      const target = document.activeElement || document.body
      target.dispatchEvent(new KeyboardEvent(event, { code, key, bubbles: true, cancelable: true }))
    }
  })
  addEventListener('error', (e) => {
    if (e instanceof ErrorEvent) post('error')
  })
  addEventListener('unhandledrejection', () => post('error'))
  addEventListener('DOMContentLoaded', () => {
    const template = document.querySelector('template#siq-content[data-si]')
    if (template) {
      const parts = template.dataset.si.split('|')
      for (const value of parts) {
        if (value.startsWith('m:')) document.body.innerHTML = decode(value.slice(2))
        if (value.startsWith('b:')) {
          const script = document.createElement('script')
          script.textContent = decode(value.slice(2))
          document.body.appendChild(script)
        }
      }
    }
    // Some authors listen only to keyboard and mouse events. Report just
    // the necessary controls for a touch alternative, never arbitrary keys.
    const source = Array.from(document.scripts)
      .slice(1)
      .map((s) => s.textContent)
      .join('\n')
    let keys = []
    if (source.includes('keydown') && !/touchstart|pointerdown/.test(source)) {
      const codes = [
        'ArrowLeft',
        'ArrowUp',
        'ArrowDown',
        'ArrowRight',
        'Space',
        'KeyJ',
        'KeyK',
        'KeyL',
        'KeyQ',
        'KeyE',
      ]
      keys = codes.filter((code) => source.includes(code))
      if (!keys.length && /['"]q['"]/i.test(source) && /['"]e['"]/i.test(source)) keys = ['KeyQ', 'KeyE']
    }
    if (source.includes('pointermove')) {
      const surfaces = document.querySelectorAll('canvas,[draggable=true]')
      for (const el of surfaces) el.style.touchAction = 'none'
      if (!surfaces.length) document.documentElement.style.touchAction = 'none'
    }
    if (source.includes('mousemove') && !/touchmove|pointermove/.test(source)) {
      const move = (e) => {
        const t = e.touches[0]
        if (t && e.target instanceof HTMLCanvasElement) {
          e.target.dispatchEvent(
            new MouseEvent('mousemove', { clientX: t.clientX, clientY: t.clientY, bubbles: true }),
          )
        }
      }
      document.addEventListener('touchstart', move, true)
      document.addEventListener('touchmove', move, true)
      for (const el of document.querySelectorAll('canvas')) el.style.touchAction = 'none'
    }
    // Keep each real start control in the frame. Only a direct tap on it
    // grants the user activation needed by a sandboxed audio context.
    const starter = Array.from(document.querySelectorAll('button,[role="button"],input[type="button"]')).find(
      (el) => /^(?:(?:start|play)[-_]?(?:btn|button)?|(?:btn|button)[-_]?(?:start|play))$/i.test(el.id),
    )
    const measure = () => {
      let width = document.documentElement.scrollWidth
      // Forms often exceed one screen by design. Leave native scrolling
      // available instead of scaling a whole long form into a short phone.
      const form = Array.from(document.querySelectorAll('select,textarea')).some((el) => el.offsetHeight)
      let height = form ? innerHeight : document.documentElement.scrollHeight
      // Some full-screen layouts use overflow:hidden. Their scrollHeight
      // misses clipped controls, especially in landscape. A centred panel
      // needs the missing space on both sides.
      for (const el of document.querySelectorAll('button,select,input,[role="button"],canvas,svg')) {
        const r = el.getBoundingClientRect()
        if (!r.width || !r.height || getComputedStyle(el).visibility === 'hidden') continue
        const dx = Math.max(-r.left, r.right - innerWidth)
        const dy = Math.max(-r.top, r.bottom - innerHeight)
        if (dx > 2) width = Math.max(width, innerWidth + 2 * dx + 8)
        if (!form && dy > 2) height = Math.max(height, innerHeight + 2 * dy + 8)
      }
      post('layout', { width: Math.ceil(width), height: Math.ceil(height) })
    }
    if (starter) {
      const fontSize = parseFloat(getComputedStyle(starter).fontSize)
      addEventListener('message', (e) => {
        if (e.source !== parent || e.data?.channel !== 'knopka-control' || e.data.event !== 'scale') return
        const rect = starter.getBoundingClientRect()
        if (!rect.height || !Number.isFinite(e.data.scale)) return
        const scale = Math.max(0.2, (e.data.scale * rect.height) / starter.offsetHeight)
        starter.style.minHeight = Math.ceil(44 / scale) + 'px'
        starter.style.minWidth = Math.ceil(110 / scale) + 'px'
        starter.style.fontSize = Math.max(fontSize, Math.ceil(15 / scale)) + 'px'
        requestAnimationFrame(measure)
      })
    }
    if (document.querySelector('select')) {
      const style = document.createElement('style')
      style.textContent = 'select { min-height: 44px; font-size: 16px }'
      document.head.appendChild(style)
    }
    post('ready', { keys })
    // A loader that never produced a visible screen should give the
    // participant a way to retry instead of leaving a blank rectangle.
    setTimeout(() => {
      if (!innerWidth || !innerHeight || document.body.innerText.trim()) return
      const surfaces = document.querySelectorAll(
        'canvas,svg,img,video,audio,button,select,input,[role="button"]',
      )
      if (!Array.from(surfaces).some((el) => el.getClientRects().length)) post('error')
    }, 5000)
    requestAnimationFrame(measure)
    // The start screen can be shorter than the form that replaces it.
    document.addEventListener('click', () => requestAnimationFrame(measure), { once: true, capture: true })
    addEventListener('resize', measure)
    document.fonts?.ready.then(measure)
  })
})()
