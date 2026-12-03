<script setup lang="ts">
defineProps<{
  tone?: 'info' | 'error'
  action?: string
}>()
const emit = defineEmits<{ action: [] }>()
</script>

<template>
  <div class="notice" :class="tone ?? 'info'" :role="tone === 'error' ? 'alert' : 'status'">
    <slot />
    <button v-if="action" type="button" class="btn" @click="emit('action')">{{ action }}</button>
  </div>
</template>

<style scoped>
.notice {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  color: var(--muted);
  font-size: 12px;
}

.notice.error {
  color: var(--danger);
}
</style>
