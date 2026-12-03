import { activityKinds, type ActivityEvent } from '../../shared/activity/activity-event.ts'
import type { Model } from './model.ts'

export type Overlay = {
  readonly host: HTMLElement
  render(model: Model): void
}

const MAX_Z_INDEX = '2147483647'

const css = `
:host { all: initial; }
.box {
  font: 11px/1.4 ui-monospace, SFMono-Regular, Menlo, monospace;
  color: #e8e8e8;
  background: rgba(20, 20, 24, 0.88);
  border-radius: 6px;
  padding: 6px 8px;
  max-width: 320px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.3);
}
.last { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.counts { opacity: 0.75; margin-top: 2px; }
`

function describe(event: ActivityEvent): string {
  const target = event.target
  if (target === undefined) return `${event.kind} ${event.url}`
  const id = target.id === undefined ? '' : `#${target.id}`
  const name = target.name === undefined ? '' : `[name=${target.name}]`
  return `${event.kind} ${target.tag}${id}${name}`
}

// The view. It writes text only (never HTML), because target ids and labels come from the page.
export function createOverlay(document: Document): Overlay {
  const host = document.createElement('nosey-overlay')
  Object.assign(host.style, {
    position: 'fixed',
    right: '8px',
    bottom: '8px',
    zIndex: MAX_Z_INDEX,
    pointerEvents: 'none',
  })
  // Closed: page scripts cannot reach the overlay content, and styles do not cross the boundary.
  const root = host.attachShadow({ mode: 'closed' })
  const style = document.createElement('style')
  style.textContent = css
  const box = document.createElement('div')
  box.className = 'box'
  const last = document.createElement('div')
  last.className = 'last'
  last.textContent = 'nosey: waiting for activity'
  const counts = document.createElement('div')
  counts.className = 'counts'
  box.append(last, counts)
  root.append(style, box)
  document.documentElement.append(host)

  return {
    host,
    render(model) {
      if (model.last !== null) last.textContent = describe(model.last)
      counts.textContent = activityKinds.map((kind) => `${kind} ${String(model.counts[kind])}`).join(' · ')
    },
  }
}
