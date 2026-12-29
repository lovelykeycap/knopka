import { useEffect, useState } from 'react'
import {
  ArrowRight,
  ChevronRight,
  CircleHelp,
  DoorOpen,
  Ellipsis,
  Flag,
  LoaderCircle,
  MessageCircle,
  Pause,
  Play,
  QrCode,
  RotateCcw,
  Settings2,
  SkipForward,
  Wifi,
  WifiOff,
  Users,
  Undo2,
  RefreshCw,
  Maximize,
  Minimize,
  Tv,
} from 'lucide-react'
import { Brand, count, Help, Modal, PackTitle, SoundButton, Warnings } from './ui'
import { ChangePack, ChatPanel, Invite, Participants, Preferences } from './Panels'
import { useConnection } from './network'
import { Game } from './Game'
import { useFeedback } from './feedback'
import { identify, type RoomProps, type Session } from './types'

const dialogs = {
  menu: 'Меню игры',
  help: 'Как играть',
  chat: 'Чат комнаты',
  players: 'Участники',
  rules: 'Правила игры',
  invite: 'Вход по ссылке',
  pack: 'Сменить пак',
  confirm: 'Подтверждение',
}
type Dialog = keyof typeof dialogs
const confirmations = {
  finish: 'Завершить игру и показать итоги?',
  reset: 'Вернуться в комнату ожидания? Счёт и прогресс игры сбросятся.',
  round: 'Перейти к следующему раунду? Остаток текущего будет пропущен.',
  back: 'Вернуть вопрос на табло и восстановить прежний счёт?',
  leave: 'Выйти из комнаты? Счёт будет потерян.',
  closeRoom: 'Закрыть комнату для всех участников?',
}
type Confirm = keyof typeof confirmations
interface Props {
  session: Session
  exit: (text?: string) => void
  notify: (text: string) => void
  sound: boolean
  toggle: () => void
}

export function Room({ session, exit, notify, sound, toggle }: Props) {
  const { state, connected, send, offset, rtt, chat } = useConnection(session, exit, notify)
  useFeedback(state, sound)
  const [dialog, open] = useState<Dialog>()
  const [{ action, turn }, setConfirmation] = useState<{ action: Confirm; turn?: number }>({
    action: 'leave',
  })
  const [read, seen] = useState(0)
  const [full, setFull] = useState(!!document.fullscreenElement)
  const close = () => open(undefined)
  const confirm = (action: Confirm) => {
    setConfirmation({ action, turn: state?.turn })
    open('confirm')
  }
  const { code } = session
  const last = chat.at(-1)
  useEffect(() => {
    if (dialog === 'chat' && last) seen(last.at)
  }, [dialog, last])
  useEffect(() => {
    const update = () => setFull(!!document.fullscreenElement)
    document.addEventListener('fullscreenchange', update)
    return () => document.removeEventListener('fullscreenchange', update)
  }, [])
  useEffect(() => {
    if (state?.phase && state.phase !== 'lobby')
      open((prev) => (prev === 'invite' || prev === 'pack' || prev === 'rules' ? undefined : prev))
  }, [state?.phase])
  if (!state)
    return (
      <main className="connecting">
        <LoaderCircle className="spin" />
        Подключаемся к комнате {code}…<a href="/">На главную</a>
      </main>
    )
  const { host, me, can } = identify(state)
  const stale = action !== 'leave' && action !== 'closeRoom' && (turn !== state.turn || !can(action))
  const live = state.phase !== 'lobby' && state.phase !== 'finished'
  const unread = last && last.at > read && last.id !== me.id
  const props = { state, code, send, connected, offset, sound }
  return (
    <>
      <header className="top room-header">
        <Brand />
        <button
          className="room-code plain"
          aria-label={'Пригласить в комнату ' + code}
          onClick={() => open('invite')}
        >
          <QrCode />
          {code}
        </button>
        <nav>
          <span className={'ping ' + (connected ? '' : 'down')}>
            {connected ? <Wifi size={16} /> : <WifiOff size={16} />}
            {connected ? rtt + ' мс' : 'Нет связи'}
          </span>
          {live && host && (
            <button
              className="icon"
              aria-label={state.paused ? 'Продолжить' : 'Пауза'}
              onClick={() => send(state.paused ? 'resume' : 'pause')}
            >
              {state.paused ? <Play /> : <Pause />}
            </button>
          )}
          <SoundButton sound={sound} toggle={toggle} />
          <button className="icon" aria-label="Участники" onClick={() => open('players')}>
            <Users />
          </button>
          <button className="icon chat-icon" aria-label="Чат" onClick={() => open('chat')}>
            <MessageCircle />
            {unread && <i />}
          </button>
          <button className="icon" aria-label="Меню" onClick={() => open('menu')}>
            <Ellipsis />
          </button>
        </nav>
      </header>
      {!connected && (
        <div role="status" className="offline">
          <WifiOff />
          Восстанавливаем соединение…
        </div>
      )}
      {!host && state.players.some((p) => p.role === 'host' && !p.online) && (
        <div className="offline">Ведущий временно не в сети</div>
      )}
      {state.phase === 'lobby' ? (
        <Lobby {...props} open={open} />
      ) : (
        <Game {...props} people={() => open('players')} />
      )}
      {dialog && (
        <Modal title={dialogs[dialog]} close={close} key={dialog}>
          {dialog === 'invite' && <Invite code={code} />}
          {dialog === 'help' && <Help />}
          {dialog === 'chat' && <ChatPanel chat={chat} me={me.id} send={send} connected={connected} />}
          {dialog === 'rules' && (
            <Preferences key={JSON.stringify(state.settings)} {...props} close={close} />
          )}
          {dialog === 'players' && <Participants {...props} />}
          {dialog === 'pack' && <ChangePack session={session} close={close} />}
          {dialog === 'confirm' && (
            <>
              <p>{stale ? 'Ход изменился. Выберите действие заново.' : confirmations[action]}</p>
              <div className="row">
                <button className="secondary grow" onClick={close}>
                  Отмена
                </button>
                <button
                  className="danger grow"
                  onClick={() => {
                    send(action === 'closeRoom' ? 'leave' : action)
                    close()
                  }}
                  disabled={!connected || stale}
                >
                  Подтвердить
                </button>
              </div>
            </>
          )}
          {dialog === 'menu' && (
            <div className="menu">
              <p>
                {me.name} · {host ? 'Ведущий' : me.role === 'player' ? 'Игрок' : 'Зритель'} · {rtt} мс
              </p>
              <button onClick={() => open('invite')}>
                <QrCode />
                Пригласить друзей
              </button>
              {host && (
                <button
                  onClick={() => {
                    window.open('/' + code + '?display', '_blank', 'noopener')
                    close()
                  }}
                >
                  <Tv />
                  Открыть табло в новой вкладке
                </button>
              )}
              <button onClick={() => open('rules')}>
                <Settings2 />
                Правила игры
              </button>
              <button onClick={() => open('help')}>
                <CircleHelp />
                Как играть
              </button>
              {document.fullscreenEnabled && (
                <button
                  onClick={() => {
                    close()
                    void (
                      full ? document.exitFullscreen() : document.documentElement.requestFullscreen()
                    ).catch(() => notify('Браузер не разрешил полноэкранный режим'))
                  }}
                >
                  {full ? <Minimize /> : <Maximize />}
                  {full ? 'Свернуть' : 'На весь экран'}
                </button>
              )}
              {can('undo') && (
                <button
                  onClick={() => {
                    send('undo')
                    close()
                  }}
                >
                  <Undo2 />
                  Отменить оценку
                </button>
              )}
              {can('back') && (
                <button onClick={() => confirm('back')}>
                  <RotateCcw />
                  Вернуть вопрос на табло
                </button>
              )}
              {can('round') && (
                <button onClick={() => confirm('round')}>
                  <SkipForward />
                  Следующий раунд
                </button>
              )}
              {can('finish') && (
                <button onClick={() => confirm('finish')}>
                  <Flag />
                  Завершить игру
                </button>
              )}
              {can('reset') && (
                <button onClick={() => confirm('reset')}>
                  <RefreshCw />
                  Начать заново
                </button>
              )}
              <button className="danger-text" onClick={() => confirm(host ? 'closeRoom' : 'leave')}>
                <DoorOpen />
                {host ? 'Закрыть комнату' : 'Выйти из комнаты'}
              </button>
            </div>
          )}
        </Modal>
      )}
    </>
  )
}

