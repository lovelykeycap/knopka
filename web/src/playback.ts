type Kind = 'audio' | 'video'
const prepared = new Map<Kind, HTMLMediaElement>()

function create(kind: Kind) {
  const player = document.createElement(kind)
  player.preload = 'auto'
  player.tabIndex = -1
  player.disableRemotePlayback = true
  if (player instanceof HTMLVideoElement) {
    player.playsInline = true
    player.disablePictureInPicture = true
  }
  return player
}

// WebKit grants permission to an element, not always to the whole tab.
// Use the join gesture once, then change sources on the same elements.
export function preparePlayback() {
  for (const kind of ['audio', 'video'] as const) {
    if (!prepared.has(kind)) prepared.set(kind, create(kind))
  }
}

export function recordingElement(kind: Kind, manual: boolean) {
  // Hidden previews in the host's notes should not decode a second movie
  // or start another conversion while the question is playing.
  if (manual) {
    const preview = create(kind)
    preview.preload = 'none'
    return preview
  }
  const player = prepared.get(kind)
  if (player?.parentNode) return create(kind)
  if (player) return player
  const fresh = create(kind)
  prepared.set(kind, fresh)
  return fresh
}

export function unload(player: HTMLMediaElement) {
  player.pause()
  player.removeAttribute('src')
  player.load()
}

function missingAudio(player: HTMLMediaElement) {
  // Only some engines expose the track list. An absent API says nothing
  // about the file, and a video may genuinely be silent.
  const video = player as HTMLVideoElement & { audioTracks?: { length: number } }
  return player instanceof HTMLVideoElement && video.audioTracks?.length === 0
}

export function watchRecording(
  player: HTMLMediaElement,
  src: string,
  ready: () => void,
  failed: () => void,
  tryCompatible?: () => void,
) {
  const controller = new AbortController()
  const { signal } = controller
  let probe: Promise<Response | undefined> | undefined
  function inspect() {
    return (probe ??= fetch(src, { method: 'HEAD', signal }).catch(() => undefined))
  }

  player.oncanplay = async () => {
    player.oncanplay = null
    // At loadedmetadata WebKit may not have populated audioTracks yet.
    // Recheck after the server confirms the original contains sound.
    if (tryCompatible && missingAudio(player)) {
      const source = await inspect()
      if (signal.aborted || player.error) return
      if (source?.ok && source.headers.get('X-Knopka-Has-Audio') === '1' && missingAudio(player)) {
        tryCompatible()
        return
      }
    }
    ready()
  }
  player.onerror = async () => {
    const error = player.error
    if (!error || error.code === MediaError.MEDIA_ERR_ABORTED) return
    player.onerror = player.oncanplay = null
    // Browsers also use SRC_NOT_SUPPORTED for HTTP errors such as 404.
    // Network failures and rejected play() permissions do not need FFmpeg.
    if (tryCompatible && error.code === MediaError.MEDIA_ERR_DECODE) {
      tryCompatible()
      return
    }
    if (tryCompatible && error.code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED) {
      const source = await inspect()
      if (signal.aborted) return
      if (source?.ok) {
        tryCompatible()
        return
      }
    }
    failed()
  }
  return () => {
    controller.abort()
    player.oncanplay = player.onerror = null
  }
}
