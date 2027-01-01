<script setup lang="ts">
import { computed, ref } from 'vue'
import { type Assignment, type Requirements, type Revision } from './api'
import RequirementsView from './RequirementsView.vue'

const props = defineProps<{
  original: Assignment | null
  latest: Assignment | null
  fields: string[]
  busy: boolean
}>()
const emit = defineEmits<{
  save: [draft: Requirements]
  revise: [change: Revision]
  publish: []
  cancel: []
  rebase: []
}>()

const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
const base = props.original
const published = base?.status === 'published'
const title = ref(base?.title ?? '')
const description = ref(base?.description ?? '')
const supportedExtensions = ['pdf', 'txt']
const extensions = ref(base?.format.allowedExtensions ?? ['pdf'])
const invalidFormats = computed(() => extensions.value.some((ext, i) =>
  !supportedExtensions.includes(ext) || extensions.value.indexOf(ext) !== i))
const limit = ref<number | string>(base?.format.maxSizeBytes ?? 10485760)
const summary = ref('')
const criteria = ref(base?.criteria.map(({ name, description }) => ({ name, description })) ??
  [{ name: '', description: '' }])

// 输入框按设备时区显示。未改动的截止时间原样传回，保留服务端精度和作业显示时区。
function localInput(value?: string) {
  if (!value || !Number.isFinite(Date.parse(value))) return ''
  const d = new Date(value)
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
}
const deadline = ref(localInput(base?.deadline))
const timezone = ref(base?.timezone || zone)
const data = computed<Requirements>(() => ({
  title: title.value, description: description.value,
  format: {
    allowedExtensions: extensions.value,
    maxSizeBytes: Number(limit.value),
  },
  deadline: props.original && deadline.value === localInput(props.original.deadline) ? props.original.deadline :
    deadline.value ? new Date(deadline.value).toISOString() : '',
  timezone: timezone.value,
  criteria: criteria.value,
}))
const initial = ref(JSON.stringify(data.value))
const dirty = computed(() => JSON.stringify(data.value) !== initial.value)

function rebase() {
  const latest = props.latest
  if (!latest) return
  const before = JSON.parse(initial.value) as Requirements
  const now = data.value
  const next: Requirements = {
    title: latest.title, description: latest.description, format: latest.format,
    deadline: latest.deadline, timezone: latest.timezone,
    criteria: latest.criteria.map(({ name, description }) => ({ name, description })),
  }
  if (now.title === before.title) title.value = next.title
  if (now.description === before.description) description.value = next.description
  if (now.deadline === before.deadline) deadline.value = localInput(next.deadline)
  if (now.timezone === before.timezone) timezone.value = next.timezone
  if (now.format.maxSizeBytes === before.format.maxSizeBytes) limit.value = next.format.maxSizeBytes
  if (JSON.stringify(now.format.allowedExtensions) === JSON.stringify(before.format.allowedExtensions)) {
    extensions.value = next.format.allowedExtensions
  }
  if (JSON.stringify(now.criteria) === JSON.stringify(before.criteria)) criteria.value = next.criteria
  initial.value = JSON.stringify(next)
  emit('rebase')
}

function submit() {
  if (props.latest || props.busy || invalidFormats.value || (published && !extensions.value.length)) return
  if (!published || !base) {
    emit('save', data.value)
    return
  }
  // 只更正改过的字段。冲突时由教师对照新版后手动确认。
  const change: Revision = { baseVersion: props.original!.currentVersionNo, summary: summary.value }
  const before = JSON.parse(initial.value) as Requirements
  for (const key of Object.keys(before) as (keyof Requirements)[]) {
    if (JSON.stringify(data.value[key]) !== JSON.stringify(before[key])) {
      Object.assign(change, { [key]: data.value[key] })
    }
  }
  emit('revise', change)
}
</script>

