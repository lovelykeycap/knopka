import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { recordingElement, unload, watchRecording } from './playback'
import { AudioLines, Expand, ExternalLink, Play, RotateCw, Volume2, VolumeX } from 'lucide-react'
import { ReadingText } from './Reading'
import { Interactive } from './Interactive'
import { TargetImage } from './Answer'
import type { Item, RoomProps } from './types'
import { Modal } from './ui'

interface ContentProps {
  items?: Item[]
  mapImage?: Item
  mapAccess?: [string | undefined, (url: string) => void]
  manual?: boolean
  code: string
  paused: boolean
  sound: boolean
  room?: RoomProps
}
export function Content({ items, ...props }: ContentProps) {
  return items?.map((item, i) => <Media key={i + ':' + item.url} item={item} index={i} {...props} />)
}

// Server time spent on this screen, excluding pauses and spoken answers.
function mediaTime({ state, offset }: RoomProps) {
  const { question, deadline, remaining, duration } = state
  const base = question?.mediaElapsed || 0
  if (state.phase === 'answer' && question?.type === 'simple') return base
  const left = deadline ? deadline - Date.now() - offset : remaining
  return base + Math.max(0, duration - Math.max(0, left))
}

function Recording({
  src,
  item,
  sound,
  paused,
  manual = false,
  room,
  onError,
  compatible,
  tryCompatible,
}: Omit<ContentProps, 'items' | 'code'> & {
  src: string
  item: Item
  onError: () => void
  compatible: boolean
  tryCompatible?: () => void
}) {
  const slot = useRef<HTMLDivElement>(null)
  const media = useRef<HTMLMediaElement | null>(null)
  const [ready, setReady] = useState(false)
  const [expired, setExpired] = useState(false)
  const [playing, setPlaying] = useState(false)
  const [blocked, setBlocked] = useState(false)
  const [fallback, setFallback] = useState(false)
  const kind = item.type === 'audio' ? 'audio' : 'video'
  const track = item.url!
  const clock = !manual && room?.state.settings.autoOpen ? room : undefined
  const start = item.duration ? 0 : clock?.state.question?.mediaStarts?.[track]
  const report = clock?.connected && clock.state.actions?.includes('playback') ? clock.send : undefined
  const stopped = paused || expired
  // Buffer on phones while waiting for the host's first frame. If the
  // host cannot decode the file, let the other devices play it anyway.
  const waiting =
    !fallback &&
    !!clock?.state.deadline &&
    start === undefined &&
    clock.state.players.some((p) => p.role === 'host' && p.online && p.id !== clock.state.me)

  useEffect(() => {
    if (!waiting || stopped) return
    const id = window.setTimeout(() => setFallback(true), 2000)
    return () => clearTimeout(id)
  }, [waiting, stopped])

  useLayoutEffect(() => {
    const player = recordingElement(kind, manual)
    media.current = player
    slot.current!.append(player)
    if (player instanceof HTMLVideoElement) {
      player.onloadedmetadata = () => {
        if (player.videoHeight)
          slot.current?.style.setProperty('--ratio', String(player.videoWidth / player.videoHeight))
      }
    }
    const stopWatching = watchRecording(player, src, () => setReady(true), onError, tryCompatible)
    player.onplaying = () => setPlaying(true)
    player.onpause = () => setPlaying(false)
    player.muted = !sound
    player.src = src
    return () => {
      media.current = null
      stopWatching()
      player.onloadedmetadata = player.onplaying = player.onpause = null
      unload(player)
      player.remove()
    }
  }, [kind, manual, src])

  // Report only when playback is possible. Metadata alone may arrive long
  // before the first frame. A lost report can be retried on the next turn.
  useEffect(() => {
    const player = media.current
    if (!player || !report || !ready || start !== undefined) return
    const amount = Math.ceil(player.duration)
    if (amount > 0 && amount <= 3600)
      report('playback', { track, amount, position: Math.floor(player.currentTime * 1000) })
  }, [report, ready, start, track])

  // An authored limit applies to this player even when a longer track
  // keeps the same screen open. Recalculate after every pause.
  useEffect(() => {
    if (!clock || !item.duration || paused) return
    const left = item.duration * 1000 - mediaTime(clock)
    const timer = window.setTimeout(() => setExpired(true), Math.max(0, left))
    return () => clearTimeout(timer)
  }, [clock?.state.deadline, clock?.state.phase, clock?.offset, item.duration, paused])

  function sync(player: HTMLMediaElement) {
    if (!ready || !clock || start === undefined || !Number.isFinite(player.duration)) return true
    const position = Math.max(0, mediaTime(clock) - start) / 1000
    if (Math.abs(player.currentTime - position) > 0.3)
      player.currentTime = Math.min(position, player.duration)
    if (position >= player.duration) player.pause()
    return position < player.duration
  }

  useEffect(() => {
    const player = media.current!
    player.muted = !sound
    if (stopped || waiting) {
      player.pause()
      return
    }
    if (manual) return

    let active = true
    async function play() {
      if (player.ended || !sync(player)) return
      try {
        await player.play()
        if (active) setBlocked(false)
      } catch (error) {
        if (!active || !(error instanceof DOMException) || error.name !== 'NotAllowedError') return
        // A reloaded tab may have no user gesture. Keep the picture moving
        // while waiting for permission to play sound.
        if (kind === 'video' && sound) {
          player.muted = true
          try {
            await player.play()
          } catch {
            if (!active) return
          }
        }
        if (active) setBlocked(true)
      }
    }
    void play()
    const resume = () => {
      if (!document.hidden && player.paused && !player.ended) void play()
    }
    document.addEventListener('visibilitychange', resume)
    return () => {
      active = false
      document.removeEventListener('visibilitychange', resume)
    }
  }, [stopped, waiting, ready, start, clock?.connected, clock?.state.deadline, manual, sound])

  function allowPlayback() {
    const player = media.current
    if (!player || stopped || waiting || (!manual && player.ended) || !sync(player)) return
    player.muted = !sound
    void player.play().then(
      () => setBlocked(false),
      () => setBlocked(true),
    )
  }

  useEffect(() => {
    if (!blocked || manual || stopped) return
    window.addEventListener('pointerup', allowPlayback)
    window.addEventListener('keydown', allowPlayback)
    return () => {
      window.removeEventListener('pointerup', allowPlayback)
      window.removeEventListener('keydown', allowPlayback)
    }
  })

  return (
    <div className={'recording ' + kind}>
      <div ref={slot} className={kind === 'video' ? 'visual track' : 'track'} />
      {compatible && !manual && !ready ? (
        <small role="status">{kind === 'audio' ? 'Готовим аудио…' : 'Готовим видео…'}</small>
      ) : kind === 'audio' && !manual ? (
        <div className="audio-status">
          {sound && !blocked ? <AudioLines /> : <VolumeX />}
          {!sound ? 'Звук выключен' : ready ? 'Аудиофрагмент' : 'Загрузка аудио…'}
        </div>
      ) : null}
      {manual && (
        <button className="secondary compact" disabled={stopped || playing} onClick={allowPlayback}>
          {playing ? <AudioLines /> : <Play />}
          {playing
            ? 'Идёт воспроизведение'
            : item.option
              ? 'Воспроизвести вариант'
              : 'Воспроизвести фрагмент'}
        </button>
      )}
      {blocked && !manual && !stopped && (
        <button className="secondary compact" onClick={allowPlayback}>
          <Volume2 />
          {sound ? 'Разрешить звук' : 'Разрешить воспроизведение'}
        </button>
      )}
    </div>
  )
}

