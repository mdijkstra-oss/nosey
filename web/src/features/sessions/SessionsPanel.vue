<script setup lang="ts">
import { computed } from 'vue'
import type { Session } from '../../shared/api/schemas'
import { formatDateTime, formatDuration, shortId } from '../../shared/ui/format'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import { orderedSessions, type SessionsModel } from './model'
import type { SessionsMsg } from './msg'

const props = defineProps<{
  model: SessionsModel
  /** Session ids in the current filter. */
  selected: readonly string[]
  replaying: string | null
}>()
const emit = defineEmits<{
  msg: [SessionsMsg]
  select: [Session]
  replay: [Session]
}>()

const sessions = computed(() => orderedSessions(props.model.items))

function duration(session: Session): string {
  return session.ended_at === null ? '' : formatDuration(Date.parse(session.ended_at) - Date.parse(session.started_at))
}
</script>

<template>
  <section class="sessions" aria-labelledby="sessions-title">
    <h2 id="sessions-title" class="section-title">Sessions</h2>
    <ul class="list">
      <li
        v-for="session in sessions"
        :key="session.session_id"
        class="item"
        :class="{ selected: selected.includes(session.session_id), replaying: replaying === session.session_id }"
      >
        <button
          type="button"
          class="pick"
          :title="`Filter by session ${session.session_id}`"
          :aria-pressed="selected.includes(session.session_id)"
          @click="emit('select', session)"
        >
          <span class="dot" :class="session.status" :aria-label="session.status" />
          <span class="mono id">{{ shortId(session.session_id, 10) }}</span>
          <span class="meta" :title="formatDateTime(session.started_at)">
            {{ session.status === 'live' ? 'live' : duration(session) }}
          </span>
        </button>
        <button
          v-if="session.status === 'ended'"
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
    <StatusNotice v-if="model.status === 'loading' && model.items.length === 0">Loading sessions…</StatusNotice>
    <StatusNotice v-else-if="model.status === 'failed'" tone="error" action="Retry" @action="emit('msg', { type: 'ReloadRequested' })">
      {{ model.error }}
    </StatusNotice>
    <StatusNotice v-else-if="model.status === 'ready' && model.items.length === 0">No sessions yet.</StatusNotice>
    <StatusNotice v-if="model.moreError" tone="error" action="Retry" @action="emit('msg', { type: 'MoreRequested' })">
      {{ model.moreError }}
    </StatusNotice>
    <button
      v-else-if="model.nextCursor !== null"
      type="button"
      class="btn btn-ghost more"
      :disabled="model.loadingMore"
      @click="emit('msg', { type: 'MoreRequested' })"
    >
      {{ model.loadingMore ? 'Loading…' : 'Older sessions' }}
    </button>
  </section>
</template>

<style scoped>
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
  border: 0;
  background: none;
  cursor: pointer;
  text-align: left;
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
