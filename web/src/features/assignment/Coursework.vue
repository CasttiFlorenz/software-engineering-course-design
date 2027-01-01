<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  ArrowLeft, ChevronDown, ChevronRight, CircleCheck, FileText, History, Menu,
  Pencil, Plus, RefreshCw, Search,
} from '@lucide/vue'
import { ApiError, type CourseRole } from '../session/api'
import { assignments, dateLabel, type Assignment, type Requirements, type Revision, type Summary, type Version } from './api'
import AssignmentEditor from './AssignmentEditor.vue'
import RequirementsView from './RequirementsView.vue'
import SubmissionPanel from './SubmissionPanel.vue'

const props = defineProps<{ courses: CourseRole[] }>()
const emit = defineEmits<{ sessionExpired: [] }>()
const query = ref('')
const expanded = ref(true)
const results = computed(() => visibleList.value.filter(a =>
  (a.title || '未命名作业').toLowerCase().includes(query.value.trim().toLowerCase())))
watch(query, () => { expanded.value = true })
const navOpen = ref(!window.matchMedia('(max-width: 800px)').matches)
const submissionSection = ref<HTMLElement | null>(null)

function jumpToSubmission() {
  submissionSection.value?.focus({ preventScroll: true })
  submissionSection.value?.scrollIntoView({ block: 'start' })
}
const courseId = ref<number>()
const course = computed(() => props.courses.find(c => c.courseId === courseId.value))
const teacher = computed(() => course.value?.role === 'teacher')
const canManage = computed(() => teacher.value && course.value?.canManageAssignments === true)
const list = ref<Summary[]>([])
const visibleList = computed(() => canManage.value ? list.value : list.value.filter(a => a.currentVersionNo > 0))
const current = ref<Assignment | null>(null)
const latest = ref<Assignment | null>(null)
const versions = ref<Version[] | null>(null)
const selectedVersion = ref<number>()
const snapshot = computed(() => teacher.value
  ? versions.value?.find(v => v.versionNo === selectedVersion.value)
  : undefined)
const editRequested = ref(false)
const editing = computed(() => canManage.value && (editRequested.value || current.value?.status === 'draft'))
watch([current, editing, selectedVersion, courseId], () => {
  window.scrollTo({ top: 0, behavior: 'instant' })
}, { flush: 'post' })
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
  return match ? `维度 ${Number(match[1]) + 1} 的${match[2] === 'name' ? '名称' : '说明'}` : labels[key] ?? '请检查作业信息'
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
      error.value = '网络异常，请重试'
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
  query.value = ''
  expanded.value = true
  const first = props.courses[0]
  if (!location.hash && first) history.replaceState(null, '', `#/courses/${first.courseId}`)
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
watch(() => props.courses[0]?.courseId, id => {
  if (id && !location.hash) navigate()
})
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
      if (!signal.aborted) show(a, a.status === 'draft' ? '草稿已保存' : a.currentVersionNo === 1 ? '作业已发布' : '更正已发布')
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
  if (!teacher.value || !current.value || busy.value) return
  if (versions.value) {
    versions.value = null
    selectedVersion.value = undefined
    return
  }
  void run(async signal => {
    const result = await assignments.history(current.value!.id, signal)
    if (signal.aborted) return
    if (!result.length) {
      notice.value = '暂无历史版本。'
      return
    }
    versions.value = [...result].sort((a, b) => b.versionNo - a.versionNo)
    selectedVersion.value = versions.value.find(v => v.versionNo !== current.value?.currentVersionNo)?.versionNo
      ?? result[0]?.versionNo
  })
}
</script>

