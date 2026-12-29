import { useEffect, useRef, useState } from 'react'
import {
  Check,
  Copy,
  Crown,
  Eye,
  LoaderCircle,
  Pencil,
  SendHorizontal,
  UserMinus,
  UserRound,
  Upload,
} from 'lucide-react'
import { Avatar, score, Warnings, PackTitle } from './ui'
import { preview, request } from './network'
import { identify, type Chat, type Player, type Preview, type RoomProps, type Session } from './types'

type PanelProps = Pick<RoomProps, 'state' | 'send' | 'connected'>

export function Invite({ code }: { code: string }) {
  const [urls, setUrls] = useState<string[]>([])
  const [index, setIndex] = useState(0)
  const [copied, setCopied] = useState(false)
  const link = useRef<HTMLInputElement>(null)
  useEffect(() => {
    request<{ urls: string[] }>('/api/info')
      .then(({ urls }) => {
        const local = ['localhost', '127.0.0.1', '[::1]'].includes(location.hostname)
        setUrls([...new Set(local ? urls : [location.origin, ...urls])])
      })
      .catch(() => {})
  }, [])
  const url = (urls[index] || location.origin) + '/' + code
  async function copy() {
    try {
      await navigator.clipboard.writeText(url)
    } catch {
      link.current?.select()
      if (!document.execCommand('copy')) return
    }
    setCopied(true)
    window.setTimeout(() => setCopied(false), 2000)
  }
  return (
    <section className="invite">
      <h2>Пригласить друзей</h2>
      <p>Подключитесь к той же сети Wi‑Fi и наведите камеру телефона на QR-код.</p>
      <img
        width="220"
        height="220"
        className="qr"
        alt={'QR-код для входа в комнату ' + code}
        src={'/api/qr?url=' + encodeURIComponent(url)}
      />
      <div className="join-code">{code}</div>
      <small>Код комнаты</small>
      <div className="link-field">
        <input
          ref={link}
          value={url}
          readOnly
          aria-label="Ссылка на комнату"
          onFocus={(e) => e.target.select()}
        />
        <button className="icon" title="Скопировать ссылку" aria-label="Скопировать ссылку" onClick={copy}>
          {copied ? <Check /> : <Copy />}
        </button>
      </div>
      {copied && <small role="status">Ссылка скопирована</small>}
      {urls.length > 1 && (
        <details>
          <summary>Другой адрес сети</summary>
          <select aria-label="Сетевой адрес" value={index} onChange={(e) => setIndex(+e.target.value)}>
            {urls.map((base, i) => (
              <option value={i} key={base}>
                {base}
              </option>
            ))}
          </select>
        </details>
      )}
      {!urls.length && <small>Адрес локальной сети не найден. Проверьте Wi-Fi на компьютере.</small>}
    </section>
  )
}

