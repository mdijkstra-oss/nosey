<script setup lang="ts">
import { computed } from 'vue'
import { hasFilters, selections, type FacetSelection, type Filters } from '../shared/api/filters'
import { shortId } from '../shared/ui/format'

const props = defineProps<{ filters: Filters; locked: boolean }>()
const emit = defineEmits<{ remove: [FacetSelection]; clear: [] }>()

const chips = computed(() => selections(props.filters))

function text(selection: FacetSelection): string {
  switch (selection.facet) {
    case 'session_id':
      return shortId(selection.value, 12)
    case 'is_sensitive':
      return String(selection.value)
    default:
      return selection.value
  }
}
</script>

<template>
  <div class="filters" role="search" aria-label="Active filters">
    <span class="prompt mono" aria-hidden="true">›</span>
    <span v-if="chips.length === 0" class="placeholder">All events</span>
    <span v-for="chip in chips" :key="`${chip.facet}:${String(chip.value)}`" class="chip mono">
      <span class="key">{{ chip.facet }}:</span>{{ text(chip) }}
      <button
        v-if="!locked"
        type="button"
        class="remove"
        :aria-label="`Remove filter ${chip.facet} ${String(chip.value)}`"
        @click="emit('remove', chip)"
      >
        ×
      </button>
    </span>
    <button v-if="!locked && hasFilters(filters)" type="button" class="btn btn-ghost clear" @click="emit('clear')">Clear</button>
  </div>
</template>

<style scoped>
.filters {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-height: 30px;
  padding: 2px 8px;
  border: 1px solid var(--border-strong);
  border-radius: 4px;
  background: var(--bg);
}

.prompt {
  color: var(--accent);
}

.placeholder {
  color: var(--faint);
}

.chip {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 22px;
  padding: 0 4px 0 7px;
  border-radius: 3px;
  background: var(--accent-soft);
  color: var(--text-strong);
  font-size: 11.5px;
}

.key {
  color: var(--accent);
}

.remove {
  width: 18px;
  height: 18px;
  border: 0;
  border-radius: 2px;
  background: none;
  color: var(--muted);
  cursor: pointer;
}

.remove:hover {
  color: var(--text-strong);
}

.clear {
  margin-left: auto;
  height: 22px;
  color: var(--muted);
}
</style>