<template>
  <section class="coursework" aria-label="课程作业">
    <Teleport to="#course-toggle">
      <button class="toggle" type="button" aria-controls="course-links" :aria-expanded="navOpen"
        :aria-label="navOpen ? '收起课程导航' : '展开课程导航'" @click="navOpen = !navOpen">
        <Menu :size="20" aria-hidden="true" />
      </button>
      <a v-if="course" class="crumb" :href="'#/courses/' + course.courseId" @click.prevent="locationHash(course.courseId)">{{ course.courseName }}</a>
      <ChevronRight v-if="course" class="separator" :size="15" aria-hidden="true" />
    </Teleport>
    <div class="workspace" :class="{ collapsed: !navOpen }">
      <Transition name="slide">
        <aside id="course-links" v-show="navOpen">
          <h3>我的课程</h3>
          <nav v-if="courses.length" aria-label="我的课程">
            <a v-for="c in courses" :key="c.courseId" :href="`#/courses/${c.courseId}`"
               :aria-current="courseId === c.courseId ? 'page' : undefined"
               @click.prevent="locationHash(c.courseId)">
              {{ c.courseName }} <small>{{ roles[c.role] }}</small>
            </a>
          </nav>
          <p v-else>暂未加入课程。</p>
        </aside>
      </Transition>
      <div class="content" :class="{ editing, detail: current && !editing }" :aria-busy="busy">
        <p v-if="!course && !busy && !error && courses.length">选择课程，查看作业列表。</p>
        <p v-if="busy" role="status">处理中…</p>
        <p v-if="notice" role="status">{{ notice }}</p>
        <div v-if="error" role="alert">
          {{ error }}
          <ul v-if="fields.length"><li v-for="key in fields" :key="key">{{ label(key) }}</li></ul>
          <button v-if="!editing" type="button" @click="navigate">重新加载</button>
        </div>

        <template v-if="course">
          <div v-if="current || editing" class="bar">
            <a :href="`#/courses/${course.courseId}`" @click.prevent="locationHash(course.courseId)"><ArrowLeft :size="16" aria-hidden="true" />作业列表</a>
            <template v-if="current && !editing">
              <template v-if="snapshot">
                <label class="version-picker">历史版本
                  <select v-model="selectedVersion" aria-label="选择版本">
                    <option v-for="v in versions" :key="v.requirementVersionId" :value="v.versionNo">
                      {{ dateLabel(v.publishedAt) }}{{ v.versionNo === current.currentVersionNo ? '（当前）' : '' }}
                    </option>
                  </select>
                </label>
                <button @click="historyView"><ArrowLeft :size="15" aria-hidden="true" />返回当前要求</button>
              </template>
              <template v-else>
                <button v-if="teacher" :disabled="busy" @click="navigate"><RefreshCw :size="15" aria-hidden="true" />刷新要求</button>
                <button v-if="course.role === 'student'" class="jump" @click="jumpToSubmission">我的提交</button>
                <button v-if="teacher" :disabled="busy" @click="historyView"><History :size="16" aria-hidden="true" />查看历史版本</button>
                <button v-if="canManage" class="primary" :disabled="busy || Date.parse(current.deadline) <= Date.now()" @click="editRequested = true"><Pencil :size="15" aria-hidden="true" />更正要求</button>
              </template>
            </template>
          </div>
          <AssignmentEditor v-if="editing" :key="editorKey" :original="current" :latest="latest"
            :busy="busy" :fields="fields" @save="save" @publish="publish" @revise="revise" @rebase="rebase"
            @cancel="current?.status === 'draft' ? locationHash(course.courseId) : navigate()" />

          <article v-else-if="current?.status === 'published'" class="entry" :class="{ student: course.role === 'student' }">
            <RequirementsView v-if="snapshot" :key="snapshot.requirementVersionId" :value="snapshot" :summary="snapshot.summary">
              <div class="meta">
                <span>发布于 {{ dateLabel(snapshot.publishedAt) }}</span>
              </div>
            </RequirementsView>
            <RequirementsView v-else :value="current" :summary="current.revisionSummary">
              <div class="meta" :title="current.currentVersionNo > 1 && current.publishedAt ? '首次发布于 ' + dateLabel(current.publishedAt) : undefined">
                <span v-if="current.currentVersionNo > 1">更新于 {{ dateLabel(current.updatedAt) }}</span>
                <span v-else-if="teacher && current.publishedAt">发布于 {{ dateLabel(current.publishedAt) }}</span>
              </div>
            </RequirementsView>
            <div v-if="course.role === 'student'" ref="submissionSection" class="submission-section" tabindex="-1">
              <SubmissionPanel :key="current.id" :assignment="current" @session-expired="emit('sessionExpired')" />
            </div>
          </article>

          <p v-else-if="current">无权查看此草稿。</p>
          <template v-else-if="!error">
            <div class="bar tools">
              <label class="search">
                <Search :size="17" aria-hidden="true" />
                <input v-model="query" type="search" aria-label="搜索作业" placeholder="搜索作业" />
              </label>
              <button v-if="canManage" class="primary" :disabled="busy" @click="editRequested = true"><Plus :size="16" aria-hidden="true" />新建作业</button>
            </div>
            <div v-if="!busy" class="entries entry">
              <button class="group" :aria-expanded="expanded" aria-controls="tasks" @click="expanded = !expanded">
                <ChevronDown :size="16" aria-hidden="true" />
                作业列表 <small>{{ results.length }}</small>
              </button>
              <div v-show="expanded" id="tasks">
                <p v-if="!results.length" class="empty">{{ query.trim() ? '未找到匹配的作业。' : '暂无作业。' }}</p>
                <a v-for="a in results" :key="a.id" class="row" :href="'#/assignments/' + a.id">
                  <FileText :size="20" aria-hidden="true" />
                  <b>{{ a.title || '未命名作业' }}</b>
                  <small>
                    <time v-if="Number.isFinite(Date.parse(a.deadline))" :datetime="a.deadline" :title="dateLabel(a.deadline)">
                      {{ Date.parse(a.deadline) <= Date.now() ? '已截止' : '截止' }}
                      {{ new Date(a.deadline).toLocaleString('zh-CN', {month:'long',day:'numeric',hour:'2-digit',minute:'2-digit',year:'numeric'}) }}
                    </time>
                    <span v-else>截止时间待定</span>
                  </small>
                  <span v-if="!a.currentVersionNo" class="state draft">草稿</span>
                  <span v-else-if="canManage" class="state">
                    <CircleCheck :size="16" aria-hidden="true" />
                    已发布
                  </span>
                </a>
              </div>
            </div>
          </template>
        </template>
      </div>
    </div>
  </section>
