<script setup lang="ts">
import type { Session } from '@nosey/api'
import { formatDateTime, formatDuration, shortId } from '../../shared/ui/format'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import { isPlainClick, sessionHref } from './list'

defineProps<{
  /** In display order. */
  sessions: readonly Session[]
  status: 'loading' | 'ready' | 'failed'
  error: string | null
  hasMore: boolean
  loadingMore: boolean
  moreError: string | null
  liveOnly: boolean
  /** Session ids in the current filter. */
  selected: readonly string[]
  replaying: string | null
}>()
const emit = defineEmits<{
  retry: []
  more: []
  select: [Session]
  replay: [Session]
  liveOnly: [boolean]
}>()

function onPick(event: MouseEvent, session: Session): void {
  if (!isPlainClick(event)) return
  event.preventDefault()
  emit('select', session)
}

function duration(session: Session): string {
  return session.ended_at === null ? '' : formatDuration(Date.parse(session.ended_at) - Date.parse(session.started_at))
}
</script>

<template>
  <section class="sessions" aria-labelledby="sessions-title">
    <h2 id="sessions-title" class="section-title">Sessions</h2>
    <label class="live-only">
      <input type="checkbox" :checked="liveOnly" @change="emit('liveOnly', ($event.target as HTMLInputElement).checked)" />
      Live only
    </label>
    <ul class="list">
      <li
        v-for="session in sessions"
        :key="session.session_id"
        class="item"
        :class="{ selected: selected.includes(session.session_id), replaying: replaying === session.session_id }"
      >
        <a
          class="pick"
          :href="sessionHref(session)"
          :title="`Filter by session ${session.session_id}`"
          :aria-current="selected.includes(session.session_id) ? 'true' : undefined"
          @click="onPick($event, session)"
        >
          <span class="dot" :class="session.status" :aria-label="session.status" />
          <span class="mono id">{{ shortId(session.session_id, 10) }}</span>
          <span class="meta" :title="formatDateTime(session.started_at)">
            {{ session.status === 'ended' ? duration(session) : session.status }}
          </span>
        </a>
        <button
          v-if="session.status !== 'live'"
          type="button"
          class="btn btn-ghost replay"
          :aria-label="`Replay session ${session.session_id}`"
          title="Replay"
          @click="emit('replay', session)"
        >
          ▶
        </button>
      </li>
    </ul>
    <StatusNotice v-if="status === 'loading' && sessions.length === 0">Loading sessions…</StatusNotice>
    <StatusNotice v-else-if="status === 'failed'" tone="error" action="Retry" @action="emit('retry')">
      {{ error }}
    </StatusNotice>
    <StatusNotice v-else-if="status === 'ready' && sessions.length === 0">
      {{ liveOnly ? 'No live sessions.' : 'No sessions yet.' }}
    </StatusNotice>
    <StatusNotice v-if="moreError" tone="error" action="Retry" @action="emit('more')">
      {{ moreError }}
    </StatusNotice>
    <button
      v-else-if="hasMore"
      type="button"
      class="btn btn-ghost more"
      :disabled="loadingMore"
      @click="emit('more')"
    >
      {{ loadingMore ? 'Loading…' : 'Older sessions' }}
    </button>
  </section>
</template>

<style scoped>
.live-only {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 12px 6px;
  color: var(--muted);
  cursor: pointer;
  font-size: 12px;
}

.live-only input {
  margin: 0;
  accent-color: var(--accent);
}

.list {
  margin: 0;
  padding: 0 6px;
  list-style: none;
}

.item {
  display: flex;
  align-items: center;
  border-radius: 4px;
}

.item:hover {
  background: var(--row-hover);
}

.item.selected,
.item.replaying {
  background: var(--accent-soft);
}

.pick {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 8px;
  min-width: 0;
  height: 26px;
  padding: 0 6px;
  color: inherit;
  cursor: pointer;
  text-decoration: none;
}

.dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  border: 1px solid var(--faint);
}

.dot.live {
  border-color: var(--live);
  background: var(--live);
  box-shadow: 0 0 0 3px rgb(63 207 142 / 18%);
}

.dot.stale {
  border-color: var(--warn);
}

.id {
  overflow: hidden;
  color: var(--text-strong);
  font-size: 12px;
  text-overflow: ellipsis;
}

.meta {
  margin-left: auto;
  color: var(--muted);
  font-size: 11px;
}

.replay {
  height: 22px;
  padding: 0 8px;
  color: var(--accent);
  font-size: 10px;
}

.more {
  margin: 4px 12px;
}
</style>
