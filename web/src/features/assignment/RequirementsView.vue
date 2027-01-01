<script setup lang="ts">
import type { Requirements } from './api'
function deadlineLabel(iso: string, zone: string) {
  const date = new Date(iso)
  if (!Number.isFinite(date.getTime())) return '待定'
  const options: Intl.DateTimeFormatOptions = {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
  }
  try {
    const local = Intl.DateTimeFormat().resolvedOptions().timeZone
    return date.toLocaleString('zh-CN', {
      ...options,
      timeZone: zone,
      timeZoneName: zone === local ? undefined : 'shortOffset',
    })
  } catch {
    return date.toLocaleString('zh-CN', { ...options, timeZone: 'UTC' }) + ' UTC'
  }
}

function fileLimit(bytes: number) {
  if (bytes > 0 && bytes % 1048576 === 0) return (bytes / 1048576) + ' MiB'
  if (bytes > 0 && bytes % 1024 === 0) return (bytes / 1024) + ' KiB'
  return bytes.toLocaleString() + ' 字节'
}
defineProps<{ value: Requirements; summary?: string | null }>()
</script>

<template>
  <div class="requirements">
    <h4>{{ value.title }}</h4>
    <slot />
    <dl>
      <div>
        <dt>截止时间</dt>
        <dd>
          <time :datetime="value.deadline">{{ deadlineLabel(value.deadline, value.timezone) }}</time>
          <strong v-if="Date.parse(value.deadline) <= Date.now()">已截止</strong>
        </dd>
      </div>
      <div>
        <dt>文件要求</dt>
        <dd>{{ value.format.allowedExtensions.join('、').toUpperCase() }}，最多 {{ fileLimit(value.format.maxSizeBytes) }}</dd>
      </div>
    </dl>
    <p v-if="summary" class="change"><b>更正摘要</b> {{ summary }}</p>
    <h5>作业说明</h5>
    <p class="description">{{ value.description }}</p>
    <h5>评价维度</h5>
    <ol>
      <li v-for="(criterion, i) in value.criteria" :key="criterion.id ?? i">
        <b>{{ criterion.name }}</b><span>{{ criterion.description }}</span>
      </li>
    </ol>
  </div>
</template>

<style scoped>
.requirements { color: var(--ink); overflow-wrap: anywhere; }
h4 { margin: 0 0 6px; font-size: 24px; line-height: 1.4; }
h5 { margin: 22px 0 8px; font-size: 16px; }
dl { display: grid; gap: 8px; margin: 16px 0; font-size: 14px; }
dl > div { display: grid; grid-template-columns: 4em minmax(0, 1fr); gap: 16px; }
dt, li::marker, .change b { color: var(--muted); }
dd { display: flex; flex-wrap: wrap; gap: 4px 10px; margin: 0; }
strong { color: var(--danger); }
.description, li span, .change { white-space: pre-wrap; }
.description, .change, ol { margin: 0; line-height: 1.7; }
.change { font-size: 14px; }
.change b { margin-right: 12px; font-weight: 400; }
ol { padding-left: 1.4em; }
li + li { margin-top: 6px; }
li b { margin-right: 10px; font-weight: 550; }
</style>
