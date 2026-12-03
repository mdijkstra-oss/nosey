<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue'
import EventHeader from '../../shared/ui/EventHeader.vue'
import EventRow from '../../shared/ui/EventRow.vue'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import type { EventsModel } from './model'
import type { EventsMsg } from './msg'

const props = defineProps<{ model: EventsModel }>()
const emit = defineEmits<{ msg: [EventsMsg] }>()

const sentinel = useTemplateRef<HTMLElement>('sentinel')
let observer: IntersectionObserver | null = null
let nearEnd = false

function requestMoreIfNearEnd(): void {
  if (nearEnd && props.model.nextCursor !== null && !props.model.loadingMore) emit('msg', { type: 'MoreRequested' })
}

onMounted(() => {
  // Starts loading the next page while the end of the list is still a screen away.
  observer = new IntersectionObserver(
    (entries) => {
      nearEnd = entries.some((entry) => entry.isIntersecting)
      requestMoreIfNearEnd()
    },
    { rootMargin: '600px 0px' },
  )
  if (sentinel.value) observer.observe(sentinel.value)
})
// The observer reports changes only; a short page leaves the sentinel in view without a new report.
watch(() => [props.model.items.length, props.model.loadingMore], requestMoreIfNearEnd, { flush: 'post' })
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <section class="log" aria-label="Events">
    <div class="list" role="table" aria-label="Events, newest first">
      <EventHeader />
      <div role="rowgroup">
        <EventRow v-for="event in model.items" :key="event.id" :event="event" />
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
      <StatusNotice v-else-if="model.status === 'ready' && model.nextCursor === null && model.items.length > 0">
        End of the log.
      </StatusNotice>
      <div ref="sentinel" class="sentinel" />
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

.sentinel {
  height: 1px;
}
</style>