export function Preferences({ state, send, connected, close }: PanelProps & { close: () => void }) {
  const [s, set] = useState(state.settings)
  const edit = identify(state).can('settings')
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault()
        send('settings', { settings: s })
        close()
      }}
    >
      <label className="spread">
        Ведущий тоже играет
        <input
          type="checkbox"
          className="switch"
          checked={s.hostPlays}
          disabled={!edit || state.phase !== 'lobby'}
          onChange={(e) => set({ ...s, hostPlays: e.target.checked })}
        />
      </label>
      {(
        [
          ['autoOpen', 'Автоматический ход вопроса'],
          ['penalty', 'Снимать очки за ошибку'],
        ] as const
      ).map(([field, label]) => (
        <label className="spread" key={field}>
          {label}
          <input
            type="checkbox"
            className="switch"
            checked={s[field]}
            disabled={!edit}
            onChange={(e) => set({ ...s, [field]: e.target.checked })}
          />
        </label>
      ))}
      <small>В аукционе и финале неверный ответ всегда стоит игроку его ставки.</small>
      <div className="timer-settings">
        <b>Чтение вопроса</b>
        <label className="spread">
          Знаков в секунду
          <input
            type="number"
            inputMode="numeric"
            min="5"
            max="60"
            required
            defaultValue={s.readingSpeed}
            disabled={!edit || !s.autoOpen}
            onChange={(e) => set({ ...s, readingSpeed: +e.target.value })}
          />
        </label>
        <label>
          Когда можно нажать кнопку
          <select
            name="falseStarts"
            value={s.falseStarts}
            disabled={!edit}
            onChange={(e) => set({ ...s, falseStarts: e.target.value as typeof s.falseStarts })}
          >
            <option value="all">После чтения и медиа</option>
            <option value="text">После текста, можно во время медиа</option>
            <option value="off">Сразу, без фальстарта</option>
          </select>
        </label>
        {s.falseStarts !== 'off' && (
          <label className="spread">
            Блокировка за фальстарт, с
            <input
              type="number"
              inputMode="numeric"
              min="1"
              max="10"
              required
              defaultValue={s.falseStartTime}
              disabled={!edit}
              onChange={(e) => set({ ...s, falseStartTime: +e.target.value })}
            />
          </label>
        )}
        <small>
          {s.autoOpen
            ? 'Фрагменты и правильный ответ сменяются сами. Если в паке задано время показа, оно действует во всех режимах. Ведущий может ускорить показ или поставить игру на паузу.'
            : 'Ведущий открывает приём ответов и возвращает игру на табло вручную.'}
        </small>
      </div>
      <div className="timer-settings">
        <b>Таймеры</b>
        <small>В секундах. Ноль отключает таймер комнаты. Вопрос может задать своё время.</small>
        {(
          [
            ['buzzTime', 'На нажатие'],
            ['answerTime', 'На устный ответ'],
            ['writeTime', 'На общий письменный ответ'],
          ] as const
        ).map(([field, label]) => (
          <label key={field} className="spread">
            {label}
            <input
              type="number"
              inputMode="numeric"
              min="0"
              max="600"
              required
              defaultValue={s[field]}
              disabled={!edit}
              onChange={(e) => set({ ...s, [field]: +e.target.value })}
            />
          </label>
        ))}
      </div>
      {edit ? (
        <button className="primary" disabled={!connected}>
          Сохранить
        </button>
      ) : (
        <p>Ведущий может менять правила в комнате ожидания и на табло между вопросами.</p>
      )}
    </form>
  )
}

export function ChatPanel({
  chat,
  me,
  send,
  connected,
}: Pick<PanelProps, 'send' | 'connected'> & { chat: Chat[]; me: string }) {
  const [text, set] = useState('')
  const pending = useRef<{ text: string; after: number } | null>(null)
  const list = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = list.current!
    el.scrollTop = el.scrollHeight
    // Keep the draft until the server echoes it, including after a reconnect.
    const sent = pending.current
    if (sent && chat.some((m) => m.id === me && m.at > sent.after && m.text === sent.text)) {
      pending.current = null
      set('')
    }
  }, [chat, me])
  return (
    <>
      <div ref={list} className="messages" role="log">
        {!chat.length && <p>Здесь появятся сообщения участников.</p>}
        {chat.map(({ name, text, at }, i) => (
          <div key={i}>
            <strong>{name}</strong>{' '}
            <small>{new Date(at).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })}</small>
            <div>{text}</div>
          </div>
        ))}
      </div>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault()
          if (connected && text.trim()) {
            pending.current = { text: text.trim(), after: chat.at(-1)?.at ?? 0 }
            send('chat', { text })
          }
        }}
      >
        <input
          aria-label="Сообщение"
          maxLength={500}
          placeholder="Сообщение"
          value={text}
          onChange={(e) => {
            pending.current = null
            set(e.target.value)
          }}
        />
        <button className="primary square" aria-label="Отправить" disabled={!connected || !text.trim()}>
          <SendHorizontal />
        </button>
      </form>
    </>
  )
}

