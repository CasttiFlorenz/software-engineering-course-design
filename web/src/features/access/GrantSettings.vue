<script setup lang="ts">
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
const memberId = ref<number | null>(null)
const settings = ref<Settings | null>(null)
const busy = ref(false)
const notice = ref('')
const error = ref('')
const lifetime = new AbortController()

const assistant = computed(() => settings.value?.assistants.find((row) => row.memberId === memberId.value))
const granted = computed(() =>
  assignmentId.value !== null && Boolean(assistant.value?.grantedAssignmentIds.includes(assignmentId.value)),
)

onUnmounted(() => lifetime.abort())

function reportError(cause: unknown) {
  if (lifetime.signal.aborted) return
  if (cause instanceof ApiError && cause.status === 401) {
    emit('sessionExpired')
    return
  }
  error.value = cause instanceof ApiError ? cause.message : '网络异常，请重试'
}

async function loadCourse() {
  settings.value = null
  assignmentId.value = null
  memberId.value = null
  notice.value = ''
  error.value = ''
  if (courseId.value === null) return
  busy.value = true
  try {
    settings.value = await request<Settings>(`/api/courses/${courseId.value}/qa-grants`, undefined, lifetime.signal)
  } catch (cause) {
    reportError(cause)
  } finally {
    busy.value = false
  }
}

async function save(next: boolean) {
  const target = assistant.value
  const assignment = assignmentId.value
  if (busy.value || courseId.value === null || assignment === null || !target) return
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
    notice.value = next ? '已授予所选作业的答疑权限。' : '已撤销所选作业的答疑权限。'
  } catch (cause) {
    reportError(cause)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div>
    <h3>作业答疑授权</h3>
    <form @submit.prevent>
      <label>
        课程
        <select v-model="courseId" :disabled="busy" @change="loadCourse">
          <option :value="null">请选择课程</option>
          <option v-for="course in courses" :key="course.courseId" :value="course.courseId">
            {{ course.courseName }}
          </option>
        </select>
      </label>
      <template v-if="settings">
        <label>
          作业
          <select v-model="assignmentId" :disabled="busy" @change="notice = ''">
            <option :value="null">请选择作业</option>
            <option v-for="assignment in settings.assignments" :key="assignment.id" :value="assignment.id">
              {{ assignment.title }}
            </option>
          </select>
        </label>
        <label>
          助教
          <select v-model="memberId" :disabled="busy" @change="notice = ''">
            <option :value="null">请选择助教</option>
            <option v-for="member in settings.assistants" :key="member.memberId" :value="member.memberId">
              {{ member.name }}（成员 #{{ member.memberId }}）
            </option>
          </select>
        </label>
        <p v-if="!settings.assignments.length || !settings.assistants.length">本课程暂无可授权的作业或助教。</p>
        <template v-if="assignmentId !== null && assistant">
          <p>答疑权限：{{ granted ? '已授权' : '未授权' }}</p>
          <button type="button" :disabled="busy" @click="save(!granted)">
            {{ granted ? '撤销答疑权限' : '授予答疑权限' }}
          </button>
        </template>
      </template>
      <button v-if="courseId !== null" type="button" class="secondary" :disabled="busy" @click="loadCourse">刷新授权</button>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="notice" role="status">{{ notice }}</p>
    </form>
  </div>
</template>

<style scoped>
select {
  padding: 0.4rem 0.5rem;
  font: inherit;
}
</style>
