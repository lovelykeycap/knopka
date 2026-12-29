import { useEffect, useRef, useState, type FormEvent } from 'react'
import {
  ArrowRight,
  Check,
  CirclePlus,
  CloudUpload,
  Dices,
  Eye,
  Gamepad2,
  LoaderCircle,
  LogIn,
  UserRound,
  Wifi,
  X,
} from 'lucide-react'
import { packDetails, PackTitle, Warnings } from './ui'
import { discard } from './Panels'
import { enableFeedback } from './feedback'
import { request, preview } from './network'
import { matchingSeat, read, saved, write } from './storage'
import type { Preview, Session } from './types'

interface Props {
  initialCode: string
  enter: (session: Session) => void
}
interface RoomInfo {
  title: string
  count: number
  phase: string
}

export function Home({ initialCode, enter }: Props) {
  const [join, setJoin] = useState(!!initialCode)
  const [code, setCode] = useState(initialCode)
  const [name, setName] = useState(() => read('name') || '')
  const [watch, setWatch] = useState(false)
  const [recent, setRecent] = useState('')
  const [info, setInfo] = useState<RoomInfo>()
  const [demo, setDemo] = useState<Preview>()
  const [pack, setPack] = useState<Preview>()
  const [loading, setLoading] = useState(false)
  const [progress, setProgress] = useState<number>()
  const [drag, setDrag] = useState(false)
  const [error, setError] = useState('')
  const file = useRef<HTMLInputElement>(null)
  const xhr = useRef<XMLHttpRequest>(null)
  const busy = progress !== undefined || loading

  useEffect(() => {
    const previous = saved(read('lastRoom') || '')
    if (previous && !initialCode) {
      request('/api/rooms/' + previous.code)
        .then(() => setRecent(previous.code))
        .catch(() => {})
    }
    request<Preview>('/api/preview')
      .then(setDemo)
      .catch((e) => setError(e.message))
    return () => xhr.current?.abort()
  }, [])
  useEffect(() => {
    setInfo(undefined)
    if (!join || code.length !== 4) return
    let stale = false
    request<RoomInfo>('/api/rooms/' + code)
      .then((data) => {
        if (!stale) setInfo(data)
      })
      .catch(() => {})
    return () => {
      stale = true
    }
  }, [join, code])

  function choose(f?: File) {
    if (!f || busy) return
    if (!/\.siq$/i.test(f.name)) {
      setError('Выберите файл с расширением .siq')
      return
    }
    if (f.size > 2 * 1024 ** 3) {
      setError('Пак больше 2 ГиБ. Выберите файл поменьше.')
      return
    }
    setError('')
    setProgress(0)
    xhr.current = preview(f, setProgress, (data, error) => {
      setProgress(undefined)
      setPack(data)
      setError(error || '')
    })
  }
  async function submit(e: FormEvent) {
    e.preventDefault()
    if (busy) return
    if (!name.trim()) {
      setError('Введите имя')
      return
    }
    if (read('sound') !== 'off') enableFeedback()
    setLoading(true)
    setError('')
    try {
      const body = new FormData()
      body.set('name', name.trim())
      if (pack) body.set('key', pack.key)
      const role = watch ? 'spectator' : 'player'
      const session = join
        ? matchingSeat(code, name.trim(), role) ||
          (await request<Session>('/api/rooms/' + code + '/join', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name: name.trim(), role }),
          }))
        : await request<Session>('/api/rooms', { method: 'POST', body })
      write('name', name.trim())
      enter(session)
    } catch (e) {
      setError((e as Error).message)
      setLoading(false)
    }
  }
  function changeTab(next: boolean) {
    setJoin(next)
    setError('')
  }
  function resume() {
    // Another tab can leave or replace a seat while this page stays open.
    const current = saved(recent)
    if (current) enter(current)
    else {
      setCode(recent)
      setRecent('')
      changeTab(true)
    }
  }
  return (
    <main className="home">
      <div className="intro">
        <h1>
          Викторина
          <br />
          <span>для своих</span>
        </h1>
        <img className="mascot" src="/tv.webp" alt="" fetchPriority="high" />
      </div>
      <div className="setup">
        <div className="panel setup-panel">
          {recent && (
            <button className="secondary return-room" disabled={busy} onClick={resume}>
              Вернуться в комнату {recent} <ArrowRight size={18} />
            </button>
          )}
          <div className="tabs">
            <button aria-pressed={!join} disabled={loading} onClick={() => changeTab(false)}>
              <CirclePlus />
              Создать игру
            </button>
            <button aria-pressed={join} disabled={loading} onClick={() => changeTab(true)}>
              <LogIn />
              Войти по коду
            </button>
          </div>
          <form className="stack" onSubmit={submit}>
            <label>
              Ваше имя
              <span className="input-icon">
                <UserRound />
                <input
                  required
                  maxLength={24}
                  autoComplete="nickname"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Например, Саша"
                />
              </span>
            </label>
            {join ? (
              <>
                <label>
                  Код комнаты
                  <input
                    autoComplete="one-time-code"
                    className="code"
                    inputMode="numeric"
                    pattern="[0-9]{4}"
                    required
                    value={code}
                    onChange={(e) => {
                      setCode(e.target.value.replace(/\D/g, '').slice(0, 4))
                      setError('')
                    }}
                    placeholder="0000"
                  />
                </label>
                {info && (
                  <div className="room-info">
                    <b>{info.title}</b>
                    <small>
                      {info.phase === 'lobby'
                        ? 'Сбор игроков'
                        : info.phase === 'finished'
                          ? 'Игра завершена. Чтобы посмотреть итоги, войдите зрителем'
                          : 'Игра идёт'}
                    </small>
                  </div>
                )}
                <div className="role-picker">
                  <button type="button" onClick={() => setWatch(false)} aria-pressed={!watch}>
                    <Gamepad2 />
                    Игрок
                  </button>
                  <button type="button" onClick={() => setWatch(true)} aria-pressed={watch}>
                    <Eye />
                    Зритель
                  </button>
                </div>
              </>
            ) : (
              <div className="pack-picker">
                <div className="label">Пак вопросов</div>
                <input
                  type="file"
                  accept=".siq"
                  hidden
                  ref={file}
                  onChange={(e) => {
                    choose(e.target.files?.[0])
                    e.target.value = ''
                  }}
                />
                {progress !== undefined ? (
                  <div className="load-pack">
                    <LoaderCircle className="spin" />
                    <b>{progress === 100 ? 'Проверяем пак…' : 'Загрузка · ' + progress + '%'}</b>
                    <button
                      aria-label="Отменить загрузку"
                      type="button"
                      onClick={() => {
                        xhr.current?.abort()
                        setProgress(undefined)
                      }}
                      className="icon"
                    >
                      <X />
                    </button>
                  </div>
                ) : pack ? (
                  <>
                    <div className="uploaded">
                      <PackTitle pack={pack} />
                      <button
                        type="button"
                        aria-label="Убрать пак"
                        className="icon"
                        disabled={busy}
                        onClick={() => {
                          discard(pack.key)
                          setPack(undefined)
                          setError('')
                        }}
                      >
                        <X />
                      </button>
                    </div>
                    <Warnings pack={pack} />
                  </>
                ) : (
                  <button
                    type="button"
                    className={'drop ' + (drag ? 'drag' : '')}
                    onClick={() => file.current?.click()}
                    disabled={busy}
                    onDragOver={(e) => {
                      e.preventDefault()
                      setDrag(true)
                    }}
                    onDragLeave={() => setDrag(false)}
                    onDrop={(e) => {
                      e.preventDefault()
                      setDrag(false)
                      choose(e.dataTransfer.files[0])
                    }}
                  >
                    <CloudUpload size={35} strokeWidth={1.85} />
                    <strong>Загрузить свой пак</strong>
                    <small>
                      Выберите<span className="desktop"> или перетащите</span> файл .siq
                    </small>
                  </button>
                )}
                {!pack && progress === undefined && (
                  <div className="demo">
                    <span className="dice">
                      <Dices size={24} />
                    </span>
                    <div>
                      <b>Демопак «{demo?.name || 'Разминка'}»</b>
                      <small>{demo ? packDetails(demo) : 'Встроенный пак'}</small>
                    </div>
                    <span className="checked" aria-label="Выбран">
                      <Check size={15} strokeWidth={3.25} />
                    </span>
                  </div>
                )}
              </div>
            )}
            {error && (
              <div role="alert" className="error">
                {error}
              </div>
            )}
            <button type="submit" className="primary big" disabled={busy}>
              {loading ? (
                <LoaderCircle className="spin" />
              ) : (
                <>
                  {join ? (watch ? 'Войти зрителем' : 'Войти в комнату') : 'Создать комнату'}
                  <ArrowRight />
                </>
              )}
            </button>
          </form>
        </div>
        <div className="network-tip">
          <Wifi size={18} /> Подключите все устройства к одной сети Wi-Fi
        </div>
      </div>
    </main>
  )
}
