import { useEffect, useState } from 'react'
import { Hourglass } from 'lucide-react'
import type { State } from './types'

export function useSeconds(deadline: number, offset: number, remaining = 0) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    if (!deadline) return
    setNow(Date.now())
    const id = window.setInterval(() => setNow(Date.now()), 120)
    return () => clearInterval(id)
  }, [deadline])
  return Math.max(0, Math.ceil((deadline ? deadline - offset - now : remaining) / 1000))
}
export function Clock({ state, offset }: { state: State; offset: number }) {
  const sec = useSeconds(state.deadline, offset, state.remaining)
  const urgent = sec < 6 && state.phase !== 'read' && state.phase !== 'reveal'
  return state.deadline || state.remaining ? (
    <strong className={'time ' + (urgent ? 'urgent' : '')}>
      <Hourglass size={18} />
      {sec} с
    </strong>
  ) : null
}
