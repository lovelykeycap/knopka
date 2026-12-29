export type Role = 'host' | 'player' | 'spectator'
export interface Session {
  code: string
  token: string
  id: string
}
export interface Pack {
  sessionId?: string
  name: string
  author: string
  comments: string
  version: string
  questions: number
  rounds: number
  warnings?: string[]
  logo?: string
  restriction?: string
  difficulty?: string
  date?: string
  language?: string
  tags?: string[]
}
export interface Preview extends Pack {
  key: string
}
export interface Player {
  id: string
  name: string
  role: Role
  online: boolean
  waiting?: boolean
  score: number
  ready: boolean
  eligible: boolean
  tried: boolean
  falseStartUntil?: number
  bet?: number
  answer?: string
  correct?: boolean
  point?: Point
  suggested?: boolean
}
export interface Settings {
  hostPlays: boolean
  autoOpen: boolean
  falseStarts: 'all' | 'text' | 'off'
  readingSpeed: number
  falseStartTime: number
  penalty: boolean
  buzzTime: number
  answerTime: number
  writeTime: number
}
export interface Item {
  type: string
  option?: boolean
  text?: string
  url?: string
  duration?: number
  placement?: string
  wait?: boolean
  interactive?: boolean
}
export interface Point {
  x: number
  y: number
  aspectRatio?: number
}
export interface Question {
  mediaElapsed?: number
  mediaStarts?: Record<string, number>
  id: number
  keyContent?: Item[]
  extraTargets?: Point[]
  context?: string
  answerType?: string
  answerOptions?: { key: string; text: string }[]
  answerDeviation?: number
  answerDuration?: number
  target?: Point
  type: string
  theme: string
  price: number
  active: string
  leader: string
  allIn?: boolean
  min: number
  max: number
  step: number
  part: number
  parts: number
  content?: Item[]
  answer?: Item[]
  right?: string[]
  wrong?: string[]
  comments?: string
  showmanComments?: string
}
export interface Theme {
  name: string
  comments?: string
  eliminated: boolean
  cells: { price: number; used: boolean }[]
}
export type Phase =
  | 'lobby'
  | 'board'
  | 'eliminate'
  | 'give'
  | 'price'
  | 'bid'
  | 'bet'
  | 'read'
  | 'buzz'
  | 'answer'
  | 'write'
  | 'judge'
  | 'reveal'
  | 'finished'
export interface State {
  basicVideo?: boolean
  me: string
  turn: number
  phaseId: number
  phase: Phase
  actions: string[] | null
  players: Player[]
  settings: Settings
  package: Pack
  solo: boolean
  paused: boolean
  deadline: number
  remaining: number
  duration: number
  readingDuration: number
  round: number
  roundName: string
  final: boolean
  board?: Theme[]
  chooser: string
  question?: Question
}
export interface Chat {
  id: string
  name: string
  text: string
  at: number
}
export type Send = (action: string, fields?: Record<string, unknown>) => void
export interface RoomProps {
  state: State
  code: string
  send: Send
  connected: boolean
  offset: number
  sound: boolean
}
export function identify(state: State) {
  const me = state.players.find((p) => p.id === state.me)!
  const host = me.role === 'host'
  const contestants = state.players.filter(
    (p) => p.role === 'player' || ((state.solo || state.settings.hostPlays) && p.role === 'host'),
  )
  const find = (id?: string) => state.players.find((p) => p.id === id)
  const can = (action: string) => !!state.actions?.includes(action)
  const buzzAction = state.actions?.find((action) => action === 'buzz' || action === 'falseStart')
  // Keep the same button through a penalty or a multi-part question with
  // false starts disabled. Only the server's actions can enable a press.
  const showBuzzer =
    !!buzzAction ||
    ((state.phase === 'read' || state.phase === 'buzz') &&
      (!!me.falseStartUntil || (state.question?.type === 'simple' && me.eligible && !me.tried)))
  return {
    me,
    host,
    contestants,
    can,
    buzzAction,
    showBuzzer,
    chooser: find(state.chooser),
    active: find(state.question?.active),
    find,
  }
}
