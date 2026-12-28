import { useLayoutEffect, useMemo, useState } from 'react'
import type { Item, State } from './types'
import './reading.css'

type Timing = { state: State; offset: number }

// Sample the room clock even after a late join, pause or backgrounded tab.
// The text can finish before the timer for the entire fragment.
function useSteps({ state, offset }: Timing, span: number, steps: number, start = 0, length = steps) {
  const { deadline, remaining, duration } = state
  const [step, setStep] = useState(0)
  useLayoutEffect(() => {
    if (!span || !steps) return
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
    let frame = 0
    function update() {
      const left = deadline ? deadline - offset - Date.now() : remaining
      const elapsed = Math.max(0, duration - left)
      const time = reduced.matches ? elapsed - (elapsed % 500) : elapsed
      const position = elapsed >= span ? steps : Math.floor((time * steps) / span)
      // Avoid re-rendering every other paragraph while one is being revealed.
      setStep(Math.min(length, Math.max(-1, position - start)))
      if (deadline && position < start + length) frame = requestAnimationFrame(update)
    }
    update()
    return () => cancelAnimationFrame(frame)
  }, [deadline, duration, remaining, offset, span, steps, start, length])
  return step
}

function textRange(text: string, items?: Item[], index?: number) {
  let start = 0
  let total = text.length
  if (index !== undefined) {
    items?.forEach((item, i) => {
      if (i === index || item.type !== 'text' || item.placement === 'replic' || !item.text) return
      if (i < index) start += item.text.length
      total += item.text.length
    })
  }
  return { start, total }
}

const graphemes = typeof Intl.Segmenter === 'function' ? new Intl.Segmenter('ru') : undefined

function visibleEnd(text: string, cursor: number, segments?: Intl.Segments) {
  if (cursor < 0) return 0
  if (cursor >= text.length) return text.length
  const current = segments?.containing(cursor)
  if (current) return current.index + current.segment.length
  return cursor + (text.codePointAt(cursor)! > 0xffff ? 2 : 1)
}

export function ReadingText({ text, state, offset, index }: Timing & { text: string; index?: number }) {
  const span = state.phase === 'read' ? state.readingDuration : 0
  const items = state.question?.content
  const { start, total } = useMemo(() => textRange(text, items, index), [text, items, index])
  const step = useSteps({ state, offset }, span, total, start, text.length)
  const segments = useMemo(() => graphemes?.segment(text), [text])
  const end = span ? visibleEnd(text, step, segments) : text.length

  // The surrounding stage is a live region. Announce the complete prompt once.
  return (
    <span className="reading-text">
      {end === text.length ? (
        text
      ) : (
        <span aria-live="off">
          {text.slice(0, end)}
          <span className="reading-hidden">{text.slice(end)}</span>
        </span>
      )}
    </span>
  )
}

export function BuzzFrame({ state, offset }: Timing) {
  const duration = state.phase === 'buzz' ? state.duration : 0
  const elapsed = useSteps({ state, offset }, duration, duration)
  if (state.phase !== 'buzz') return null
  const urgent = duration > 0 && duration - elapsed <= 5000
  return (
    <svg className="buzz-frame" aria-hidden="true" focusable="false">
      <rect width="100%" height="100%" />
      <rect
        className={'buzz-frame-time' + (urgent ? ' buzz-frame-urgent' : '')}
        width="100%"
        height="100%"
        pathLength="1"
        strokeDasharray="1"
        strokeDashoffset={duration ? -elapsed / duration : 0}
      />
    </svg>
  )
}
