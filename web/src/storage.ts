import type { Role, Session } from './types'

// Old saved logins only have code, id and token. They can still be opened
// explicitly, but don't assume a role when someone submits the join form.
type Seat = Session & { name?: string; role?: Role }

function storage(tab: boolean) {
  return tab ? window.sessionStorage : window.localStorage
}

export function read(key: string, tab = false) {
  try {
    return storage(tab).getItem(key)
  } catch {
    return null
  }
}

export function write(key: string, value: string | null, tab = false) {
  try {
    const store = storage(tab)
    if (value === null) store.removeItem(key)
    else store.setItem(key, value)
    return true
  } catch {
    return false
  }
}

function parse(raw: string | null, code: string): Seat | null {
  if (!raw?.startsWith('{')) return null
  try {
    const data = JSON.parse(raw)
    return data?.code === code && data.id && data.token ? data : null
  } catch {
    return null
  }
}

function roomKey(code: string, display: boolean) {
  return (display ? 'display:' : 'room:') + code
}

// Each seat has its own durable key, so two simultaneous joins cannot
// overwrite each other. The tab remembers which of those seats it opened.
function seats(code: string, display: boolean) {
  if (!code) return []
  const key = roomKey(code, display)
  let keys: string[] = []
  try {
    keys = Object.keys(storage(false)).filter((k) => k.startsWith(key + ':'))
  } catch {
    // The browser may disallow listing stored data.
  }
  const entries = [key, ...keys].map((k) => parse(read(k), code)).filter((s): s is Seat => !!s)
  // Keep the full login in the tab only if persistent writes are blocked.
  const fallback = parse(read(key, true), code)
  if (fallback) entries.push(fallback)
  return entries
}

export function saved(code: string, display = false): Seat | null {
  const entries = seats(code, display)
  const current = read(roomKey(code, display), true)
  const id = parse(current, code)?.id || current
  return entries.find((s) => s.id === id) || entries.find((s) => s.role === 'host') || entries[0] || null
}

export function matchingSeat(code: string, name: string, role: Role) {
  return seats(code, false).find((s) => s.role === role && s.name?.toLowerCase() === name.toLowerCase())
}

export function remember(seat: Seat, display = false) {
  const key = roomKey(seat.code, display)
  const data = JSON.stringify(seat)
  const durable = write(key + ':' + seat.id, data)
  const tab = write(key, durable ? seat.id : data, true)
  if (!display) write('lastRoom', seat.code)
  return durable || tab
}

export function forget(seat: Seat, display: boolean) {
  const key = roomKey(seat.code, display)
  for (const slot of [key, key + ':' + seat.id]) {
    if (parse(read(slot), seat.code)?.token === seat.token) write(slot, null)
  }
  const current = read(key, true)
  if (current === seat.id || parse(current, seat.code)?.token === seat.token) write(key, null, true)
  if (!display && read('lastRoom') === seat.code && !saved(seat.code)) write('lastRoom', null)
}
