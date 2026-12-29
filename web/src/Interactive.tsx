import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Gamepad2, Minimize2, RotateCw, ZoomIn, ZoomOut, Zap, Volume2, VolumeX } from 'lucide-react'
import { type RoomProps, identify } from './types'
import { Clock } from './Clock'
import { BuzzFrame } from './Reading'
import { preventBuzzClick } from './buzzer'
import './interactive.css'

const keys: Record<string, string> = {
  ArrowLeft: '←',
  ArrowRight: '→',
  ArrowUp: '↑',
  ArrowDown: '↓',
  Space: 'Пробел',
  KeyJ: 'J',
  KeyK: 'K',
  KeyL: 'L',
  KeyQ: 'Q',
  KeyE: 'E',
}

const empty = { width: 0, height: 0 }

function optedIn(key: string) {
  try {
    return !!key && sessionStorage.getItem(key) === 'on'
  } catch {
    return false
  }
}

export function Interactive({ src, sound, room }: { src: string; sound: boolean; room?: RoomProps }) {
  const state = room?.state
  const id = state?.package.sessionId
  const permission = room && id ? 'knopka:interactive:' + room.code + ':' + id : ''
  const [automatic, setAutomatic] = useState(() => optedIn(permission))
  const [loaded, start] = useState(automatic && state?.phase !== 'judge' && state?.phase !== 'answer')
  const [large, expand] = useState(loaded)
  const [zoom, setZoom] = useState(false)
  const [generation, reset] = useState(0)
  const [buttons, setButtons] = useState<string[]>([])
  const [error, setError] = useState(false)
  const [ready, setReady] = useState(false)
  const [volume, setVolume] = useState(sound)
  const [viewport, setViewport] = useState(empty)
  const [minimum, requireSize] = useState(empty)
  const dialog = useRef<HTMLDialogElement>(null)
  const iframe = useRef<HTMLIFrameElement>(null)
  const slot = useRef<HTMLDivElement>(null)
  const returnOnRelease = useRef(false)
  const role = state && identify(state)
  const can = (action: string) => !!role?.can(action)
  const answering = state?.phase === 'answer' || state?.phase === 'judge' ? role?.active : undefined
  const judging = can('correct') && !can('submit')
  const buzzAction = role?.buzzAction
  const reply = can('submit')
  const manual = state?.phase === 'read' && !state.deadline && (can('open') || can('next'))
  const open = large && !state?.paused
  const enabled = volume && open
  const width = Math.max(1, minimum.width, viewport.width)
  const height = Math.max(1, minimum.height, viewport.height)
  const fit = Math.min(viewport.width / width, viewport.height / height, 1)
  const scale = zoom ? Math.max(1, fit * 1.6) : fit
  const send = (data: Record<string, unknown>) =>
    iframe.current?.contentWindow?.postMessage({ channel: 'knopka-control', ...data }, '*')
  // Keep the frame mounted when minimised, but only allow Tab to reach
  // controls inside the activity while it covers the quiz.
  useLayoutEffect(() => {
    const node = dialog.current
    if (!node || !open) return
    node.showModal()
    return () => node.close()
  }, [open])
  useEffect(() => setVolume(sound), [sound])
  useEffect(() => {
    function message(e: MessageEvent) {
      if (
        !iframe.current ||
        e.source !== iframe.current.contentWindow ||
        e.origin !== 'null' ||
        e.data?.channel !== 'knopka-frame'
      )
        return
      const { event, width, height, keys: codes } = e.data
      if (event === 'ready') {
        setReady(true)
        if (Array.isArray(codes)) setButtons(Object.keys(keys).filter((k) => codes.includes(k)))
      }
      if (event === 'error') setError(true)
      if (event === 'layout' && Number.isFinite(width) && Number.isFinite(height)) {
        // Grow only for actual overflow, not for normal resize feedback.
        const node = iframe.current
        if (!node.clientWidth || !node.clientHeight) return
        const extraWidth = width > node.clientWidth + 4 ? Math.min(width, 2400) : 0
        const extraHeight = height > node.clientHeight + 4 ? Math.min(height, 1500) : 0
        if (extraWidth || extraHeight)
          requireSize((old) => ({
            width: Math.max(extraWidth, old.width),
            height: Math.max(extraHeight, old.height),
          }))
      }
    }
    window.addEventListener('message', message)
    return () => window.removeEventListener('message', message)
  }, [])
  useEffect(() => {
    if (!loaded || !open || ready) return
    const timeout = window.setTimeout(() => setError(true), 10000)
    return () => clearTimeout(timeout)
  }, [loaded, ready, generation, open])
  useEffect(() => {
    if (!slot.current || !open) return
    const observer = new ResizeObserver(([e]) => {
      const { width, height } = e.contentRect
      if (width && height) setViewport({ width: Math.floor(width), height: Math.floor(height) })
    })
    observer.observe(slot.current)
    return () => observer.disconnect()
  }, [open])
  useEffect(() => requireSize(empty), [viewport.width])
  useEffect(() => {
    if (ready && open) send({ event: 'scale', scale })
    const area = slot.current
    if (!area || !open) return
    area.scrollLeft = (area.scrollWidth - area.clientWidth) / 2
    area.scrollTop = (area.scrollHeight - area.clientHeight) / 2
  }, [ready, open, scale, width, height])
  useEffect(() => {
    if (ready) send({ event: 'sound', sound: enabled })
  }, [ready, enabled])
  useEffect(() => {
    if (open && ready) iframe.current?.focus({ preventScroll: true })
  }, [ready, open, volume, zoom])
  useEffect(() => {
    if (!judging) return
    expand(false)
    const frame = requestAnimationFrame(() =>
      document.querySelector('.controls .success')?.scrollIntoView({ block: 'center' }),
    )
    return () => cancelAnimationFrame(frame)
  }, [judging, answering?.id])

  function remember(value: boolean) {
    if (!permission) return
    try {
      if (value) sessionStorage.setItem(permission, 'on')
      else sessionStorage.removeItem(permission)
      setAutomatic(value)
    } catch {
      setAutomatic(false)
    }
  }

  function run() {
    if (automatic) remember(true)
    expand(true)
    start(true)
  }
  function returnToQuestion() {
    expand(false)
    window.requestAnimationFrame(() => document.querySelector<HTMLInputElement>('.reply input')?.focus())
  }
  function pressAnswer() {
    // A held early tap must not close the activity when the frame appears.
    returnOnRelease.current = buzzAction === 'buzz' || reply
    if (buzzAction) room?.send(buzzAction)
  }
  function releaseAnswer() {
    if (returnOnRelease.current) returnToQuestion()
    returnOnRelease.current = false
  }
  function restart() {
    setReady(false)
    setError(false)
    setZoom(false)
    requireSize(empty)
    setButtons([])
    reset((i) => i + 1)
  }
  function key(event: string, code: string) {
    send({
      event,
      code,
      key: code === 'Space' ? ' ' : code.startsWith('Key') ? keys[code].toLowerCase() : code,
    })
  }
  return (
    <>
      <div className="activity-intro">
        <b>Интерактивное задание</b>
        <p>
          {loaded
            ? 'Сообщите результат ведущему.'
            : 'Запускайте только задания от авторов, которым доверяете.'}
        </p>
        <button className="secondary play-activity" onClick={run}>
          <Gamepad2 size={24} />
          {loaded ? 'Развернуть задание' : 'Запустить задание'}
        </button>
        {permission && (
          <label className="activity-auto">
            <input
              type="checkbox"
              checked={automatic}
              onChange={(e) => {
                if (e.target.checked && !loaded) setAutomatic(true)
                else remember(e.target.checked)
              }}
            />
            Запускать задания этого пака автоматически
          </label>
        )}
      </div>
      {loaded && (
        <dialog
          ref={dialog}
          className="activity"
          hidden={!open}
          aria-label="Интерактивное задание"
          onCancel={() => expand(false)}
        >
          {open && room && state?.phase === 'buzz' && <BuzzFrame state={state} offset={room.offset} />}
          {role?.showBuzzer && !!role.me.falseStartUntil && (
            <span className="toast" role="status">
              Фальстарт
            </span>
          )}
          <div className="activity-bar">
            <button
              className="icon"
              aria-label="Свернуть задание"
              title="Свернуть задание"
              onClick={() => expand(false)}
            >
              <Minimize2 />
            </button>
            {room && <Clock state={room.state} offset={room.offset} />}
            <span className="grow activity-status" role="status">
              {!ready && !error ? 'Загрузка…' : answering ? 'Отвечает ' + answering.name : ''}
            </span>
            <button
              className="icon"
              aria-label={zoom ? 'Показать задание целиком' : 'Увеличить задание'}
              title={zoom ? 'Показать задание целиком' : 'Увеличить задание'}
              onClick={() => setZoom(!zoom)}
            >
              {zoom ? <ZoomOut /> : <ZoomIn />}
            </button>
            <button
              className="icon"
              aria-label="Звук задания"
              title="Звук задания"
              aria-pressed={volume}
              onClick={() => setVolume(!volume)}
            >
              {volume ? <Volume2 /> : <VolumeX />}
            </button>
            <button
              className="icon"
              aria-label="Перезапустить задание"
              title="Перезапустить задание"
              onClick={restart}
            >
              <RotateCw />
            </button>
            {room && manual ? (
              <button
                className="primary compact"
                disabled={!room.connected}
                onClick={() => room.send(can('open') ? 'open' : 'next')}
              >
                {can('open') ? 'Разрешить ответы' : 'Дальше'}
              </button>
            ) : (
              room &&
              (role?.showBuzzer || reply) && (
                <button
                  className="activity-buzz compact"
                  ref={preventBuzzClick}
                  disabled={!room.connected || (!buzzAction && !reply)}
                  onPointerDown={(e) => {
                    // A player can hold a direction with the first finger.
                    if (e.button !== 0 || (!e.isPrimary && e.pointerType !== 'touch')) return
                    pressAnswer()
                  }}
                  onTouchEnd={releaseAnswer}
                  onKeyDown={(e) => {
                    if (e.key !== 'Enter' && e.code !== 'Space') return
                    e.preventDefault()
                    if (e.repeat) return
                    pressAnswer()
                    releaseAnswer()
                  }}
                  onClick={(e) => {
                    if (e.detail === 0) pressAnswer()
                    releaseAnswer()
                  }}
                >
                  <Zap size={18} />
                  Ответить
                </button>
              )
            )}
          </div>
          {error && (
            <div className="activity-error" role="alert">
              Ошибка внутри задания. Попробуйте перезапустить его или открыть на другом устройстве.
            </div>
          )}
          <div ref={slot} className="frame-slot">
            {viewport.width > 0 && (
              <div
                className="activity-plane"
                style={{
                  width: Math.max(viewport.width, Math.round(width * scale)),
                  height: Math.max(viewport.height, Math.round(height * scale)),
                }}
              >
                <iframe
                  ref={iframe}
                  key={generation}
                  title="Интерактив из пака"
                  sandbox="allow-scripts"
                  referrerPolicy="no-referrer"
                  style={{ width, height, transform: 'translate(-50%, -50%) scale(' + scale + ')' }}
                  src={src + '?interactive=1'}
                  onError={() => setError(true)}
                />
              </div>
            )}
          </div>
          {buttons.length > 0 && (
            <div className="keypad">
              {buttons.map((code) => (
                <button
                  key={code}
                  aria-label={code}
                  onContextMenu={(e) => e.preventDefault()}
                  onPointerDown={(e) => {
                    e.preventDefault()
                    e.currentTarget.setPointerCapture(e.pointerId)
                    key('keydown', code)
                  }}
                  onLostPointerCapture={() => key('keyup', code)}
                  onClick={(e) => {
                    if (e.detail !== 0) return
                    key('keydown', code)
                    key('keyup', code)
                  }}
                >
                  {keys[code]}
                </button>
              ))}
            </div>
          )}
        </dialog>
      )}
    </>
  )
}
