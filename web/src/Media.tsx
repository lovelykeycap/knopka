import { useEffect, useRef, useState } from 'react'
import { Expand, ExternalLink, RotateCw } from 'lucide-react'
import { ReadingText } from './Reading'
import { Interactive } from './Interactive'
import { TargetImage } from './Answer'
import type { Item, RoomProps } from './types'
import { Modal } from './ui'

interface ContentProps {
  items?: Item[]
  code: string
  paused: boolean
  sound: boolean
  room?: RoomProps
}
export function Content({ items, ...props }: ContentProps) {
  return items?.map((item, i) => <Media key={i + ':' + item.url} item={item} index={i} {...props} />)
}

function Media({
  code,
  item,
  index,
  sound,
  paused,
  room,
}: Omit<ContentProps, 'items'> & { item: Item; index: number }) {
  const [compatible, convert] = useState(false)
  const [converting, loading] = useState(false)
  const [error, setError] = useState('')
  const [failed, fail] = useState(false)
  const [allowed, allow] = useState(false)
  const [expanded, expand] = useState(false)
  const media = useRef<HTMLVideoElement & HTMLAudioElement>(null)
  const resume = useRef(false)
  const [seconds, setSeconds] = useState(0)
  // A buzz can invalidate an in-flight report. Resend on a new turn if
  // the server still needs the metadata.
  const report =
    room?.connected && room.state.actions?.includes('playback') && !item.duration ? room.send : undefined
  useEffect(() => {
    if (report && seconds > 0 && seconds <= 3600) report('playback', { amount: seconds })
  }, [report, seconds])
  const external = /^https?:\/\//i.test(item.url || '')
  const local = '/api/rooms/' + code + '/media/' + encodeURIComponent(item.url || '')
  const fallback = local + '?compat=' + item.type
  const src = external ? item.url : compatible ? fallback : local
  async function prepare() {
    loading(true)
    setError('')
    try {
      // Fetch one byte so the server can report conversion errors before
      // the media element starts issuing its own range requests.
      const res = await fetch(fallback, { headers: { Range: 'bytes=0-0' } })
      if (!res.ok) {
        const body = await res.json().catch(() => ({}))
        setError(body.error || 'Не удалось преобразовать файл')
        return
      }
      convert(true)
      fail(false)
    } catch {
      setError('Связь с сервером прервалась')
    } finally {
      loading(false)
    }
  }
  useEffect(() => {
    const player = media.current
    if (!player) return
    if (paused) {
      resume.current = !player.paused
      player.pause()
    } else if (resume.current) {
      void player.play().catch(() => {})
      resume.current = false
    }
  }, [paused])
  useEffect(() => {
    if (media.current) media.current.muted = !sound
  }, [sound])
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
      <div className="media-error">
        {error || 'Файл не загрузился или браузер не поддерживает его формат.'}
        {!external && !compatible && ['audio', 'video'].includes(item.type) && (
          <button className="secondary compact" disabled={converting} onClick={prepare}>
            {converting ? 'Готовим файл…' : 'Преобразовать на компьютере ведущего'}
          </button>
        )}
        <button
          className="secondary compact"
          disabled={converting}
          onClick={() => {
            fail(false)
            setError('')
          }}
        >
          <RotateCw />
          Повторить
        </button>
      </div>
    )
  if (external && !allowed) {
    let domain: string
    try {
      domain = new URL(item.url).host
    } catch {
      return <p>Некорректная ссылка в паке</p>
    }
    return (
      <button className="secondary" onClick={() => allow(true)}>
        <ExternalLink />
        Загрузить с {domain}
      </button>
    )
  }
  const playback = {
    src,
    controls: true,
    preload: 'auto',
    autoPlay: !paused,
    muted: !sound,
    onError: () => fail(true),
    onLoadedMetadata: () => setSeconds(Math.ceil(media.current?.duration || 0)),
  }
  switch (item.type) {
    case 'audio':
    case 'video':
      return (
        <>
          {item.type === 'audio' ? (
            <audio ref={media} {...playback} />
          ) : (
            <video ref={media} {...playback} playsInline />
          )}
          {!external && !compatible && (
            <details className="media-tools">
              <summary>Проблемы с воспроизведением?</summary>
              <p>Проверьте звук в плеере. Если нет звука или изображения, попробуйте другой формат.</p>
              {error && <p role="status">{error}</p>}
              <button className="secondary compact" disabled={converting} onClick={prepare}>
                {converting ? 'Готовим файл…' : 'Преобразовать на компьютере ведущего'}
              </button>
            </details>
          )}
        </>
      )
    case 'html':
      if (item.interactive) return <Interactive src={local} sound={sound} room={room} />
      return <iframe src={src} sandbox="" title="Материалы пака" referrerPolicy="no-referrer" />
    default:
      if (room?.state.question?.answerType === 'point' && room.state.phase !== 'reveal' && !external)
        return <TargetImage room={room} src={local} />
      return (
        <>
          <button className="picture" onClick={() => expand(true)} aria-label="Увеличить изображение">
            <img src={src} alt="Иллюстрация к вопросу" onError={() => fail(true)} />
            <Expand />
          </button>
          {expanded && (
            <Modal title="Изображение" close={() => expand(false)}>
              <img className="expanded" src={src} alt="Иллюстрация к вопросу" />
            </Modal>
          )}
        </>
      )
  }
}
