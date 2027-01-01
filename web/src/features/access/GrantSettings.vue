<script setup lang="ts">
import { RefreshCw, LoaderCircle } from '@lucide/vue'
import { computed, onUnmounted, ref } from 'vue'
import { ApiError, request, type CourseRole } from '../session/api'

type Settings = {
  assignments: { id: number; title: string }[]
  assistants: { memberId: number; name: string; grantedAssignmentIds: number[] }[]
}

defineProps<{ courses: CourseRole[] }>()
const emit = defineEmits<{ sessionExpired: [] }>()
const courseId = ref<number | null>(null)
const assignmentId = ref<number | null>(null)
const savingId = ref<number | null>(null)
const settings = ref<Settings | null>(null)
const busy = ref(false)
const notice = ref('')
const error = ref('')
const lifetime = new AbortController()

const rows = computed(() => {
  const assignment = assignmentId.value
  return (settings.value?.assistants ?? []).map(member => ({
    member,
    granted: assignment !== null && member.grantedAssignmentIds.includes(assignment),
  }))
})
onUnmounted(() => lifetime.abort())

function reportError(cause: unknown) {
  if (lifetime.signal.aborted) return
  if (cause instanceof ApiError && cause.status === 401) {
    emit('sessionExpired')
    return
  }
  error.value = cause instanceof ApiError ? cause.message : '网络异常，请重试'
}

async function loadCourse(refresh = false) {
  if (busy.value) return
  const previous = refresh ? assignmentId.value : null
  settings.value = null
  assignmentId.value = null

  notice.value = ''
  error.value = ''
  if (courseId.value === null) return
  busy.value = true
  try {
    settings.value = await request<Settings>(`/api/courses/${courseId.value}/qa-grants`, undefined, lifetime.signal)
    if (settings.value.assignments.some(a => a.id === previous)) assignmentId.value = previous
  } catch (cause) {
    reportError(cause)
  } finally {
    busy.value = false
  }
}

async function save(id: number) {
  const target = settings.value?.assistants.find(member => member.memberId === id)
  const assignment = assignmentId.value
  if (busy.value || courseId.value === null || assignment === null || !target) return
  savingId.value = id
  const next = !target.grantedAssignmentIds.includes(assignment)
  busy.value = true
  notice.value = ''
  error.value = ''
  try {
    await request<void>(
      `/api/courses/${courseId.value}/qa-grants`,
      { method: 'PUT', body: JSON.stringify({ assignmentId: assignment, memberId: target.memberId, granted: next }) },
      lifetime.signal,
    )
    target.grantedAssignmentIds = target.grantedAssignmentIds.filter((id) => id !== assignment)
    if (next) target.grantedAssignmentIds.push(assignment)
    notice.value = next ? `已授权给${target.name}` : `已撤销${target.name}的授权`
  } catch (cause) {
    reportError(cause)
  } finally {
    savingId.value = null
    busy.value = false
  }
}
</script>

<template>
  <section class="grants" aria-label="作业答疑授权">
    <div class="filters">
      <label>
        班级
        <select v-model="courseId" :disabled="busy" @change="loadCourse()">
          <option :value="null">请选择班级</option>
          <option v-for="course in courses" :key="course.courseId" :value="course.courseId">
            {{ course.courseName }}
          </option>
        </select>
      </label>
      <label>
        作业
        <select v-model="assignmentId" :disabled="busy || !settings?.assignments.length"
          @change="notice = ''; error = ''">
          <option :value="null">{{ settings && !settings.assignments.length ? '暂无可授权的作业' : '请选择作业' }}</option>
          <option v-for="assignment in settings?.assignments" :key="assignment.id" :value="assignment.id">
            {{ assignment.title }}
          </option>
        </select>
      </label>
      <button type="button" :disabled="busy || courseId === null" @click="loadCourse(true)">
        <RefreshCw :size="15" aria-hidden="true" />刷新
      </button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="busy && !settings" role="status">加载中…</p>
    <template v-if="settings">
      <p v-if="notice" role="status" class="sr-only">{{ notice }}</p>
      <p v-else-if="!rows.length" class="hint">本班暂无助教。</p>
      <table v-if="rows.length" aria-label="班级助教名单" :aria-busy="busy">
        <thead>
          <tr>
            <th scope="col">助教</th>
            <th scope="col">{{ assignmentId === null ? '已授权作业' : '答疑权限' }}</th>
            <th v-if="assignmentId !== null" scope="col">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ member, granted } in rows" :key="member.memberId">
            <th scope="row">{{ member.name }}</th>
            <td v-if="assignmentId === null">{{ member.grantedAssignmentIds.length }} 份</td>
            <template v-else>
              <td :class="{ granted }">{{ granted ? '已授权' : '未授权' }}</td>
              <td>
                <button type="button" :class="granted ? 'revoke' : 'primary'" :disabled="busy"
                  :aria-label="(granted ? '撤销授权' : '授权') + ' ' + member.name"
                  @click="save(member.memberId)">
                  <LoaderCircle v-if="savingId === member.memberId" class="spin" aria-hidden="true" />
                  {{ granted ? '撤销授权' : '授权' }}
                </button>
              </td>
            </template>
          </tr>
        </tbody>
      </table>
    </template>
  </section>
</template>

<style scoped>
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
.grants { max-width: 62rem; margin-inline: auto; }
.filters { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr) auto; align-items: end; gap: 16px; }
label { display: grid; gap: 6px; font-size: 14px; }
select { width: 100%; text-overflow: ellipsis; }
p { margin: 16px 0 20px; }
table { margin-top: 20px; border-collapse: collapse; width: 100%; text-align: left; }
th, td { padding: 12px; border-bottom: 1px solid var(--rule); font-weight: 400; }
thead th { background: var(--wash); color: var(--muted); font-size: 14px; }
tbody th { width: 50%; overflow-wrap: anywhere; font-weight: 500; }
tr > :last-child { text-align: right; }
td button { min-width: 6rem; }
.granted { color: var(--success); }
.revoke { color: var(--danger); }
@media (max-width: 640px) {
  .filters { grid-template-columns: minmax(0, 1fr) auto; gap: 12px; }
  label:first-child { grid-column: 1/-1; }
  th, td { padding: 10px 4px; font-size: 14px; }
  tbody th { width: auto; }
  td button { min-width: 5rem; padding-inline: 6px; }
}
</style>
