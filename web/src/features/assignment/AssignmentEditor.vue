<script setup lang="ts">
import { ArrowUp, ArrowDown, GripVertical, Plus, Trash2, Save, Send } from '@lucide/vue'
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
// 原始值始终以字节保存。切换单位仅调整显示，编辑 MiB 后才换算为整字节。
const mib = 1024 * 1024
const limitUnit = ref(Number.isInteger(Number(limit.value) * 100 / mib) ? 'MiB' : 'bytes')
const displayedLimit = computed<number | string>({
  get: () => limit.value === '' || limitUnit.value === 'bytes' ? limit.value : Number(limit.value) / mib,
  set: value => {
    limit.value = value === '' || limitUnit.value === 'bytes' ? value : Math.round(Number(value) * mib)
  },
})
const summary = ref('')
const criteria = ref(base?.criteria.map(({ name, description }) => ({ name, description })) ??
  [{ name: '', description: '' }])

// 仅在编辑器内分配稳定标识，避免排序时输入框错位或将界面字段写入草稿。
const rowIds = new WeakMap<object, number>()
let serial = 0
function rowKey(row: object) {
  if (!rowIds.has(row)) rowIds.set(row, ++serial)
  return rowIds.get(row)!
}

const dragged = ref<number | null>(null)
const target = ref<number | null>(null)
const announcement = ref('')
function startDrag(event: DragEvent, index: number) {
  if (props.busy || !event.dataTransfer) return
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', String(index + 1))
  dragged.value = index
}
function endDrag() {
  dragged.value = target.value = null
}
function move(from: number | null, to: number) {
  endDrag()
  if (props.busy || from === null || from === to || to < 0 || to >= criteria.value.length) return
  const row = criteria.value[from]
  if (!row) return
  criteria.value.splice(from, 1)
  criteria.value.splice(to, 0, row)
  announcement.value = (row.name || '维度 ' + (from + 1)) + ' 已移至第 ' + (to + 1) + ' 位'
}

// 输入框按设备时区显示。未改动的截止时间原样传回，保留服务端精度和截止时间显示时区。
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
  <form class="assignment-editor" @submit.prevent="submit">
    <h4>{{ published ? '更正作业要求 - V' + original?.currentVersionNo : base ? '编辑草稿' : '新建作业' }}</h4>
    <aside v-if="latest">
      <b v-if="latest.status === 'draft'">草稿已更新，请核对改动。</b>
      <b v-else>已发布，请核对改动。</b>
      <RequirementsView :value="latest" />
      <button v-if="!published && latest.status === 'published'" type="button" :disabled="busy" @click="emit('rebase')">
        放弃修改，查看已发布作业
      </button>
      <button v-else type="button" :disabled="busy" @click="rebase">保留我的修改，继续编辑新版</button>
    </aside>
    <fieldset :disabled="busy">
      <section class="editor-section">
        <label>作业标题<input v-model="title" :aria-invalid="fields.includes('title')" /></label>
        <label>作业说明<textarea v-model="description" rows="4" :aria-invalid="fields.includes('description')" /></label>
      </section>
      <section class="editor-section submission">
        <h5>提交要求</h5>
        <label>截止时间（{{ zone }}）
          <input v-model="deadline" type="datetime-local" step="1" :aria-invalid="fields.includes('deadline')" />
        </label>
        <div class="pair">
          <fieldset class="formats" :aria-invalid="invalidFormats || fields.includes('format.allowedExtensions')">
            <legend>文件格式</legend>
            <label v-for="ext in supportedExtensions" :key="ext">
              <input v-model="extensions" type="checkbox" :value="ext" />{{ ext.toUpperCase() }}
            </label>
          </fieldset>
          <div class="size-field">
            <label>文件大小上限
              <input v-model="displayedLimit" type="number" min="0" :step="limitUnit === 'bytes' ? 1 : 'any'"
                     :aria-invalid="fields.includes('format.maxSizeBytes')" />
            </label>
            <select v-model="limitUnit" aria-label="文件大小单位">
              <option value="MiB">MiB</option>
              <option value="bytes">字节</option>
            </select>
          </div>
        </div>
        <div v-if="invalidFormats" role="alert">
          请移除重复或不支持的格式。
          <button type="button" @click="extensions = supportedExtensions.filter(ext => extensions.includes(ext))">清除无效格式</button>
        </div>
        <small v-else-if="!extensions.length">请至少选择一种文件格式。</small>
        <details class="advanced" :open="fields.includes('timezone')">
          <summary>高级设置</summary>
          <label>截止时间显示时区
            <input v-model.trim="timezone" placeholder="Asia/Shanghai" :aria-invalid="fields.includes('timezone')" />
          </label>
        </details>
      </section>
      <section class="editor-section rubric">
        <h5>评价维度</h5>
        <div v-if="criteria.length" class="column-labels" aria-hidden="true">
          <span>名称</span><span>说明</span>
        </div>
        <TransitionGroup name="criterion" tag="div" class="criteria">
          <div v-for="(c, i) in criteria" :key="rowKey(c)" class="pair criterion"
               :class="{ destination: target === i && dragged !== i }"
               @dragover.prevent="target = dragged === null ? null : i" @drop.prevent="move(dragged, i)">
            <span class="grip" aria-hidden="true" title="拖动排序" :draggable="!busy"
                  @dragstart="startDrag($event, i)" @dragend="endDrag"><GripVertical :size="18" aria-hidden="true" /></span>
            <label><span class="sr-only">维度 {{ i + 1 }} 名称</span>
              <input placeholder="维度名称" v-model="c.name" :aria-invalid="fields.includes(`criteria[${i}].name`)" />
            </label>
            <label><span class="sr-only">维度 {{ i + 1 }} 说明</span>
              <input placeholder="维度说明" v-model="c.description" :aria-invalid="fields.includes(`criteria[${i}].description`)" />
            </label>
            <div class="actions">
              <button type="button" title="上移" :aria-label="'上移维度 ' + (i + 1)" :aria-disabled="i === 0" @click="move(i, i - 1)"><ArrowUp :size="16" aria-hidden="true" /></button>
              <button type="button" title="下移" :aria-label="'下移维度 ' + (i + 1)" :aria-disabled="i === criteria.length - 1" @click="move(i, i + 1)"><ArrowDown :size="16" aria-hidden="true" /></button>
              <button type="button" title="移除" :aria-label="'移除维度 ' + (i + 1)" @click="criteria.splice(i, 1)"><Trash2 :size="16" aria-hidden="true" /></button>
            </div>
          </div>
        </TransitionGroup>
        <span role="status" class="sr-only">{{ announcement }}</span>
        <button type="button" @click="criteria.push({ name: '', description: '' })"><Plus :size="16" aria-hidden="true" />添加维度</button>
      </section>
      <label v-if="published">更正摘要（学生可见）
        <input v-model="summary" :aria-invalid="fields.includes('summary')" />
      </label>
      <small v-else-if="base && dirty">请先保存修改再发布。</small>
      <small v-else>发布后本班学生可见。</small>
      <div class="actions">
        <button class="primary" type="submit" :disabled="!!latest || invalidFormats || (published && !extensions.length)"><Save :size="16" aria-hidden="true" />{{ published ? '确认更正' : '保存草稿' }}</button>
        <button v-if="base && !published" type="button" :disabled="dirty || !!latest || invalidFormats || !extensions.length" @click="emit('publish')"><Send :size="16" aria-hidden="true" />发布作业</button>
        <button type="button" @click="emit('cancel')">取消</button>
      </div>
    </fieldset>
  </form>
