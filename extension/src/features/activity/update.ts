import type { ActivityEvent } from '../../shared/activity/activity-event.ts'
import { withoutFragment } from '../../shared/url/url.ts'
import type { Model } from './model.ts'
import type { Msg } from './msg.ts'

export type Effect = { readonly type: 'render' }

const render: readonly Effect[] = [{ type: 'render' }]

function record(model: Model, event: ActivityEvent): Model {
  return { ...model, last: event, counts: { ...model.counts, [event.kind]: model.counts[event.kind] + 1 } }
}

export function update(model: Model, msg: Msg): [Model, readonly Effect[]] {
  switch (msg.type) {
    case 'activity_captured':
      return [record(model, msg.event), render]
    case 'url_observed': {
      if (model.url === null) return [{ ...model, url: msg.url }, []]
      if (withoutFragment(model.url) === withoutFragment(msg.url)) return [{ ...model, url: msg.url }, []]
      const navigation: ActivityEvent = { id: msg.id, kind: 'navigation', at: msg.at, url: msg.url }
      return [{ ...record(model, navigation), url: msg.url }, render]
    }
  }
}
