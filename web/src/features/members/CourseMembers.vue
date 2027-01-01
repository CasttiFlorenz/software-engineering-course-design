<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { ApiError, request, type CourseRole } from '../session/api'

type Member = {
  memberId: number
  login: string
  name: string
  role: 'student' | 'ta' | 'teacher'
  canResetPassword: boolean
}
type Enrollment = {
  memberId: number
  outcome: 'created' | 'linked' | 'existing'
  temporaryPassword?: string
}
type ImportRow = { rowNo: number; result: Enrollment } | { rowNo: number; reason: string }

defineProps<{ courses: CourseRole[] }>()
const emit = defineEmits<{ sessionExpired: [] }>()
const controller = new AbortController()
onUnmounted(() => controller.abort())
const courseId = ref<number | null>(null)
const loaded = ref(false)
const members = ref<Member[]>([])
const login = ref('')
const name = ref('')
const csvFile = ref<File | null>(null)
const csvInput = ref<HTMLInputElement | null>(null)
const busy = ref(false)
const message = ref('')
const error = ref('')
const secrets = ref<{ label: string; value: string }[]>([])
const importRows = ref<ImportRow[]>([])
const outcomes = { created: '新建账号', linked: '已加入课程', existing: '已是本课成员' }
const reasons: Record<string, string> = {
  MISSING_FIELD: '缺少学号或姓名',
  DUPLICATE_ROW: '文件中学号重复',
  IDENTITY_CONFLICT: '账号姓名、状态或课程角色有冲突',
  INVALID_ROW: '字段格式无效',
}
const roles = { student: '学生', ta: '助教', teacher: '教师' }

function clearFeedback() {
  message.value = ''
  error.value = ''
  secrets.value = []
  importRows.value = []
}

async function reload(path: string) {
  const data = await request<{ items: Member[] }>(path, undefined, controller.signal)
  members.value = data.items
  loaded.value = true
}

async function withCourse(work: (path: string) => Promise<void>) {
  if (busy.value || courseId.value === null) return
  const path = `/api/courses/${courseId.value}/members`
  clearFeedback()
  busy.value = true
  try {
    await work(path)
  } catch (cause) {
    if (controller.signal.aborted) return
    if (cause instanceof ApiError && cause.status === 401) {
      emit('sessionExpired')
      return
    }
    if (cause instanceof ApiError && cause.status === 403) {
      members.value = []
      loaded.value = false
      secrets.value = []
    }
    error.value = cause instanceof ApiError ? cause.message : '网络异常，请刷新后核对成员状态'
  } finally {
    busy.value = false
  }
}

function switchCourse() {
  clearFeedback()
  members.value = []
  loaded.value = false
  login.value = ''
  name.value = ''
  csvFile.value = null
  void withCourse(reload)
}

function addStudent() {
  const studentLogin = login.value.trim()
  const studentName = name.value.trim()
  if (!studentLogin || !studentName) return
  void withCourse(async (path) => {
    const result = await request<Enrollment>(path, {
      method: 'POST',
      body: JSON.stringify({ login: studentLogin, name: studentName }),
    }, controller.signal)
    message.value = outcomes[result.outcome]
    if (result.temporaryPassword) {
      secrets.value = [{ label: studentLogin, value: result.temporaryPassword }]
    }
    login.value = ''
    name.value = ''
    await reload(path)
  })
}

function importStudents() {
  const file = csvFile.value
  if (!file) return
  void withCourse(async (path) => {
    const data = new FormData()
    data.append('file', file)
    const result = await request<{ rows: ImportRow[] }>(`${path}/import`, {
      method: 'POST',
      body: data,
    }, controller.signal)
    importRows.value = result.rows.map((row) => 'reason' in row
      ? row
      : { rowNo: row.rowNo, result: { outcome: row.result.outcome, memberId: row.result.memberId } })
    secrets.value = result.rows.flatMap((row) =>
      'result' in row && row.result.temporaryPassword
        ? [{ label: `CSV 第 ${row.rowNo} 行`, value: row.result.temporaryPassword }]
        : [],
    )
    message.value = '已处理名单，请查看逐行结果。'
    csvFile.value = null
    if (csvInput.value) csvInput.value.value = ''
    await reload(path)
  })
}