</template>

<style scoped>
form { color: var(--ink); }
h4 { margin: 0 0 1.25rem; font-size: 1.2rem; font-weight: 600; }
fieldset { display: grid; gap: 1rem; margin: 0; padding: 0; border: 0; min-width: 0; }
label { display: grid; gap: .35rem; min-width: 0; }
small { color: var(--muted); }
.pair, .actions { display: flex; gap: .75rem; align-items: end; flex-wrap: wrap; }
h5 { font-size: 1.02rem; margin: 0; }
.editor-section { display: grid; gap: .95rem; min-width: 0; }
.editor-section + .editor-section { padding-top: 1.3rem; border-top: 1px solid var(--rule); }
.size-field { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: end; gap: .5rem; flex: 1 1 14rem; min-width: 0; }
.size-field select { width: auto; }
.advanced summary { color: var(--accent); cursor: pointer; width: fit-content; }
.advanced label { margin-top: .65rem; }
.rubric { container-type: inline-size; gap: .55rem; }
.rubric > button { justify-self: start; }
.column-labels, .rubric .criterion {
  display: grid;
  grid-template-columns: 1.5rem minmax(0, 1fr) minmax(0, 1.8fr) 7rem;
  gap: .6rem;
  align-items: center;
}
.column-labels { color: var(--muted); font-size: .9rem; }
.column-labels span:first-child { grid-column: 2; }
.formats { display: flex; flex: 1 1 13rem; }
.formats legend { padding: 0; }
.formats label { display: flex; flex: none; align-items: center; padding: .55rem 0; cursor: pointer; }
input, textarea { width: 100%; min-width: 0; }
textarea { resize: vertical; }
[aria-invalid=true] { border-color: var(--danger); box-shadow: 0 0 0 1px var(--danger); }
aside { background: var(--wash); padding: 1rem; border-left: 3px solid var(--accent); margin-bottom: 1.25rem; }
.criterion .actions { gap: .25rem; }
.criterion .actions button { padding: 0; width: 2.1rem; height: 2.1rem; min-height: 0; justify-content: center; }
.criterion button[title="移除"]:hover { color: var(--danger); }
fieldset > .actions { border-top: 1px solid var(--rule); padding-top: 1rem; }
.formats input[type="checkbox"] { width: 1rem; height: 1rem; margin: 0 .4rem 0 0; accent-color: var(--accent); }
.criterion { padding: .25rem 0; }
.grip { display: inline-flex; padding: .65rem .1rem; cursor: grab; color: var(--muted); font-size: 1.3rem; user-select: none; }
.grip:active { cursor: grabbing; }
.destination { background: var(--wash); box-shadow: inset 3px 0 var(--accent); }
.criterion [aria-disabled="true"] { opacity: .5; cursor: default; }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
@container (max-width: 34rem) {
  .column-labels { display: none; }
  .rubric .criterion { grid-template-columns: auto minmax(0, 1fr); padding: .75rem 0; border-top: 1px solid var(--rule); }
  .criterion .grip { grid-row: 1 / 3; align-self: center; }
  .criterion .actions { grid-column: 2; }
}
@media (prefers-reduced-motion: no-preference) {
  .criterion-move { transition: transform 160ms var(--ease); }
  .criterion-enter-active, .criterion-leave-active { transition: opacity 120ms var(--ease); }
  .criterion-enter-from, .criterion-leave-to { opacity: 0; }
}
</style>
