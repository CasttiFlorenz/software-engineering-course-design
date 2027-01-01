<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { CircleCheck, FileText, History, Upload } from '@lucide/vue'
import { ApiError, request } from '../session/api'
import { type Assignment } from './api'

type Work = { versionNo: number; fileName: string; fileSize: number; submittedAt: string }
type Receipt = Work & {
  receiptId: number
  submissionId: number
  assignmentId: number
  status: 'submitted' | 'sealed'
  sealedVersionNo?: number | null
}
type Version = Work & { isCurrent: boolean }
type Attempt = { file: File; key: string; base: Receipt | null }

const props = defineProps<{ assignment: Assignment }>()
const emit = defineEmits<{ sessionExpired: [] }>()
const endpoint = '/api/assignments/' + props.assignment.id + '/submissions'
const versions = (id: number) => '/api/submissions/' + id + '/versions'
const receipt = ref<Receipt | null>(null)
const history = ref<Version[] | null>(null)
const loaded = ref(false)
const busy = ref(false)
const replacing = ref(false)
const localZone = Intl.DateTimeFormat().resolvedOptions().timeZone
function submittedTime(value: string) {
  const date = new Date(value)
  const options: Intl.DateTimeFormatOptions = {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
    second: '2-digit', hourCycle: 'h23',
  }
  try {
    const zone = new Intl.DateTimeFormat('zh-CN', { timeZone: props.assignment.timezone }).resolvedOptions().timeZone
    return date.toLocaleString('zh-CN', {
      ...options, timeZone: zone, timeZoneName: zone === localZone ? undefined : 'shortOffset',
    })
  } catch {
    return date.toLocaleString('zh-CN', options)
  }
}
function fileSize(bytes: number) {
  if (bytes < 1024) return bytes + ' 字节'
  const unit = bytes < 1048576 ? 1024 : 1048576
  return (bytes / unit).toLocaleString('zh-CN', { maximumFractionDigits: 2 }) + (unit === 1024 ? ' KiB' : ' MiB')
}
const error = ref('')
const picker = ref<HTMLInputElement>()
const selected = shallowRef<File | null>(null)
// 保留同一次请求的文件、路径、基准版本与请求键，避免丢失响应后误作换稿。
const pending = shallowRef<Attempt | null>(null)
const lifetime = new AbortController()
const signal = lifetime.signal
const deadline = Date.parse(props.assignment.deadline)
const closed = ref(false)
let timer: number | undefined
const sealed = computed(() => receipt.value?.status === 'sealed')
const canSubmit = computed(() => loaded.value && !closed.value && !sealed.value &&
  (!receipt.value || props.assignment.allowReplacement))
const accept = computed(() => props.assignment.format.allowedExtensions.map(ext => '.' + ext).join(','))

function clock(response: Response) {
  window.clearTimeout(timer)
  const remaining = deadline - (Date.parse(response.headers.get('Date') ?? '') || Date.now())
  closed.value = remaining <= 0
  if (!closed.value && Number.isFinite(remaining) && !signal.aborted) {
    timer = window.setTimeout(() => {
      if (!busy.value && !pending.value) void refresh()
      else closed.value = Date.now() >= deadline
    }, Math.min(remaining + 500, 2147483647))
  }
}

async function readReceipt(response: Response): Promise<Receipt> {
  const data = await response.json().catch(() => null)
  if (!response.ok) {
    throw new ApiError(response.status, data?.code ?? '', response.status >= 500
      ? '服务暂不可用，请稍后重试。'
      : data?.message ?? (response.status === 413 ? '文件超出大小上限。' : '请求失败，请刷新回执。'))
  }
  if (data?.assignmentId !== props.assignment.id || !data.receiptId || !data.submissionId ||
      typeof data.fileSize !== 'number' || !data.versionNo || !data.fileName || !data.submittedAt || !['submitted', 'sealed'].includes(data.status)) {
    throw new Error('缺少有效回执')
  }
  return data
}

