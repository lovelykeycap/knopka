import { useEffect, useState } from 'react'
import { Hourglass } from 'lucide-react'
import { identify, type State } from './types'

type ClockProps = { state: State; offset: number }

export function Clock(props: ClockProps) {
  const { host, contestants, me } = identify(props.state)
  if (!host || contestants.includes(me)) return null
  return <Countdown {...props} />
}

function Countdown({ state, offset }: ClockProps) {
  const { deadline, remaining } = state
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    if (!deadline) return
    setNow(Date.now())
    const id = window.setInterval(() => setNow(Date.now()), 120)
    return () => clearInterval(id)
  }, [deadline])
  const sec = Math.max(0, Math.ceil((deadline ? deadline - offset - now : remaining) / 1000))
  const urgent = sec < 6 && state.phase !== 'read' && state.phase !== 'reveal'
  return state.deadline || state.remaining ? (
    <strong className={'time ' + (urgent ? 'urgent' : '')}>
      <Hourglass size={18} />
      {sec} с
    </strong>
  ) : null
}
