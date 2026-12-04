<script setup lang="ts">
import { useIntersectionObserver } from '@vueuse/core'
import { ref, useTemplateRef, watch } from 'vue'
import EventHeader from '../../shared/ui/EventHeader.vue'
import EventRow from '../../shared/ui/EventRow.vue'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import type { EventsModel } from './model'
import type { EventsMsg } from './msg'

const props = defineProps<{ model: EventsModel }>()
const emit = defineEmits<{ msg: [EventsMsg] }>()

const list = useTemplateRef<HTMLElement>('list')
const sentinel = useTemplateRef<HTMLElement>('sentinel')
const nearEnd = ref(false)

// The list scrolls, not the page, so it is the root: the next page then loads while the end is still 600px away.
useIntersectionObserver(sentinel, (entries) => { nearEnd.value = entries.some((entry) => entry.isIntersecting) }, { root: list, rootMargin: '600px 0px' })

// The observer reports changes only, so a short page leaves the sentinel in view without a new report.
watch(
  () => nearEnd.value && props.model.nextCursor !== null && !props.model.loadingMore && props.model.moreError === null,
  (wanted) => { if (wanted) emit('msg', { type: 'MoreRequested' }) },
  { flush: 'post' },
)
</script>

<template>
  <section class="log" aria-label="Events">
    <div ref="list" class="list" role="table" aria-label="Events, newest first">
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