function removeStudent(member: Member) {
  if (!window.confirm(`将 ${member.name} 移出本课程？`)) return
  void withCourse(async (path) => {
    await request<void>(`${path}/${member.memberId}`, { method: 'DELETE' }, controller.signal)
    message.value = '已移出本课程。'
    await reload(path)
  })
}

function resetPassword(member: Member) {
  if (!window.confirm(`为 ${member.name} 重发临时密码？该生的旧密码、会话和验证码将失效。`)) return
  void withCourse(async (path) => {
    const result = await request<{ temporaryPassword: string }>(
      `${path}/${member.memberId}/temporary-password`,
      { method: 'POST' },
      controller.signal,
    )
    secrets.value = [{ label: member.login, value: result.temporaryPassword }]
    message.value = '已重发临时密码。'
  })
}
</script>

<template>
  <section aria-labelledby="course-members-title">
    <h3 id="course-members-title">课程成员</h3>
    <label>
      课程
      <select v-model="courseId" :disabled="busy" @change="switchCourse">
        <option :value="null">请选择课程</option>
        <option v-for="course in courses" :key="course.courseId" :value="course.courseId">{{ course.courseName }}</option>
      </select>
    </label>
    <button v-if="courseId !== null" type="button" class="secondary" :disabled="busy" @click="withCourse(reload)">刷新名单</button>

    <template v-if="loaded">
      <h4>添加学生</h4>
      <form @submit.prevent="addStudent">
        <label>学号<input v-model="login" required :disabled="busy" /></label>
        <label>姓名<input v-model="name" required :disabled="busy" /></label>
        <button :disabled="busy" type="submit">添加</button>
      </form>
      <h4>导入 CSV</h4>
      <form @submit.prevent="importStudents">
        <label>
          UTF-8 CSV（表头 login,name，最多 100 行）
          <input ref="csvInput" type="file" accept=".csv,text/csv" :disabled="busy"
            @change="csvFile = ($event.target as HTMLInputElement).files?.[0] ?? null" />
        </label>
        <button :disabled="busy || !csvFile" type="submit">导入</button>
      </form>
      <ul v-if="importRows.length" aria-label="导入结果">
        <li v-for="row in importRows" :key="row.rowNo">
          第 {{ row.rowNo }} 行：{{ 'reason' in row ? reasons[row.reason] ?? '该行未导入' : outcomes[row.result.outcome] }}
        </li>
      </ul>
      <h4>当前名单</h4>
      <p v-if="!members.length">暂无有效成员。</p>
      <table v-else>
        <thead><tr><th>姓名</th><th>学号或工号</th><th>角色</th><th>操作</th></tr></thead>
        <tbody>
          <tr v-for="member in members" :key="member.memberId">
            <td>{{ member.name }}</td><td>{{ member.login }}</td><td>{{ roles[member.role] }}</td>
            <td>
              <template v-if="member.role === 'student'">
                <button v-if="member.canResetPassword" type="button" :disabled="busy" @click="resetPassword(member)">重发临时密码</button>
                <button type="button" class="secondary" :disabled="busy" @click="removeStudent(member)">移出课程</button>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="message" role="status">{{ message }}</p>
    <div v-if="secrets.length">
      <p>临时密码仅本次显示，请私下交给对应学生。</p>
      <ul><li v-for="secret in secrets" :key="secret.label">{{ secret.label }}：<code>{{ secret.value }}</code></li></ul>
      <button type="button" class="secondary" @click="secrets = []">关闭临时密码</button>
    </div>
  </section>
</template>

<style scoped>
select {
  font: inherit;
  padding: 0.4rem;
}

th, td {
  text-align: left;
  padding: 0.3rem 0.55rem;
}

td button {
  margin-inline-end: 0.35rem;
}
</style>