function clearFile() {
  replacing.value = false
  selected.value = null
  if (picker.value) picker.value.value = ''
}

function report(e: unknown) {
  if (signal.aborted) return
  if (e instanceof ApiError && e.status === 401) return emit('sessionExpired')
  error.value = e instanceof ApiError ? e.message : '无法读取提交记录，请重试。'
}

async function refresh() {
  if (busy.value || signal.aborted) return
  busy.value = true
  error.value = ''
  history.value = null
  try {
    const response = await fetch(endpoint + '/me', { signal, cache: 'no-store' })
    clock(response)
    const current = await readReceipt(response)
    if (current.versionNo !== receipt.value?.versionNo || current.status === 'sealed') {
      clearFile()
      pending.value = null
    }
    receipt.value = current
    loaded.value = true
  } catch (e) {
    if (e instanceof ApiError && e.status === 404 && e.code === 'NO_VALID_SUBMISSION') {
      receipt.value = null
      loaded.value = true
    } else {
      loaded.value = false
      report(e)
    }
  } finally {
    busy.value = false
  }
}

async function toggleHistory() {
  if (busy.value || !receipt.value) return
  if (history.value) {
    history.value = null
    return
  }
  busy.value = true
  error.value = ''
  try {
    history.value = await request<Version[]>(versions(receipt.value.submissionId), { cache: 'no-store' }, signal)
  } catch (e) {
    report(e)
  } finally {
    busy.value = false
  }
}

function choose() {
  const file = picker.value?.files?.[0]
  selected.value = null
  error.value = ''
  if (!file) return
  const format = props.assignment.format
  const ext = file.name.slice(file.name.lastIndexOf('.') + 1).toLowerCase()
  if (!file.name.includes('.') || !format.allowedExtensions.includes(ext)) {
    error.value = '请选择 ' + format.allowedExtensions.join(' 或 ').toUpperCase() + ' 文件。'
  } else if (file.size === 0 || file.size > format.maxSizeBytes) {
    error.value = file.size === 0 ? '文件为空，请重新选择。' : '文件超出大小上限，请重新选择。'
  } else {
    selected.value = file
  }
  if (!selected.value && picker.value) picker.value.value = ''
}

async function submit() {
  if (busy.value) return
  const retry = !!pending.value
  if (!pending.value) {
    if (!canSubmit.value || !selected.value) return
    pending.value = { file: selected.value, base: receipt.value, key: crypto.randomUUID() }
  }
  const { file, key, base } = pending.value
  const body = new FormData()
  body.append('file', file)
  if (base) body.append('baseVersion', String(base.versionNo))
  busy.value = true
  error.value = ''
  try {
    const response = await fetch(base ? versions(base.submissionId) : endpoint, {
      method: 'POST', headers: { 'Idempotency-Key': key }, body, signal,
    })
    clock(response)
    const saved = await readReceipt(response)
    receipt.value = saved
    history.value = null
    pending.value = null
    clearFile()
  } catch (e) {
    if (signal.aborted) return
    if (e instanceof ApiError && e.status < 500 && e.status !== 408) {
      pending.value = null
      if (e.status === 409 || e.status === 403) {
        loaded.value = false
        clearFile()
      }
      report(e)
    } else {
      error.value = '未能确认提交结果。请重试同一次提交，或刷新回执核对。'
    }
    return
  } finally {
    busy.value = false
  }
  if (retry || closed.value) await refresh()
}

onMounted(refresh)
onUnmounted(() => {
  lifetime.abort()
  window.clearTimeout(timer)
})
</script>

