import { useEffect, useRef } from 'react'
import type { State } from './types'
import { preparePlayback } from './playback'

// A short, filtered burst of noise provides a mechanical button click.
// Browsers permit audio only after an interaction on this device.
let audio: AudioContext | undefined
export function enableFeedback() {
  preparePlayback()
  if (typeof AudioContext === 'undefined') return
  try {
    audio ??= new AudioContext()
    if (audio.state === 'suspended') void audio.resume().catch(() => {})
  } catch {
    /* Audio is optional. Visual confirmation is always shown. */
  }
}

function click() {
  if (!audio || audio.state !== 'running') return
  const buffer = audio.createBuffer(1, Math.floor(audio.sampleRate * 0.105), audio.sampleRate)
  const data = buffer.getChannelData(0)
  for (let i = 0; i < data.length; i++) {
    const t = i / audio.sampleRate
    const envelope = Math.exp(-100 * t) + (t > 0.037 ? 0.54 * Math.exp(-62 * (t - 0.037)) : 0)
    data[i] = (Math.random() * 2 - 1) * envelope
  }
  const source = audio.createBufferSource()
  source.buffer = buffer
  const filter = audio.createBiquadFilter()
  filter.type = 'lowpass'
  filter.frequency.value = 1450
  filter.Q.value = 5
  source.connect(filter).connect(audio.destination)
  source.start()
}

export function useFeedback(state: State | undefined, sound: boolean) {
  const prev = useRef<State | undefined>(undefined)
  useEffect(() => {
    if (!sound) return
    window.addEventListener('pointerup', enableFeedback)
    window.addEventListener('keydown', enableFeedback)
    return () => {
      window.removeEventListener('pointerup', enableFeedback)
      window.removeEventListener('keydown', enableFeedback)
    }
  }, [sound])
  useEffect(() => {
    const accepted = state?.phase === 'answer' && prev.current?.phase === 'buzz'
    prev.current = state
    if (accepted && sound) {
      click()
      if (state.question?.active === state.me) navigator.vibrate?.(45)
    }
  }, [state, sound])
}
