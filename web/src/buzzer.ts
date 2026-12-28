// The server may remove the buzzer before the finger lifts. Cancel the
// browser's follow-up click at its source, before it can hit a new control.
// React's delegated touchstart is passive, so use a native listener here.
export function preventBuzzClick(button: HTMLButtonElement | null) {
  if (!button) return
  const prevent = (event: TouchEvent) => event.preventDefault()
  button.addEventListener('touchstart', prevent, { passive: false })
  return () => button.removeEventListener('touchstart', prevent)
}
