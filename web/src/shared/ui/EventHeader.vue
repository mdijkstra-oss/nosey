<template>
  <div class="header" role="row">
    <span />
    <span role="columnheader">Time</span>
    <span role="columnheader">Type</span>
    <span role="columnheader">Session</span>
    <span role="columnheader">Domain</span>
    <span role="columnheader">Path</span>
    <span role="columnheader" title="Sensitive">⚠</span>
  </div>
</template>

<style scoped>
.header {
  position: sticky;
  top: 0;
  z-index: 1;
  display: grid;
  grid-template-columns: var(--event-columns, 16px 104px 52px 76px minmax(120px, 200px) 1fr 24px);
  height: 26px;
  align-items: center;
  padding: 0 8px;
  border-bottom: 1px solid var(--border-strong);
  background: var(--panel);
  color: var(--muted);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}
</style>
