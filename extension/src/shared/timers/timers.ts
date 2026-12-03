export type TimerId = ReturnType<typeof globalThis.setTimeout>

export type Timers = {
  setTimeout(callback: () => void, ms: number): TimerId
  clearTimeout(id: TimerId): void
  setInterval(callback: () => void, ms: number): TimerId
  clearInterval(id: TimerId): void
}

export const globalTimers: Timers = {
  setTimeout: (callback, ms) => globalThis.setTimeout(callback, ms),
  clearTimeout: (id) => {
    globalThis.clearTimeout(id)
  },
  setInterval: (callback, ms) => globalThis.setInterval(callback, ms),
  clearInterval: (id) => {
    globalThis.clearInterval(id)
  },
}
