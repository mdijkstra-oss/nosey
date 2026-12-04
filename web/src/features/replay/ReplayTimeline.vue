<script setup lang="ts">
import { useElementSize } from '@vueuse/core'
import { computed, useTemplateRef } from 'vue'
import { formatCount, formatDateTime, formatElapsed, shortId } from '../../shared/ui/format'
import StatusNotice from '../../shared/ui/StatusNotice.vue'
import { SPEEDS, type ReplayModel, type Speed } from './model'
import type { ReplayMsg } from './msg'
import { clamp, clusterMarkers, currentIndex, markerPoints } from './timeline'

const props = defineProps<{ model: Exclude<ReplayModel, { phase: 'idle' }> }>()
const emit = defineEmits<{ msg: [ReplayMsg]; exit: [] }>()

const MARKER_GAP_PX = 8

const track = useTemplateRef<HTMLElement>('track')
const { width: trackWidth } = useElementSize(track)

const ready = computed(() => (props.model.phase === 'ready' ? props.model : null))

// The model is a new object at each frame of the clock. These three keep their value from frame to frame, so the
// markers are calculated one time, and again only when the track gets a new width.
const items = computed(() => ready.value?.items)
const startMs = computed(() => ready.value?.player.startMs ?? 0)
const endMs = computed(() => ready.value?.player.endMs ?? 0)

const markers = computed(() => {
  if (items.value === undefined || trackWidth.value === 0) return []
  return clusterMarkers(markerPoints(items.value), { startMs: startMs.value, endMs: endMs.value }, { widthPx: trackWidth.value, minGapPx: MARKER_GAP_PX })
})

const current = computed(() => (ready.value === null ? -1 : currentIndex(ready.value.times, ready.value.player.positionMs)))

/** Playhead and track length, measured from the start of the track. */
const elapsedMs = computed(() => (ready.value === null ? 0 : ready.value.player.positionMs - startMs.value))
const spanMs = computed(() => endMs.value - startMs.value)
const progress = computed(() => elapsedMs.value / Math.max(spanMs.value, 1))

function positionAt(clientX: number): number {
  const r = ready.value
  const rect = track.value?.getBoundingClientRect()
  if (r === null || rect === undefined || rect.width === 0) return 0
  const ratio = clamp((clientX - rect.left) / rect.width, 0, 1)
  return r.player.startMs + ratio * spanMs.value
}

function onPointerDown(event: PointerEvent): void {
  if (ready.value === null || event.button !== 0) return
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  emit('msg', { type: 'ScrubStarted', positionMs: positionAt(event.clientX) })
}

function onPointerMove(event: PointerEvent): void {
  if (ready.value?.player.scrub) emit('msg', { type: 'ScrubMoved', positionMs: positionAt(event.clientX) })
}

function onPointerUp(event: PointerEvent): void {
  if (ready.value?.player.scrub) emit('msg', { type: 'ScrubEnded', positionMs: positionAt(event.clientX), now: performance.now() })
}

const KEY_DIRECTIONS: Partial<Record<string, number>> = { ArrowRight: 1, ArrowLeft: -1 }

function onKey(event: KeyboardEvent): void {
  const r = ready.value
  const direction = KEY_DIRECTIONS[event.key]
  if (r === null || direction === undefined) return
  event.preventDefault()
  const stepMs = event.shiftKey ? 10_000 : 1_000
  emit('msg', { type: 'Seeked', positionMs: r.player.positionMs + direction * stepMs, now: performance.now() })
}

function chooseSpeed(speed: Speed): void {
  emit('msg', { type: 'SpeedChosen', speed, now: performance.now() })
}

function togglePlay(): void {
  const r = ready.value
  if (r === null) return
  emit('msg', r.player.playing ? { type: 'PausePressed', now: performance.now() } : { type: 'PlayPressed', now: performance.now() })
}

function markerTitle(count: number, first: number): string {
  const event = ready.value?.items[first]
  if (event === undefined) return ''
  return count > 1 ? `${formatCount(count)} events from ${formatDateTime(event.at)}` : `${event.kind} ${event.path}`
}
</script>

