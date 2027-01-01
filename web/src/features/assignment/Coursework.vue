<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ApiError, type CourseRole } from '../session/api'
import { assignments, dateLabel, type Assignment, type Requirements, type Revision, type Summary, type Version } from './api'
import AssignmentEditor from './AssignmentEditor.vue'
import RequirementsView from './RequirementsView.vue'

const props = defineProps<{ courses: CourseRole[] }>()
const emit = defineEmits<{ sessionExpired: [] }>()
const courseId = ref<number>()
const course = computed(() => props.courses.find(c => c.courseId === courseId.value))
const teacher = computed(() => course.value?.role === 'teacher')
const canManage = computed(() => teacher.value && course.value?.canManageAssignments === true)
const list = ref<Summary[]>([])
const visibleList = computed(() => canManage.value ? list.value : list.value.filter(a => a.currentVersionNo > 0))
const current = ref<Assignment | null>(null)
const latest = ref<Assignment | null>(null)
const versions = ref<Version[] | null>(null)
const editRequested = ref(false)
const editing = computed(() => canManage.value && (editRequested.value || current.value?.status === 'draft'))
const busy = ref(false)
const error = ref('')
const fields = ref<string[]>([])
const notice = ref('')
const editorKey = ref(0)
const roles = { student: '学生', teacher: '教师', ta: '助教' }
const labels: Record<string, string> = {
  title: '作业标题', description: '作业说明', timezone: '时区', deadline: '截止时间须晚于当前时间',
  'format.maxSizeBytes': '文件上限须为正整数', 'format.allowedExtensions': '请选择 PDF、TXT 或两者，不能重复',
  criteria: '至少一个评价维度', summary: '更正摘要',
}
function label(key: string) {
  const match = /^criteria\[(\d+)\]\.(name|description)$/.exec(key)
  return match ? `维度 ${Number(match[1]) + 1} 的${match[2] === 'name' ? '名称' : '说明'}` : labels[key] ?? key
}

let request: AbortController | undefined
async function run(action: (signal: AbortSignal) => Promise<void>) {
  request?.abort()
  const ctrl = new AbortController()
  request = ctrl
  busy.value = true
  error.value = notice.value = ''
  fields.value = []
  try {
    await action(ctrl.signal)
  } catch (e) {
    if (ctrl.signal.aborted) return
    if (e instanceof ApiError) {
      if (e.status === 401) return emit('sessionExpired')
      error.value = e.message
      fields.value = e.details?.fields ?? (e.details?.field ? [e.details.field] : [])
    } else {
      error.value = '无法连接服务器，请重试'
    }
  } finally {
    if (request === ctrl) busy.value = false
  }
}

function locationHash(id: number) {
  const hash = `#/courses/${id}`
  if (location.hash === hash) navigate()
  else location.hash = hash
}

function navigate() {
  const match = /^#\/(assignments|courses)\/(\d+)$/.exec(location.hash)
  current.value = latest.value = versions.value = null
  courseId.value = undefined
  list.value = []
  editRequested.value = false
  void run(async signal => {
    if (!match) return
    const id = Number(match[2])
    if (match[1] === 'courses') {
      courseId.value = id
      const result = await assignments.list(id, signal)
      if (!signal.aborted) list.value = result
    } else {
      const a = await assignments.get(id, signal)
      if (signal.aborted) return
      current.value = a
      courseId.value = a.courseId
    }
  })
}
onMounted(() => {
  window.addEventListener('hashchange', navigate)
  navigate()
})
onUnmounted(() => {
  window.removeEventListener('hashchange', navigate)
  request?.abort()
})

function show(a: Assignment, message: string) {
  history.replaceState(null, '', `#/assignments/${a.id}`)
  current.value = a
  editRequested.value = false
  latest.value = versions.value = null
  editorKey.value++
  error.value = ''
  notice.value = message
}

function update(action: (base: Assignment, signal: AbortSignal) => Promise<Assignment>) {
  const base = current.value
  if (!canManage.value || !base || latest.value || busy.value) return
  void run(async signal => {
    try {
      const a = await action(base, signal)
      if (!signal.aborted) show(a, a.status === 'draft' ? '草稿已保存' : a.currentVersionNo === 1 ? 'V1 已发布' : `已发布 V${a.currentVersionNo}`)
    } catch (e) {
      if (e instanceof ApiError && ['VERSION_CONFLICT', 'DRAFT_CONFLICT', 'ASSIGNMENT_ALREADY_PUBLISHED'].includes(e.code)) {
        const a = await assignments.get(base.id, signal)
        if (!signal.aborted) latest.value = a
      }
      throw e
    }
  })
}
function save(data: Requirements) {
  if (!canManage.value || busy.value) return
  if (current.value) return update((base, signal) => assignments.save(base, data, signal))
  void run(async signal => {
    const a = await assignments.create(courseId.value!, data, signal)
    if (!signal.aborted) show(a, '草稿已保存')
  })
}
function publish() {
  update(assignments.publish)
}
function revise(change: Revision) {
  update((base, signal) => assignments.revise(base.id, change, signal))
}
function rebase() {
  if (!latest.value) return
  if (current.value?.status === 'draft' && latest.value.status === 'published') {
    show(latest.value, '该作业已发布，如需修改请选择更正要求。')
    return
  }
  current.value = latest.value
  latest.value = null
  error.value = ''
  notice.value = current.value.status === 'draft'
    ? '已载入最新草稿，并保留你的改动。请核对后再保存或发布。'
    : '已切换基准，仅提交你改过的字段。请核对后再确认更正。'
}
function historyView() {
  if (versions.value) {
    versions.value = null
    return
  }
  void run(async signal => {
    const result = await assignments.history(current.value!.id, signal)
    if (!signal.aborted) versions.value = result
  })
}
</script>