function Media({
  mapImage,
  mapAccess,
  manual,
  code,
  item,
  index,
  sound,
  paused,
  room,
}: Omit<ContentProps, 'items'> & { item: Item; index: number }) {
  const [compatible, convert] = useState(false)
  const [failed, fail] = useState(false)
  const [allowed, allow] = useState(false)
  const [expanded, expand] = useState(false)
  const external = /^https?:\/\//i.test(item.url || '')
  const local = '/api/rooms/' + code + '/media/' + encodeURIComponent(item.url || '')
  // Keep the source stable if a phone joins or leaves in mid-fragment.
  const [basicVideo] = useState(() => item.type === 'video' && !!room?.state.basicVideo)
  const fallback = local + '?compat=' + item.type
  const src = external ? item.url! : compatible ? fallback : basicVideo ? local + '?compat=auto' : local
  if (
    item.placement === 'replic' &&
    item.text &&
    item.text === room?.state.question?.context &&
    room.state.phase !== 'reveal'
  )
    return null
  if (item.type === 'text' || !item.url)
    return (
      <p className={item.placement === 'replic' ? 'note' : 'prompt'}>
        {item.placement === 'replic' && <b>Для ведущего · </b>}
        {room && room.state.phase === 'read' && item.placement !== 'replic' ? (
          <ReadingText text={item.text || ''} index={index} state={room.state} offset={room.offset} />
        ) : (
          item.text
        )}
      </p>
    )
  if (failed)
    return (
      <div className="media-error" role="status">
        Не удалось загрузить файл.
        <button className="secondary compact" onClick={() => fail(false)}>
          <RotateCw />
          Повторить
        </button>
      </div>
    )
  const isMap = item === mapImage && !!room
  if (external && !allowed && !(isMap && mapAccess?.[0] === item.url)) {
    let domain: string
    try {
      domain = new URL(item.url).host
    } catch {
      return <p>Некорректная ссылка в паке</p>
    }
    return (
      <button
        className="secondary"
        onClick={() => {
          allow(true)
          if (isMap && item.url) mapAccess?.[1](item.url)
        }}
      >
        <ExternalLink />
        Загрузить с {domain}
      </button>
    )
  }
  switch (item.type) {
    case 'audio':
    case 'video':
      return (
        <Recording
          key={src}
          src={src}
          item={item}
          sound={sound}
          room={room}
          manual={manual || item.option}
          paused={item.option && room ? room.state.paused : paused}
          compatible={compatible || basicVideo}
          tryCompatible={!external && !compatible ? () => convert(true) : undefined}
          onError={() => fail(true)}
        />
      )
    case 'html':
      if (item.interactive) return <Interactive src={local} sound={sound} room={room} />
      return <iframe src={src} sandbox="" title="Материалы пака" referrerPolicy="no-referrer" />
    default:
      if (isMap && src) return <TargetImage room={room} src={src} />
      return (
        <>
          <div className="visual">
            <button className="picture" onClick={() => expand(true)} aria-label="Увеличить изображение">
              <img
                src={src}
                alt="Иллюстрация к вопросу"
                onError={() => fail(true)}
                onLoad={({ currentTarget: img }) => {
                  if (img.naturalHeight)
                    img.parentElement?.style.setProperty(
                      '--ratio',
                      String(img.naturalWidth / img.naturalHeight),
                    )
                }}
              />
              <Expand />
            </button>
          </div>
          {expanded && (
            <Modal title="Изображение" close={() => expand(false)}>
              <img className="expanded" src={src} alt="Иллюстрация к вопросу" />
            </Modal>
          )}
        </>
      )
  }
}
