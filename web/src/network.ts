import { useCallback, useEffect, useRef, useState } from 'react'
import type { Chat, Preview, Send, Session, State } from './types'

export async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init).catch(() => {
    throw Error('Нет связи с сервером. Проверьте подключение к Wi-Fi.')
  })
  const data = await response.json().catch(() => {
    throw Error('Сервер не ответил. Попробуйте ещё раз.')
  })
  if (!response.ok) throw Error(data.error || 'Ошибка сервера')
  return data
}

export function preview(
  file: File,
  progress: (n: number) => void,
  done: (result?: Preview, error?: string) => void,
) {
  const body = new FormData()
  body.set('file', file)
  const xhr = new XMLHttpRequest()
  xhr.open('POST', '/api/preview')
  xhr.responseType = 'json'
  xhr.upload.onprogress = (e) => {
    if (e.lengthComputable) progress(Math.round((e.loaded * 100) / e.total))
  }
  xhr.onload = () => {
    if (xhr.status === 200 && xhr.response?.key) done(xhr.response)
    else done(undefined, xhr.response?.error || 'Проверьте файл и попробуйте ещё раз')
  }
  xhr.onerror = () => done(undefined, 'Загрузка прервалась. Проверьте сеть и повторите попытку.')
  xhr.send(body)
  return xhr
}

export function useConnection(
  session: Session,
  exit: (error?: string) => void,
  notify: (message: string) => void,
) {
  const [state, setState] = useState<State>()
  const [connected, setConnected] = useState(false)
  const [chat, setChat] = useState<Chat[]>([])
  const [timing, setTiming] = useState({ offset: 0, rtt: 0 })
  const socket = useRef<WebSocket | null>(null)
  const sequence = useRef(0)
  const lastBuzz = useRef(-1)
  const buzzSeq = useRef(-1)
  const turn = state?.turn
  // Only live commands go over the socket. Never replay a tap after reconnecting.
  const send: Send = useCallback(
    (action, fields = {}) => {
      if (!connected || socket.current?.readyState !== WebSocket.OPEN) {
        notify('Нет связи. Дождитесь подключения.')
        return
      }
      if (action === 'buzz' && turn !== undefined) {
        if (lastBuzz.current === turn) return
        lastBuzz.current = turn
        buzzSeq.current = sequence.current + 1
      }
      socket.current.send(JSON.stringify({ action, ...fields, turn, seq: ++sequence.current }))
    },
    [connected, notify, turn],
  )

  useEffect(() => {
    let stopped = false,
      attempts = 0,
      retry = 0,
      heartbeat = 0
    let received = Date.now()
    const dial = () => {
      if (stopped) return
      // A foreground resume can replace the socket before its close event.
      // Allow another press only after the new socket has synced the turn.
      lastBuzz.current = -1
      buzzSeq.current = -1
      let synced = false
      const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:'
      const ws = new WebSocket(scheme + '//' + location.host + '/api/rooms/' + session.code + '/ws')
      socket.current = ws
      received = Date.now()
      const ping = () => ws.send(JSON.stringify({ action: 'ping', clientTime: Date.now() }))
      ws.onopen = () => {
        // Some mobile WebKit versions play only the picture of an MP4 with
        // Opus sound. Ask for the common H.264/AAC version in that case too.
        const video = document.createElement('video')
        const basicVideo =
          !video.canPlayType('video/mp4; codecs="av01.0.08M.08, opus"') ||
          (navigator.vendor === 'Apple Computer, Inc.' && navigator.maxTouchPoints > 0)
        ws.send(JSON.stringify({ token: session.token, basicVideo }))
        ping()
      }
      ws.onmessage = (e) => {
        if (stopped || ws !== socket.current) return
        received = Date.now()
        const data = JSON.parse(e.data)
        switch (data.type) {
          case 'state':
            if (!synced && data.now) {
              setTiming({ rtt: 0, offset: data.now - received })
              synced = true
            }
            attempts = 0
            setState(data.state)
            setConnected(true)
            break
          case 'chat':
            setChat(data.messages || [])
            break
          case 'retry':
            notify(data.error)
            break
          case 'exit':
            stopped = true
            exit(data.error)
            break
          case 'error':
            if (data.seq === buzzSeq.current) {
              lastBuzz.current = -1
              notify(data.error === 'Ход уже изменился' ? 'Кнопка уже закрыта' : data.error)
            } else notify(data.error)
            break
          case 'pong': {
            const rtt = received - data.clientTime
            if (rtt >= 0 && rtt < 5000) {
              synced = true
              setTiming({ rtt, offset: data.now + rtt / 2 - received })
            }
          }
        }
      }
      ws.onclose = () => {
        if (stopped || ws !== socket.current) return
        window.clearInterval(heartbeat)
        setConnected(false)
        retry = window.setTimeout(dial, Math.min(4000, 300 * 2 ** attempts++))
      }
      heartbeat = window.setInterval(() => {
        if (Date.now() - received > 9500) ws.close()
        else if (ws.readyState === WebSocket.OPEN) ping()
      }, 3000)
    }
    const resume = (event: Event) => {
      if (event.type === 'pageshow' && event instanceof PageTransitionEvent && !event.persisted) return
      const ws = socket.current
      if (document.hidden || stopped || !ws) return
      if (ws.readyState === WebSocket.OPEN && Date.now() - received < 8000) {
        ws.send(JSON.stringify({ action: 'ping', clientTime: Date.now() }))
        return
      }
      window.clearTimeout(retry)
      window.clearInterval(heartbeat)
      ws.close()
      setConnected(false)
      dial()
    }
    dial()
    document.addEventListener('visibilitychange', resume)
    window.addEventListener('online', resume)
    window.addEventListener('pageshow', resume)
    return () => {
      stopped = true
      window.clearInterval(heartbeat)
      window.clearTimeout(retry)
      document.removeEventListener('visibilitychange', resume)
      window.removeEventListener('online', resume)
      window.removeEventListener('pageshow', resume)
      socket.current?.close()
    }
  }, [session, exit, notify])
  return { state, connected, chat, send, ...timing }
}