export function Participants({ state, send, connected }: PanelProps) {
  const { me, can, host, contestants } = identify(state)
  const [edit, setEdit] = useState<string>()
  const [removing, remove] = useState(false)
  function manage(player: Player) {
    const { id, role } = player
    const contestant = contestants.includes(player)
    return (
      <div className="manage">
        {can('score') && contestant && (
          <form
            key={player.score}
            className="row"
            onSubmit={(e) => {
              e.preventDefault()
              const amount = Number(new FormData(e.currentTarget).get('points'))
              send('score', { player: id, amount, expectedScore: player.score })
              setEdit(undefined)
            }}
          >
            <label htmlFor="points">Счёт</label>
            <input
              id="points"
              name="points"
              type="number"
              required
              min={-999999999}
              max={999999999}
              defaultValue={player.score}
            />
            <button className="primary square" aria-label="Изменить счёт" disabled={!connected}>
              <Check />
            </button>
          </form>
        )}
        {can('chooser') && contestant && (state.phase !== 'eliminate' || player.eligible) && (
          <button
            className="plain"
            disabled={!connected}
            onClick={() => {
              send('chooser', { player: id })
              setEdit(undefined)
            }}
          >
            Передать ход
          </button>
        )}
        {role !== 'host' && (
          <button
            className="plain danger-text"
            disabled={!connected}
            onClick={() => {
              if (removing) {
                send('kick', { player: id })
                setEdit(undefined)
              } else remove(true)
            }}
          >
            <UserMinus size={18} />
            {removing ? 'Подтвердить исключение' : 'Исключить из комнаты'}
          </button>
        )}
      </div>
    )
  }
  return (
    <div className="participants">
      {state.players.map((p) => {
        const editable = host && (p.role !== 'host' || (contestants.includes(p) && can('score')))
        return (
          <div className="person" key={p.id}>
            <div className="row">
              <Avatar name={p.name} />
              <div className="grow">
                <b>
                  {p.name}
                  {p.id === me.id && ' (вы)'}
                </b>
                <small className="role">
                  {p.role === 'host' ? (
                    <>
                      <Crown />
                      {state.settings.hostPlays ? 'Ведущий и игрок' : 'Ведущий'}
                    </>
                  ) : p.role === 'player' ? (
                    <>
                      <UserRound />
                      Игрок
                    </>
                  ) : (
                    <>
                      <Eye />
                      Зритель
                    </>
                  )}{' '}
                  {!p.online && ' · нет связи'}
                  {state.chooser === p.id && ' · выбирает'}
                </small>
              </div>
              {contestants.includes(p) && state.phase !== 'lobby' && <b>{score(p.score)}</b>}
              {editable && (
                <button
                  className="icon"
                  aria-label={'Изменить — ' + p.name}
                  onClick={() => {
                    setEdit(edit === p.id ? undefined : p.id)
                    remove(false)
                  }}
                >
                  {edit === p.id ? <Check /> : <Pencil size={17} />}
                </button>
              )}
            </div>
            {editable && edit === p.id && manage(p)}
          </div>
        )
      })}
    </div>
  )
}

export function ChangePack({ session, close }: { session: Session; close: () => void }) {
  const [pack, setPack] = useState<Preview>()
  const [progress, setProgress] = useState<number>()
  const [error, setError] = useState('')
  const [pending, setPending] = useState(false)
  const file = useRef<HTMLInputElement>(null)
  const upload = useRef<XMLHttpRequest>(null)
  useEffect(
    () => () => {
      upload.current?.abort()
    },
    [],
  )
  useEffect(
    () => () => {
      if (pack?.key) discard(pack.key)
    },
    [pack],
  )
  async function choose(key: string) {
    setPending(true)
    try {
      await request('/api/rooms/' + session.code + '/pack', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: session.token, key }),
      })
      close()
    } catch (e) {
      setError((e as Error).message)
      setPending(false)
    }
  }
  return (
    <div className="stack">
      <input
        hidden
        ref={file}
        type="file"
        accept=".siq"
        onChange={(e) => {
          const chosen = e.target.files?.[0]
          if (!chosen) return
          e.target.value = ''
          setError('')
          setProgress(0)
          upload.current = preview(chosen, setProgress, (data, error) => {
            setProgress(undefined)
            setError(error || '')
            setPack(data)
          })
        }}
      />
      <button
        className="secondary"
        disabled={pending || progress !== undefined}
        onClick={() => file.current?.click()}
      >
        {progress !== undefined ? (
          <>
            <LoaderCircle className="spin" />
            {progress}%
          </>
        ) : (
          <>
            <Upload />
            Выбрать файл .siq
          </>
        )}
      </button>
      {pack && (
        <>
          <PackTitle pack={pack} />
          <Warnings pack={pack} />
          <button
            className="primary"
            disabled={pending || progress !== undefined}
            onClick={() => choose(pack.key)}
          >
            Использовать этот пак
          </button>
        </>
      )}
      <button className="plain" disabled={pending || progress !== undefined} onClick={() => choose('')}>
        Взять демопак «Разминка»
      </button>
      {error && <div className="error">{error}</div>}
    </div>
  )
}

export function discard(key: string) {
  void fetch('/api/preview/' + key, { method: 'DELETE', keepalive: true }).catch(() => {})
}