<template>
  <section class="coursework" aria-label="课程作业">
    <h3>我的课程</h3>
    <nav v-if="courses.length">
      <a v-for="c in courses" :key="c.courseId" :href="`#/courses/${c.courseId}`"
         :aria-current="courseId === c.courseId ? 'page' : undefined"
         @click.prevent="locationHash(c.courseId)">
        {{ c.courseName }}（{{ roles[c.role] }}）
      </a>
    </nav>
    <p v-else>暂未加入课程。</p>
    <p v-if="busy" role="status">处理中…</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <div v-if="error" role="alert">
      {{ error }}
      <ul v-if="fields.length"><li v-for="key in fields" :key="key">{{ label(key) }}</li></ul>
      <button v-if="!editing" type="button" @click="navigate">重新加载</button>
    </div>

    <template v-if="course">
      <div v-if="current || editing" class="bar">
        <a :href="`#/courses/${course.courseId}`" @click.prevent="locationHash(course.courseId)">← 作业列表</a>
        <button v-if="current && !editing" :disabled="busy" @click="navigate">刷新要求</button>
      </div>
      <AssignmentEditor v-if="editing" :key="editorKey" :original="current" :latest="latest"
        :busy="busy" :fields="fields" @save="save" @publish="publish" @revise="revise" @rebase="rebase"
        @cancel="current?.status === 'draft' ? locationHash(course.courseId) : navigate()" />

      <article v-else-if="current?.status === 'published'">
        <div class="bar">
          <b>当前要求 · V{{ current.currentVersionNo }}</b>
          <span v-if="current.publishedAt">首次发布于 {{ dateLabel(current.publishedAt) }}</span>
          <span v-if="current.currentVersionNo > 1">更新于 {{ dateLabel(current.updatedAt) }}</span>
        </div>
        <p v-if="current.revisionSummary" class="change">更正摘要　{{ current.revisionSummary }}</p>
        <RequirementsView :value="current" />
        <div v-if="teacher" class="bar">
          <button v-if="canManage" class="primary" :disabled="busy || Date.parse(current.deadline) <= Date.now()" @click="editRequested = true">更正要求</button>
          <button :disabled="busy" @click="historyView">{{ versions ? '收起历史' : '查看历史版本' }}</button>
        </div>
        <details v-for="version in versions" :key="version.requirementVersionId">
          <summary>V{{ version.versionNo }} · {{ version.summary || '首次发布' }} · {{ dateLabel(version.publishedAt) }}</summary>
          <RequirementsView :value="version" />
        </details>
      </article>

      <p v-else-if="current">没有该课程的作业管理权限，无法查看草稿。</p>
      <template v-else-if="!error">
        <div class="bar">
          <h4>作业列表</h4>
          <button v-if="canManage" class="primary" :disabled="busy" @click="editRequested = true">新建作业</button>
        </div>
        <p v-if="!busy && !visibleList.length">暂无作业。</p>
        <a v-for="a in visibleList" :key="a.id" class="row" :href="`#/assignments/${a.id}`">
          <b>{{ a.title || '未命名作业' }}</b>
          <span>{{ a.currentVersionNo ? 'V' + a.currentVersionNo : '草稿' }}</span>
          <small>{{ Date.parse(a.deadline) <= Date.now() ? '已截止' : '截止' }} · {{ dateLabel(a.deadline) }}</small>
        </a>
      </template>
    </template>
  </section>
</template>

<style scoped>
.coursework { color: #183449; max-width: 46rem; line-height: 1.55; overflow-wrap: anywhere; }
.bar, nav, .row { display: flex; flex-wrap: wrap; align-items: center; gap: .65rem; margin: .9rem 0; }
a { color: #175f73; }
nav a, .row { padding: .6rem .9rem; border: 1px solid #c2d4df; border-radius: .5rem; text-decoration: none; }
nav a:hover, nav [aria-current], .row:hover, .change { background: #edf6f7; }
.change { padding: .6rem .9rem; border-left: .2rem solid #166478; }
.bar h4 { margin: 0; }
.row small { margin-left: auto; color: #496077; }
details { padding: .75rem 0; border-top: 1px solid #d2dee5; }
summary { cursor: pointer; }
.coursework :deep(button) { background: white; color: #155968; border: 1px solid #a3bac0; border-radius: .4rem; cursor: pointer; }
.coursework :deep(button.primary) { background: #146173; color: white; border-color: #146173; }
.coursework :deep(button:disabled) { opacity: .55; cursor: default; }
</style>
