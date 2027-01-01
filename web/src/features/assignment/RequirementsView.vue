<script setup lang="ts">
import { dateLabel, type Requirements } from './api'
defineProps<{ value: Requirements }>()
</script>

<template>
  <div class="requirements">
    <h4>{{ value.title }}</h4>
    <p class="description">{{ value.description }}</p>
    <dl>
      <dt>截止时间</dt>
      <dd>
        {{ dateLabel(value.deadline, value.timezone) }} · {{ value.timezone }}
        <strong v-if="Date.parse(value.deadline) <= Date.now()">已截止</strong>
      </dd>
      <dt>文件要求</dt>
      <dd>{{ value.format.allowedExtensions.join('、') }} · 最多 {{ value.format.maxSizeBytes.toLocaleString() }} 字节</dd>
      <dt>评价维度</dt>
      <dd>
        <ol>
          <li v-for="(criterion, i) in value.criteria" :key="criterion.id ?? i">
            <b>{{ criterion.name }}</b>　{{ criterion.description }}
          </li>
        </ol>
      </dd>
    </dl>
  </div>
</template>

<style scoped>
h4 { font-size: 1.2rem; margin: .6rem 0; }
.description, li { white-space: pre-wrap; }
dl { display: grid; grid-template-columns: auto 1fr; gap: .8rem 1.2rem; }
dt { color: #496077; }
dd, ol { margin: 0; }
ol { padding-left: 1.2rem; }
strong { color: #aa381a; }
</style>
