import { useState, type MouseEvent } from 'react'
import { CircleCheck, CircleX, Expand, Crosshair, LocateFixed, Check } from 'lucide-react'
import { identify, type RoomProps, type Player, type Point } from './types'
import { Modal } from './ui'

export function Recommendation({ player }: { player?: Player }) {
  if (player?.suggested === undefined) return null
  return (
    <span className={player.suggested ? 'yes' : 'no'}>
      {player.suggested ? <CircleCheck /> : <CircleX />}{' '}
      {player.suggested ? 'Совпадает с ключом' : 'Не совпадает с ключом'}
    </span>
  )
}

export function AnswerOptions({ state, send, connected }: RoomProps) {
  const { can, me } = identify(state)
  const q = state.question!
  if (!q.answerOptions?.length || q.part !== q.parts || !q.part) return null
  const select = can('submit') && connected
  return (
    <div className="options" aria-label="Варианты ответа">
      {q.answerOptions.map(({ key, text }) => {
        const chosen = me.answer === (key + '. ' + text).trim()
        return (
          <button
            key={key}
            disabled={!select}
            className={chosen ? 'selected' : ''}
            onClick={() => send('submit', { text: key })}
          >
            <b>{key}</b>
            <span>{text}</span>
            {chosen && <Check />}
          </button>
        )
      })}
    </div>
  )
}

function marker(pt: Point) {
  return { left: pt.x * 100 + '%', top: pt.y * 100 + '%' }
}
export function TargetImage({ src, room }: { src: string; room: RoomProps }) {
  const { state, send, connected } = room
  const { me, active, can, host, contestants } = identify(state)
  const q = state.question!
  const [draft, setDraft] = useState<{ phaseId: number; point: Point }>()
  const [focus, setFocus] = useState('')
  const [zoom, setZoom] = useState(false)
  const reveal = state.phase === 'reveal'
  const canMark = can('submit') && connected
  const selected = canMark && draft?.phaseId === state.phaseId ? draft.point : undefined
  const own = selected || (!reveal && !(host && active) ? me.point : undefined)
  const shown = reveal ? contestants.filter((p) => p.point) : host && active?.point ? [active] : []
  const labelled = reveal && shown.length > 1
  const filtered = labelled && shown.some((p) => p.id === focus)
  const targets = q.target ? [q.target, ...(q.extraTargets || [])] : []
  const diameter = 200 * Math.max(0.02, q.answerDeviation || 0)
  function mark(e: MouseEvent<HTMLElement>) {
    if (!canMark) return
    const rect = e.currentTarget.getBoundingClientRect()
    const x = (e.clientX - rect.left) / rect.width
    const y = (e.clientY - rect.top) / rect.height
    setDraft({
      phaseId: state.phaseId,
      point:
        e.detail === 0
          ? { x: 0.5, y: 0.5 }
          : { x: Math.min(1, Math.max(0, x)), y: Math.min(1, Math.max(0, y)) },
    })
  }
  function picture() {
    return (
      <button
        type="button"
        className="map"
        aria-label="Отметить точку на картинке"
        disabled={!canMark}
        onClick={mark}
      >
        <img draggable={false} src={src} alt="Поле поиска" />
        {targets.map((target, i) => (
          <span
            key={i}
            className="target"
            style={{
              ...marker(target),
              width: diameter / (target.aspectRatio || 1) + '%',
              height: diameter + '%',
            }}
          >
            <LocateFixed />
          </span>
        ))}
        {own && (
          <span className="guess" style={marker(own)}>
            <Crosshair />
          </span>
        )}
        {shown.map((p, i) => {
          if (filtered && p.id !== focus) return null
          const point = p.point!
          return (
            <span className="guess" key={p.id} style={marker(point)} title={p.name}>
              <Crosshair />
              {labelled && (
                <b style={{ left: point.x > 0.5 ? '-45%' : '70%', top: point.y > 0.5 ? '-45%' : '70%' }}>
                  {i + 1}
                </b>
              )}
            </span>
          )
        })}
      </button>
    )
  }
  const legend = labelled && (
    <div className="map-legend" role="group" aria-label="Показать отметку игрока">
      {shown.map((p, i) => (
        <button key={p.id} aria-pressed={focus === p.id} onClick={() => setFocus(focus === p.id ? '' : p.id)}>
          <b>{i + 1}</b>
          {p.name}
        </button>
      ))}
    </div>
  )
  const confirm = () => (
    <button
      className="primary mark-point"
      disabled={!selected}
      onClick={() => {
        if (!selected) return
        send('submit', { text: JSON.stringify([selected.x, selected.y]) })
        setZoom(false)
      }}
    >
      Отправить точку
      <Check size={18} />
    </button>
  )
  return (
    <div className="map-group">
      {picture()}
      {legend}
      {canMark && <b>Коснитесь нужного места на картинке</b>}
      {q.target && <b>Зелёным отмечена верная область, жёлтым — ответ игрока.</b>}
      <div className="row">
        <button
          className="secondary compact"
          onClick={() => setZoom(true)}
          aria-label="Увеличить поле поиска"
        >
          <Expand />
          Крупнее
        </button>
        {canMark && confirm()}
      </div>
      {zoom && (
        <Modal title="Поле поиска" close={() => setZoom(false)}>
          <div className="map-group large-map">
            {picture()}
            {legend}
            {canMark && confirm()}
          </div>
        </Modal>
      )}
    </div>
  )
}