function Lobby({ state, code, send, connected, open }: RoomProps & { open: (name: Dialog) => void }) {
  const { host, contestants } = identify(state)
  const friends = contestants.filter((p) => p.role === 'player')
  const pack = state.package
  return (
    <main className={'lobby ' + (host ? 'hosting' : 'visiting')}>
      <section>
        <div className="spread">
          <h1>Комната {code}</h1>
          <button className="secondary compact" onClick={() => open('rules')}>
            <Settings2 />
            Правила
          </button>
        </div>
        <div className="panel lobby-panel">
          <div className="spread">
            <PackTitle pack={pack} code={code} />
            {host && (
              <button
                className="icon"
                title="Сменить пак"
                aria-label="Сменить пак"
                onClick={() => open('pack')}
              >
                <RefreshCw size={18} />
              </button>
            )}
          </div>
          {host && <Warnings pack={pack} />}
          {pack.comments || pack.date || pack.language || pack.difficulty || pack.tags?.length ? (
            <details className="about-pack">
              <summary>Об этом паке</summary>
              <p>{pack.comments}</p>
              <small>
                {[pack.date, pack.language, pack.difficulty && 'Сложность ' + pack.difficulty]
                  .filter(Boolean)
                  .join(' · ')}
              </small>
              {pack.tags?.length ? <small>{pack.tags.join(' · ')}</small> : null}
            </details>
          ) : null}
          <div className="spread roster-title">
            <h2>Участники</h2>
            <small>{count(contestants.length, ['игрок', 'игрока', 'игроков'])}</small>
          </div>
          <Participants state={state} send={send} connected={connected} />
          {!host && (
            <button className="secondary" onClick={() => open('invite')}>
              <QrCode />
              Пригласить друзей
              <ChevronRight />
            </button>
          )}
        </div>
        <div className="lobby-start">
          {host ? (
            <>
              <button disabled={!connected} className="primary big" onClick={() => send('start')}>
                {friends.length ? 'Начать игру' : 'Играть одному'}
                <ArrowRight />
              </button>
              {!friends.length && <small>Ждём игроков. Можно начать тренировку без них.</small>}
            </>
          ) : (
            <b className="waiting">
              <LoaderCircle size={20} className="spin" />
              Ждём, когда ведущий начнёт игру
            </b>
          )}
        </div>
      </section>
      {host && (
        <div className="panel invite-panel">
          <Invite code={code} />
        </div>
      )}
    </main>
  )
}
