<script setup lang="ts">
import { computed, nextTick, watch, type ComponentPublicInstance } from 'vue'
import EventHeader from '../../shared/ui/EventHeader.vue'
import EventRow from '../../shared/ui/EventRow.vue'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import type { ReadyReplay } from './model'
import type { ReplayMsg } from './msg'
import { currentIndex } from './timeline'

const props = defineProps<{ model: ReadyReplay }>()
const emit = defineEmits<{ msg: [ReplayMsg] }>()

// Vue does not keep the order of a ref array in v-for, so rows are kept by index.
const rows = new Map<number, Element>()
function setRow(index: number, el: Element | ComponentPublicInstance | null): void {
  if (el instanceof Element) rows.set(index, el)
  else rows.delete(index)
}
const current = computed(() => currentIndex(props.model.times, props.model.player.positionMs))

watch(current, async (index) => {
  await nextTick()
  rows.get(index)?.scrollIntoView({ block: 'nearest' })
})

function seek(index: number): void {
  const at = props.model.times[index]
  if (at !== undefined) emit('msg', { type: 'Seeked', positionMs: at, now: performance.now() })
}
</script>

<template>
  <section class="list" aria-label="Replay events, oldest first" role="table">
    <EventHeader />
    <div role="rowgroup">
      <div v-for="(event, index) in model.items" :key="event.id" :ref="(el) => setRow(index, el)" class="clickable" @click="seek(index)">
        <EventRow :event="event" :highlighted="index === current" />
      </div>
    </div>
    <StatusNotice v-if="model.items.length === 0">This session has no events.</StatusNotice>
  </section>
</template>

<style scoped>
.list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.clickable {
  cursor: pointer;
}
</style>
