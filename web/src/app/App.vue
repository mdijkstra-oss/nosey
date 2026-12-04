<script setup lang="ts">
import { computed, watch } from 'vue'
import EventsLogList from '../features/events/LogList.vue'
import StreamStatus from '../features/events/StreamStatus.vue'
import { useEvents } from '../features/events/useEvents'
import FacetSidebar from '../features/facets/FacetSidebar.vue'
import { useFacets } from '../features/facets/useFacets'
import ReplayList from '../features/replay/ReplayList.vue'
import ReplayTimeline from '../features/replay/ReplayTimeline.vue'
import { useReplay } from '../features/replay/useReplay'
import SessionsPanel from '../features/sessions/SessionsPanel.vue'
import { useSessions } from '../features/sessions/useSessions'
import { createApiClient } from '../shared/api/client'
import type { Session } from '@nosey/api'
import { formatCount } from '../shared/ui/format'
import FilterBar from './FilterBar.vue'
import { useApp } from './useApp'

const api = createApiClient()
const app = useApp(api)
const filters = computed(() => app.model.value.filters)

const sessions = useSessions(api)
const facets = useFacets(filters, api)
const events = useEvents(filters, api, {
  onEventArrived: facets.eventArrived,
  onSession: sessions.sessionReceived,
  onStreamOpened: sessions.reload,
})
const replay = useReplay(api)

const replaying = computed(() => app.model.value.replay)
const replayModel = computed(() => (replay.model.value.phase === 'idle' ? null : replay.model.value))
const readyReplay = computed(() => (replay.model.value.phase === 'ready' ? replay.model.value : null))

// The app model decides if a replay runs; the replay slice follows it, also on back/forward.
watch(
  () => replaying.value?.session,
  (session) => { replay.dispatch(session ? { type: 'Started', session } : { type: 'Exited' }) },
)

function selectSession(session: Session): void {
  app.dispatch({ type: 'FacetToggled', selection: { facet: 'session_id', value: session.session_id } })
}
</script>

<template>
  <div class="shell">
    <header class="topbar">
      <h1 class="brand">nosey</h1>
      <FilterBar
        :filters="filters"
        :locked="replaying !== null"
        @remove="(selection) => app.dispatch({ type: 'FacetToggled', selection })"
        @clear="app.dispatch({ type: 'FiltersCleared' })"
      />
      <template v-if="!replayModel">
        <span class="loaded mono">{{ formatCount(events.model.value.items.length) }} events</span>
        <StreamStatus :state="events.model.value.stream" @restart="events.dispatch({ type: 'StreamRestartRequested' })" />
      </template>
    </header>

    <aside class="sidebar">
      <SessionsPanel
        :sessions="sessions.items.value"
        :status="sessions.status.value"
        :error="sessions.error.value"
        :has-more="sessions.hasMore.value"
        :loading-more="sessions.loadingMore.value"
        :more-error="sessions.moreError.value"
        :live-only="sessions.liveOnly.value"
        :selected="filters.session_id"
        :replaying="replaying?.session.session_id ?? null"
        @retry="sessions.reload"
        @more="sessions.loadMore"
        @live-only="sessions.setLiveOnly"
        @select="selectSession"
        @replay="(session) => app.dispatch({ type: 'ReplayRequested', session })"
      />
      <FacetSidebar
        :facets="facets.facets.value"
        :status="facets.status.value"
        :error="facets.error.value"
        :filters="filters"
        :disabled="replaying !== null"
        @toggle="(selection) => app.dispatch({ type: 'FacetToggled', selection })"
      />
    </aside>

    <main class="content">
      <template v-if="replayModel">
        <ReplayTimeline :model="replayModel" @msg="replay.dispatch" @exit="app.dispatch({ type: 'ReplayExited' })" />
        <ReplayList v-if="readyReplay" :model="readyReplay" @msg="replay.dispatch" />
      </template>
      <EventsLogList v-show="!replayModel" :model="events.model.value" @msg="events.dispatch" />
    </main>
  </div>
</template>

<style scoped>
.shell {
  display: grid;
  grid-template-areas:
    'top top'
    'side main';
  grid-template-columns: 264px 1fr;
  grid-template-rows: auto 1fr;
  height: 100%;
}

.topbar {
  display: flex;
  grid-area: top;
  align-items: center;
  gap: 14px;
  padding: 8px 14px;
  border-bottom: 1px solid var(--border-strong);
  background: var(--panel);
}

.brand {
  margin: 0;
  color: var(--text-strong);
  font: 700 15px/1 var(--mono);
  letter-spacing: -0.02em;
}

.loaded {
  color: var(--muted);
  font-size: 12px;
  white-space: nowrap;
}

.sidebar {
  grid-area: side;
  overflow-y: auto;
  border-right: 1px solid var(--border-strong);
  background: var(--panel);
}

.content {
  display: flex;
  grid-area: main;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
</style>
