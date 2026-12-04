<script setup lang="ts">
import { computed } from 'vue'
import type { Facets } from '@nosey/api'
import type { FacetSelection, Filters } from '../../shared/api/filters'
import { formatCount } from '../../shared/ui/format'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import { facetGroups } from './groups'

const props = defineProps<{
  facets: Facets | null
  status: 'loading' | 'ready' | 'failed'
  error: string | null
  filters: Filters
  disabled: boolean
}>()
const emit = defineEmits<{ toggle: [FacetSelection] }>()

const groups = computed(() => facetGroups(props.facets, props.filters))
</script>

<template>
  <section class="facets" aria-labelledby="facets-title" :aria-busy="status === 'loading'">
    <h2 id="facets-title" class="section-title">Facets</h2>
    <StatusNotice v-if="status === 'failed'" tone="error">{{ error }}</StatusNotice>
    <fieldset v-for="group in groups" :key="group.key" class="group" :disabled="disabled">
      <legend class="legend">{{ group.title }}</legend>
      <label v-for="option in group.options" :key="String(option.selection.value)" class="option" :class="{ checked: option.checked }">
        <input type="checkbox" :checked="option.checked" @change="emit('toggle', option.selection)" />
        <span class="value" :class="{ mono: group.key !== 'kind' && group.key !== 'is_sensitive' }" :title="option.label">
          {{ option.label }}
        </span>
        <span class="count mono">{{ formatCount(option.count) }}</span>
      </label>
      <p v-if="group.options.length === 0" class="empty">—</p>
    </fieldset>
  </section>
</template>

<style scoped>
.group {
  margin: 0;
  padding: 0 6px 8px;
  border: 0;
  border-top: 1px solid var(--border);
}

.group:disabled {
  opacity: 0.55;
}

.legend {
  padding: 8px 6px 4px;
  color: var(--text-strong);
  font-size: 12px;
  font-weight: 600;
}

.option {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 22px;
  padding: 0 6px;
  border-radius: 3px;
  cursor: pointer;
  font-size: 12px;
}

.option:hover {
  background: var(--row-hover);
}

.option input {
  margin: 0;
  accent-color: var(--accent);
}

.value {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.checked .value {
  color: var(--text-strong);
}

.count {
  color: var(--muted);
  font-size: 11px;
}

.empty {
  margin: 0;
  padding: 0 6px;
  color: var(--faint);
}
</style>