</template>

<style scoped>
.coursework { color: var(--ink); overflow-wrap: anywhere; }
.workspace { position: relative; display: grid; grid-template-columns: 168px minmax(0, 1fr); gap: 24px; }
.workspace.collapsed { grid-template-columns: minmax(0, 1fr); }
.content { grid-column: -2 / -1; grid-row: 1; min-width: 0; }
.content.editing { width: 100%; max-width: 58rem; justify-self: center; }
.content.detail { width: 100%; max-width: 68rem; justify-self: center; container-type: inline-size; }
.student { display: grid; grid-template-columns: minmax(0, 1fr) clamp(320px, 34%, 360px); align-items: start; gap: clamp(28px, 4cqi, 48px); }
.submission-section { min-width: 0; scroll-margin-top: 88px; }
.jump { display: none; }
.meta:empty { display: none; }
@container (max-width: 740px) {
  .student { grid-template-columns: minmax(0, 1fr); gap: 24px; }
  .jump { display: inline-flex; color: var(--accent); border: 0; background: transparent; padding: 0; font-size: 14px; }
}
.slide-enter-active, .slide-leave-active { transition: opacity .16s, transform .16s var(--ease); }
.slide-leave-active { position: absolute; pointer-events: none; }
.slide-enter-from, .slide-leave-to { opacity: 0; transform: translateX(-6px); }
.entry { animation: reveal .18s var(--ease); }
@keyframes reveal { from { opacity: 0; transform: translateY(4px); } }

.crumb { text-decoration: none; font-size: 16px; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.separator { flex: none; color: var(--muted); }
aside { padding-right: 12px; }
h3 { margin: 0; padding: 9px 12px 12px; font-size: 14px; color: var(--muted); font-weight: 500; }
nav a { display: block; padding: 10px 12px; border-radius: var(--radius); text-decoration: none; color: var(--ink); font-weight: 500; }
nav small { display: block; color: var(--muted); font-size: 13px; font-weight: 400; margin-top: 3px; }
nav a:hover, nav [aria-current], .row:hover { background: var(--wash); }
nav [aria-current], .row:hover b { color: var(--accent); }
nav [aria-current] { font-weight: 600; }

.bar { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; margin-bottom: 20px; }
.bar a { display: inline-flex; gap: 6px; align-items: center; margin-right: auto; text-decoration: none; color: var(--accent); }
.bar a:hover, .crumb:hover { text-decoration: underline; }
.tools { justify-content: space-between; }
.search { display: flex; align-items: center; position: relative; color: var(--muted); width: min(300px,55%); }
.search svg { position: absolute; left: 12px; pointer-events: none; }
.search input { padding-left: 38px; width: 100%; min-width: 0; }
.entries .group { width: 100%; display: flex; justify-content: flex-start; align-items: center; gap: 9px; padding: 12px 16px; font-weight: 600; color: var(--ink); background: var(--wash); border: none; border-radius: var(--radius); }
.group small { font-weight: 400; color: var(--muted); font-variant-numeric: tabular-nums; }
.group svg { transition: transform .16s var(--ease); }
.group[aria-expanded=false] svg { transform: rotate(-90deg); }
.empty { padding: 44px 12px; text-align: center; color: var(--muted); }
.row { display: grid; grid-template-columns: 20px minmax(0,1fr) auto; gap: 4px 14px; align-items: center; padding: 16px; text-decoration: none; color: var(--ink); }
.row + .row { border-top: 1px solid var(--rule); }
.row > svg { color: var(--muted); grid-row: 1/3; }
.row b { font-weight: 600; font-size: 16px; line-height: 24px; }
.row small, .meta { font-size: 13px; color: var(--muted); font-variant-numeric: tabular-nums; }
.row small { grid-column: 2; display: flex; gap: 0 14px; align-items: center; flex-wrap: wrap; line-height: 20px; }
.state { grid-column: 3; grid-row: 1/3; display: flex; gap: 6px; align-items: center; font-size: 13px; color: var(--muted); }
.state svg { color: var(--success); }

.meta { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 18px; }
.version-picker { display: flex; align-items: center; gap: 10px; font-size: 14px; color: var(--muted); }
.version-picker select { width: auto; }
@media (max-width: 800px) {
  .content { grid-row: auto; }
  .workspace { grid-template-columns: minmax(0, 1fr); gap: 16px; }
  .crumb { max-width: 24vw; font-size: 15px; }
  aside { padding: 0; }
  h3 { display: none; }
  nav { display: flex; overflow-x: auto; }
  nav a { flex: none; max-width: 75%; }
  nav small { display: inline; }
  .tools { margin-bottom: 14px; }
  .row { padding: 12px 8px; gap: 5px 8px; }
  .row small { grid-column: 2/-1; }
  .state { grid-row: 1; }
}
@media (prefers-reduced-motion: reduce) {
  .slide-enter-active, .slide-leave-active, .entry, .group svg { transition: none; animation: none; }
}
</style>