<template>
  <section class="replay" aria-label="Session replay">
    <div class="bar">
      <span class="title">
        Replay <span class="mono">{{ shortId(model.session.session_id, 12) }}</span>
        <span class="started">{{ formatDateTime(model.session.started_at) }}</span>
      </span>
      <template v-if="ready">
        <button type="button" class="btn play" :aria-label="ready.player.playing ? 'Pause' : 'Play'" @click="togglePlay">
          {{ ready.player.playing ? '❚❚' : '▶' }}
        </button>
        <span class="speeds" role="group" aria-label="Speed">
          <button
            v-for="speed in SPEEDS"
            :key="speed"
            type="button"
            class="btn speed"
            :aria-pressed="ready.player.speed === speed"
            @click="chooseSpeed(speed)"
          >
            {{ speed }}×
          </button>
        </span>
        <span class="clock mono" aria-live="off">
          {{ formatElapsed(elapsedMs) }}
          <span class="total">/ {{ formatElapsed(spanMs) }}</span>
        </span>
        <span class="count">{{ formatCount(current + 1) }} / {{ formatCount(ready.items.length) }} events</span>
      </template>
      <button type="button" class="btn exit" @click="emit('exit')">Exit replay</button>
    </div>

    <div
      ref="track"
      class="track"
      :class="{ scrubbing: ready?.player.scrub }"
      role="slider"
      tabindex="0"
      aria-label="Playhead"
      :aria-valuemin="0"
      :aria-valuemax="spanMs"
      :aria-valuenow="elapsedMs"
      :aria-valuetext="ready ? formatElapsed(elapsedMs) : undefined"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
      @keydown="onKey"
    >
      <div class="rail" />
      <div class="played" :style="{ width: `${progress * 100}%` }" />
      <span
        v-for="marker in markers"
        :key="marker.firstIndex"
        class="marker"
        :class="{
          cluster: marker.count > 1,
          passed: marker.firstIndex <= current,
          current: current >= marker.firstIndex && current <= marker.lastIndex,
          sensitive: marker.sensitive,
        }"
        :style="{ left: `${marker.offset * 100}%` }"
        :title="markerTitle(marker.count, marker.firstIndex)"
      >
        <template v-if="marker.count > 1">{{ formatCount(marker.count) }}</template>
      </span>
      <div v-if="ready" class="playhead" :style="{ left: `${progress * 100}%` }" />
    </div>

    <StatusNotice v-if="model.phase === 'loading'">Loading {{ formatCount(model.items.length) }} events…</StatusNotice>
    <StatusNotice v-else-if="model.phase === 'failed'" tone="error" action="Retry" @action="emit('msg', { type: 'RetryRequested' })">
      {{ model.error }}
    </StatusNotice>
  </section>
</template>

<style scoped>
.replay {
  flex: none;
  border-bottom: 1px solid var(--border-strong);
  background: var(--panel);
}

.bar {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
}

.title {
  color: var(--text-strong);
  font-weight: 600;
}

.started {
  margin-left: 6px;
  color: var(--muted);
  font-weight: 400;
}

.play {
  width: 34px;
  justify-content: center;
  font-size: 11px;
}

.speeds {
  display: inline-flex;
  gap: 2px;
}

.speed {
  padding: 0 7px;
  font-family: var(--mono);
  font-size: 11px;
}

.clock {
  color: var(--text-strong);
}

.total,
.count {
  color: var(--muted);
}

.exit {
  margin-left: auto;
}

.track {
  position: relative;
  height: 40px;
  margin: 0 20px 6px;
  cursor: pointer;
  touch-action: none;
  user-select: none;
}

.track:focus-visible {
  outline: 2px solid var(--accent);
}

.rail,
.played {
  position: absolute;
  top: 26px;
  left: 0;
  height: 4px;
  border-radius: 2px;
}

.rail {
  right: 0;
  background: var(--border-strong);
}

.played {
  background: var(--accent);
  opacity: 0.55;
}

.marker {
  position: absolute;
  top: 8px;
  width: 4px;
  height: 14px;
  margin-left: -2px;
  border-radius: 2px;
  background: var(--faint);
}

.marker.passed {
  background: var(--nav);
}

.marker.sensitive {
  background: var(--warn);
}

.marker.cluster {
  width: auto;
  min-width: 16px;
  height: 14px;
  margin-left: -8px;
  padding: 0 3px;
  color: var(--bg);
  font: 700 9px/14px var(--mono);
  text-align: center;
}

.marker.current {
  outline: 2px solid var(--text-strong);
  outline-offset: 1px;
}

.playhead {
  position: absolute;
  top: 2px;
  bottom: 0;
  width: 2px;
  margin-left: -1px;
  background: var(--text-strong);
  pointer-events: none;
}

.playhead::before {
  position: absolute;
  top: -2px;
  left: -4px;
  border: 5px solid transparent;
  border-top-color: var(--text-strong);
  content: '';
}

.scrubbing {
  cursor: grabbing;
}
</style>
