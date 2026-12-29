import { useCallback, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import '@fontsource-variable/onest'
import '@fontsource-variable/unbounded'
import { Home } from './Home'
import { enableFeedback } from './feedback'
import { Room } from './Room'
import { Brand, Help, HelpButton, Modal, SoundButton } from './ui'
import { request } from './network'
import { forget, read, remember, saved, write } from './storage'
import type { Session } from './types'
import './base.css'
import './home.css'
import './room.css'
import './game.css'
import './media.css'

function currentCode() {
  return location.pathname.match(/^\/(\d{4})\/?$/)?.[1] || ''
}
function App() {
  const [code, setCode] = useState(currentCode)
  const display = !!code && location.search === '?display'
  const [session, setSession] = useState(() => saved(code, display))
  const [help, setHelp] = useState(false)
  const [sound, setSound] = useState(() => read('sound') !== 'off')
  const [toast, setToast] = useState('')
  const timeout = useRef(0)
  const notify = useCallback((text: string) => {
    clearTimeout(timeout.current)
    setToast(text)
    timeout.current = window.setTimeout(() => setToast(''), 3600)
  }, [])
  const exit = useCallback(
    (text?: string) => {
      if (session) forget(session, display)
      if (text) notify(text)
      history.replaceState(null, '', '/')
      setCode('')
      setSession(null)
    },
    [session, display, notify],
  )
  useEffect(() => {
    function navigate() {
      const code = currentCode()
      setCode(code)
      setSession(saved(code, location.search === '?display'))
      setHelp(false)
    }
    window.addEventListener('popstate', navigate)
    return () => window.removeEventListener('popstate', navigate)
  }, [])
  // The shared display gets a separate spectator credential, even when
  // opened in the same browser as the host.
  useEffect(() => {
    if (!display || session) return
    const abort = new AbortController()
    request<Session>('/api/rooms/' + code + '/join', {
      method: 'POST',
      signal: abort.signal,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: 'Табло ' + (1000 + Math.floor(Math.random() * 9000)), role: 'spectator' }),
    })
      .then((data) => {
        if (abort.signal.aborted) return
        remember(data, true)
        setSession(data)
      })
      .catch((error) => {
        if (!abort.signal.aborted) exit(error.message)
      })
    return () => abort.abort()
  }, [code, display, session, exit])
  function enter(session: Session) {
    if (!remember(session)) notify('Браузер не сохраняет вход. Не закрывайте и не обновляйте вкладку.')
    history.replaceState(null, '', '/' + session.code)
    setCode(session.code)
    setSession(session)
  }
  const toggle = () => {
    if (!sound) enableFeedback()
    write('sound', sound ? 'off' : 'on')
    setSound(!sound)
  }
  return (
    <div className={'shell ' + (session ? 'online' : 'welcome')}>
      {session ? (
        <Room key={session.token} {...{ session, exit, notify, sound, toggle }} />
      ) : display ? (
        <main className="connecting">Открываем табло…</main>
      ) : (
        <>
          <header className="top">
            <Brand />
            <nav>
              <SoundButton sound={sound} toggle={toggle} />
              <HelpButton open={() => setHelp(true)} />
            </nav>
          </header>
          <Home initialCode={code} key={code} enter={enter} />
          {help && (
            <Modal title="Как играть" close={() => setHelp(false)}>
              <Help />
            </Modal>
          )}
        </>
      )}
      {toast && (
        <div className="toast" role="status">
          {toast}
        </div>
      )}
    </div>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
