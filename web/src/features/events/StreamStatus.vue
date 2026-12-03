<script setup lang="ts">
import { computed } from 'vue'
import type { StreamState } from './model'

const props = defineProps<{ state: StreamState }>()
const emit = defineEmits<{ restart: [] }>()

const label = computed(() => {
  switch (props.state) {
    case 'live':
      return 'Live'
    case 'connecting':
      return 'Connecting'
    case 'reconnecting':
      return 'Reconnecting'
    case 'offline':
      return 'Offline'
    case 'closed':
      return 'Paused'
  }
})
</script>

<template>
  <span class="status" :class="state" role="status">
    <span class="dot" aria-hidden="true" />{{ label }}
    <button v-if="state === 'offline'" type="button" class="btn btn-ghost" @click="emit('restart')">Reconnect</button>
  </span>
</template>

<style scoped>
.status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 12px;
}

.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--faint);
}

.live .dot {
  background: var(--live);
  box-shadow: 0 0 0 3px rgb(63 207 142 / 18%);
}

.connecting .dot,
.reconnecting .dot {
  background: var(--warn);
}

.offline .dot {
  background: var(--danger);
}
</style>