<template>
  <section class="submission-panel" aria-label="我的提交" :aria-busy="busy">
    <div class="heading" aria-live="polite">
      <h5>我的提交</h5>
      <span v-if="receipt" class="state">
        <CircleCheck :size="16" />{{ sealed ? '已封存' : '已提交' }}
      </span>
      <span v-else-if="loaded && !pending" class="waiting">{{ closed ? '已截止，未提交' : '未提交' }}</span>
    </div>
    <div v-if="receipt" class="receipt">
      <div class="file">
        <FileText :size="20" aria-hidden="true" />
        <strong>{{ receipt.fileName }}</strong>
        <small>{{ fileSize(receipt.fileSize) }}</small>
      </div>
      <dl>
        <dt>提交时间</dt>
        <dd><time :datetime="receipt.submittedAt">{{ submittedTime(receipt.submittedAt) }}</time></dd>
      </dl>
      <div class="actions" v-if="!pending">
        <button type="button" :disabled="busy" :aria-expanded="!!history" @click="toggleHistory">
          <History :size="16" />{{ history ? '收起历史' : '提交历史' }}
        </button>
        <button v-if="canSubmit && !replacing" type="button" class="primary" :disabled="busy"
          @click="replacing = true; history = null; error = ''">重新提交</button>
      </div>
      <ol v-if="history" class="history">
        <li v-for="item in history" :key="item.versionNo">
          <div>
            {{ item.fileName }}{{ item.isCurrent ? '（当前）' : '' }}
            <time :datetime="item.submittedAt">{{ submittedTime(item.submittedAt) }}</time>
          </div>
        </li>
      </ol>
    </div>
    <p v-if="busy && !pending" role="status">正在读取提交记录…</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <button v-if="error && (!loaded || pending)" type="button" :disabled="busy" @click="refresh">刷新回执</button>
    <div v-if="pending" class="actions">
      <span>{{ pending.file.name }}</span>
      <button type="button" class="primary" :disabled="busy" @click="submit">{{ busy ? '提交中…' : '重试提交' }}</button>
    </div>
    <form v-if="canSubmit && (!receipt || replacing)" v-show="!pending" @submit.prevent="submit">
      <label class="picker">
        <input id="work-file" ref="picker" type="file" aria-label="选择文件" :accept="accept" :disabled="busy" @change="choose" />
        <Upload :size="20" aria-hidden="true" />
        <span>{{ selected ? selected.name : '选择文件' }}</span>
        <small v-if="selected">{{ fileSize(selected.size) }}</small>
      </label>
      <small>请删除文件名和正文中的姓名、学号等身份信息。</small>
      <div class="actions">
        <button v-if="receipt" type="button" :disabled="busy" @click="clearFile(); error = ''">取消</button>
        <button class="primary" :disabled="busy || !selected">{{ receipt ? '确认换稿' : '提交作业' }}</button>
      </div>
    </form>
  </section>
</template>

<style scoped>
.submission-panel {
  width: 100%; min-width: 0; align-self: start; overflow-wrap: anywhere;
  display: grid; gap: 16px; padding: 18px; background: var(--surface);
  border: 1px solid var(--rule); border-radius: var(--radius);
}
.heading, .actions, .state { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.heading { justify-content: space-between; padding-bottom: 12px; border-bottom: 1px solid var(--rule); }
h5, p, dl, dd, ol { margin: 0; }
h5 { font-size: 17px; }
.state { color: var(--success); font-weight: 600; gap: 5px; }
.waiting, dt, small, .history time, [role=status] { color: var(--muted); font-size: var(--small); }
.receipt, form { display: grid; gap: 14px; min-width: 0; }
.file, .picker { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: 8px; }
.file svg { color: var(--muted); }
dl { display: grid; grid-template-columns: auto 1fr; gap: 6px 10px; font-size: 13px; }
dd { text-align: right; }
.actions button { flex: 1 1 auto; padding-inline: 8px; }
.history { padding: 0; list-style: none; }
.history li { border-top: 1px solid var(--rule); padding: 9px 0; font-size: 14px; }
.history time { display: block; }
.picker { cursor: pointer; position: relative; color: var(--accent); padding: 15px 12px; border: 1px dashed var(--control); border-radius: var(--radius); }
.picker:hover { background: var(--wash); border-color: var(--accent); }
.picker:focus-within { outline: 2px solid var(--accent); outline-offset: 2px; }
.picker input[type=file] { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
[role=alert] { color: var(--danger); font-size: 14px; }
</style>
