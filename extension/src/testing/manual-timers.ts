import type { TimerId, Timers } from '../shared/timers/timers.ts'

type Task = { id: number; due: number; every: number | null; run: () => void }

export type ManualTimers = Timers & {
  advance(ms: number): void
  pending(): number
  now(): number
}

// A clock that moves only when a test calls advance(), so timer-driven code runs deterministically.
export function manualTimers(): ManualTimers {
  let now = 0
  let nextId = 1
  let tasks: Task[] = []
  const add = (run: () => void, ms: number, every: number | null): TimerId => {
    const id = nextId++
    tasks.push({ id, due: now + ms, every, run })
    return id as unknown as TimerId
  }
  const remove = (id: TimerId): void => {
    tasks = tasks.filter((task) => task.id !== (id as unknown as number))
  }
  return {
    setTimeout: (run, ms) => add(run, ms, null),
    setInterval: (run, ms) => add(run, ms, ms),
    clearTimeout: remove,
    clearInterval: remove,
    advance(ms) {
      const end = now + ms
      for (;;) {
        const next = tasks.filter((task) => task.due <= end).sort((a, b) => a.due - b.due || a.id - b.id)[0]
        if (next === undefined) break
        now = next.due
        if (next.every === null) tasks = tasks.filter((task) => task !== next)
        else next.due += next.every
        next.run()
      }
      now = end
    },
    pending: () => tasks.length,
    now: () => now,
  }
}
