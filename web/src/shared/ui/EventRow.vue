<script setup lang="ts">
import { computed } from 'vue'
import type { AuditEvent } from '@nosey/api'
import { formatClock, formatDateTime, shortId } from './format'

const props = defineProps<{
  event: AuditEvent
  highlighted?: boolean
  /** The row arrived while the list was open. */
  fresh?: boolean
}>()

const formSummary = computed(() => {
  if (props.event.kind !== 'form_submitted') return ''
  const form = props.event.form
  return `${form.method.toUpperCase()} · ${String(form.field_count)} fields`
})
</script>

<template>
  <div class="row" :class="{ highlighted, fresh, sensitive: event.is_sensitive }" role="row" :aria-current="highlighted ? 'true' : undefined">
    <span class="cell marker" aria-hidden="true">{{ highlighted ? '▶' : '' }}</span>
    <span class="cell mono time" :title="formatDateTime(event.occurred_at)">{{ formatClock(event.occurred_at) }}</span>
    <span class="cell">
      <span class="kind" :class="event.kind">{{ event.kind === 'navigation' ? 'nav' : 'form' }}</span>
    </span>
    <span class="cell mono session" :title="event.session_id">{{ shortId(event.session_id) }}</span>
    <span class="cell host" :title="event.host">{{ event.host }}</span>
    <span class="cell mono path" :title="event.url">
      {{ event.path }}<span v-if="formSummary" class="form-summary">{{ formSummary }}</span>
    </span>
    <span class="cell flag" :title="event.is_sensitive ? 'Sensitive path' : undefined">{{ event.is_sensitive ? '⚠' : '' }}</span>
  </div>
</template>

<style scoped>
.row {
  display: grid;
  grid-template-columns: var(--event-columns, 16px 104px 52px 76px minmax(120px, 200px) 1fr 24px);
  align-items: center;
  height: var(--row-height);
  padding: 0 8px;
  border-bottom: 1px solid var(--border);
  font-size: 12px;
  white-space: nowrap;
}

.row:hover {
  background: var(--row-hover);
}

/* The animation runs one time, when the row gets into the page. */
.row.fresh {
  animation: arrive 2s ease-out;
}

@keyframes arrive {
  from {
    background: var(--accent-soft);
    box-shadow: inset 2px 0 0 var(--accent);
  }
}

@media (prefers-reduced-motion: reduce) {
  .row.fresh {
    animation: none;
  }
}

.row.highlighted {
  background: var(--accent-soft);
  box-shadow: inset 2px 0 0 var(--accent);
}

.cell {
  overflow: hidden;
  text-overflow: ellipsis;
  padding-right: 10px;
}

.marker {
  padding-right: 0;
  color: var(--accent);
  font-size: 10px;
}

.time {
  color: var(--muted);
}

.kind {
  display: inline-block;
  min-width: 38px;
  padding: 0 5px;
  border-radius: 3px;
  font: 600 10.5px/16px var(--mono);
  text-align: center;
}

.kind.navigation {
  background: rgb(95 179 249 / 14%);
  color: var(--nav);
}

.kind.form_submitted {
  background: rgb(197 140 242 / 14%);
  color: var(--form);
}

.session {
  color: var(--faint);
}

.path {
  color: var(--text-strong);
}

.form-summary {
  margin-left: 10px;
  color: var(--muted);
}

.flag {
  color: var(--warn);
  text-align: center;
}
</style>