<template>
  <form @submit.prevent="submit">
    <h4>{{ published ? '更正要求 · V' + original?.currentVersionNo : base ? '编辑草稿' : '新建作业' }}</h4>
    <aside v-if="latest">
      <b v-if="latest.status === 'draft'">最新草稿如下，你的输入已保留</b>
      <b v-else>当前为 V{{ latest.currentVersionNo }}，你的输入已保留</b>
      <RequirementsView :value="latest" />
      <button v-if="!published && latest.status === 'published'" type="button" :disabled="busy" @click="emit('rebase')">
        放弃本地输入，查看已发布作业
      </button>
      <button v-else type="button" :disabled="busy" @click="rebase">已核对，以新版为基准</button>
    </aside>
    <fieldset :disabled="busy">
      <label>作业标题<input v-model="title" :aria-invalid="fields.includes('title')" /></label>
      <label>作业说明<textarea v-model="description" rows="4" :aria-invalid="fields.includes('description')" /></label>
      <div class="pair">
        <fieldset class="formats" :aria-invalid="invalidFormats || fields.includes('format.allowedExtensions')">
          <legend>允许格式（可多选）</legend>
          <label v-for="ext in supportedExtensions" :key="ext">
            <input v-model="extensions" type="checkbox" :value="ext" />{{ ext.toUpperCase() }}
          </label>
        </fieldset>
        <label>文件上限（字节）
          <input v-model="limit" type="number" step="1" :aria-invalid="fields.includes('format.maxSizeBytes')" />
        </label>
      </div>
      <div v-if="invalidFormats" role="alert">
        原格式含不支持或重复的选项，请核对后再提交。
        <button type="button" @click="extensions = supportedExtensions.filter(ext => extensions.includes(ext))">清除无效格式</button>
      </div>
      <small v-else-if="!extensions.length">发布或更正前请至少选择一种格式。</small>
      <label>截止时间（{{ zone }}）
        <input v-model="deadline" type="datetime-local" step="1" :aria-invalid="fields.includes('deadline')" />
      </label>
      <label>作业显示时区
        <input v-model.trim="timezone" placeholder="Asia/Shanghai" :aria-invalid="fields.includes('timezone')" />
      </label>
      <b>评价维度</b>
      <div v-for="(c, i) in criteria" :key="i" class="pair">
        <label>维度 {{ i + 1 }} 名称
          <input v-model="c.name" :aria-invalid="fields.includes(`criteria[${i}].name`)" />
        </label>
        <label>维度 {{ i + 1 }} 说明
          <input v-model="c.description" :aria-invalid="fields.includes(`criteria[${i}].description`)" />
        </label>
        <button type="button" :aria-label="'移除维度 ' + (i + 1)" @click="criteria.splice(i, 1)">移除</button>
      </div>
      <button type="button" @click="criteria.push({ name: '', description: '' })">添加维度</button>
      <label v-if="published">更正摘要（学生可见）
        <input v-model="summary" :aria-invalid="fields.includes('summary')" />
      </label>
      <small v-else>保存后仅有管理权限的教师可见。发布后本班成员即可查看。</small>
      <div class="actions">
        <button class="primary" type="submit" :disabled="!!latest || invalidFormats || (published && !extensions.length)">{{ published ? '确认更正' : '保存草稿' }}</button>
        <button v-if="base && !published" type="button" :disabled="dirty || !!latest || invalidFormats || !extensions.length" @click="emit('publish')">发布作业</button>
        <button type="button" @click="emit('cancel')">取消</button>
      </div>
      <small v-if="base && !published && dirty">修改后请先保存草稿，再发布。</small>
    </fieldset>
  </form>
</template>

<style scoped>
form { max-width: none; }
h4 { margin: 0; }
fieldset { display: grid; gap: .9rem; margin: 0; padding: 0; border: 0; min-width: 0; }
.pair, .actions { display: flex; gap: .6rem; align-items: end; flex-wrap: wrap; }
.pair label { flex: 1 1 12rem; min-width: 0; }
.formats { display: flex; flex: 1 1 12rem; }
.formats label { display: flex; flex: none; align-items: center; padding: .55rem 0; }
input, textarea { min-width: 0; box-sizing: border-box; padding: .55rem; border: 1px solid #96aabc; border-radius: .35rem; font: inherit; }
[aria-invalid=true] { border-color: #ac3127; box-shadow: 0 0 0 1px #ac3127; }
aside { background: #fff8df; padding: 1rem; }
</style>
