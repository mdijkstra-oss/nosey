<script setup lang="ts">
import EventHeader from '../../shared/ui/EventHeader.vue'
import EventRow from '../../shared/ui/EventRow.vue'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import type { EventsModel } from './model'
import type { EventsMsg } from './msg'

defineProps<{ model: EventsModel }>()
const emit = defineEmits<{ msg: [EventsMsg] }>()
</script>

<template>
  <section class="log" aria-label="Events">
    <div class="list" role="table" aria-label="Events, newest first">
      <EventHeader />
      <div role="rowgroup">
        <EventRow v-for="event in model.items" :key="event.id" :event="event" :fresh="model.fresh.has(event.id)" />
      </div>
      <StatusNotice v-if="model.status === 'loading'">Loading events…</StatusNotice>
      <StatusNotice v-else-if="model.status === 'failed'" tone="error" action="Retry" @action="emit('msg', { type: 'RetryRequested' })">
        {{ model.error }}
      </StatusNotice>
      <StatusNotice v-else-if="model.items.length === 0">No events match these filters.</StatusNotice>
      <StatusNotice v-if="model.loadingMore">Loading older events…</StatusNotice>
      <StatusNotice v-else-if="model.moreError" tone="error" action="Retry" @action="emit('msg', { type: 'MoreRequested' })">
        {{ model.moreError }}
      </StatusNotice>
      <button
        v-else-if="model.status === 'ready' && model.nextCursor !== null"
        type="button"
        class="btn btn-ghost more"
        @click="emit('msg', { type: 'MoreRequested' })"
      >
        Load older events
      </button>
      <StatusNotice v-else-if="model.status === 'ready' && model.items.length > 0">End of the log.</StatusNotice>
    </div>
  </section>
</template>

<style scoped>
.log {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.list {
  flex: 1;
  overflow-y: auto;
}

.more {
  margin: 6px 12px;
}
</style>
