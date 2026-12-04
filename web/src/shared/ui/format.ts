// Times and numbers follow the user's locale and timezone. Durations are words, so they stay in the
// language of the dashboard text (English).
const USER_LOCALE = undefined
const UI_LOCALE = 'en'

const clock = new Intl.DateTimeFormat(USER_LOCALE, { hour: '2-digit', minute: '2-digit', second: '2-digit', fractionalSecondDigits: 3, hourCycle: 'h23' })
const dateTime = new Intl.DateTimeFormat(USER_LOCALE, { dateStyle: 'medium', timeStyle: 'medium' })
const longDuration = new Intl.DurationFormat(UI_LOCALE, { style: 'narrow' })
const shortDuration = new Intl.DurationFormat(UI_LOCALE, { style: 'narrow', secondsDisplay: 'always' })
const count = new Intl.NumberFormat(USER_LOCALE)
const elapsed = new Intl.DurationFormat(UI_LOCALE, { style: 'digital', hoursDisplay: 'auto', fractionalDigits: 3 })

/** Local wall-clock time with milliseconds and a 24-hour clock, as in a log viewer: 12:01:03.210 in en. */
export function formatClock(iso: string): string {
  return clock.format(new Date(iso))
}

export function formatDateTime(iso: string): string {
  return dateTime.format(new Date(iso))
}

/** A session length, to the second below one hour and to the minute above: 42s, 3m 5s, 1h 5m. */
export function formatDuration(ms: number): string {
  const seconds = Math.max(0, Math.round(ms / 1000))
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor(seconds / 60) % 60
  if (hours > 0) return longDuration.format({ hours, minutes })
  return shortDuration.format({ minutes, seconds: seconds % 60 })
}

/** A position on the replay track: 01:05.123, or 1:02:05.007 from one hour. */
export function formatElapsed(ms: number): string {
  const total = Math.max(0, Math.floor(ms))
  return elapsed.format({
    hours: Math.floor(total / 3_600_000),
    minutes: Math.floor(total / 60_000) % 60,
    seconds: Math.floor(total / 1000) % 60,
    milliseconds: total % 1000,
  })
}

/** A count with the user's digit groups: 12,345 in en, 12.345 in de. */
export function formatCount(value: number): string {
  return count.format(value)
}

export function shortId(id: string, length = 8): string {
  return id.length <= length ? id : id.slice(0, length)
}
