<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import GrantSettings from './features/access/GrantSettings.vue'
import CourseMembers from './features/members/CourseMembers.vue'
import {
  ApiError,
  accountApi,
  recoveryApi,
  sessionApi,
  type ActivationState,
  type EmailPending,
  type Profile,
  type SessionView,
} from './features/session/api'

type Phase = 'checking' | 'login' | 'recovery' | 'change' | 'pending' | 'home'

// 发码时把目标邮箱一起保存：确认必须使用发码时的目标，而不是输入框的当前值。
interface PendingCode extends EmailPending {
  targetEmail: string
}

const phase = ref<Phase>('checking')
const activation = ref<ActivationState | null>(null)
const session = ref<SessionView | null>(null)
const profile = ref<Profile | null>(null)
const teachingCourses = computed(() => (profile.value?.courses ?? []).filter((course) => course.role === 'teacher'))
const activationPending = ref<PendingCode | null>(null)
const changePending = ref<PendingCode | null>(null)
const passwordPending = ref<EmailPending | null>(null)
const notice = ref('')
const emailNotice = ref('')
const passwordNotice = ref('')
const recoveryNotice = ref('')
const submitting = ref(false)
const health = ref('')

const loginForm = reactive({ login: '', password: '' })
const recoveryForm = reactive({ login: '', code: '', newPassword: '' })
const passwordForm = reactive({ currentPassword: '', newPassword: '', confirmPassword: '', code: '' })
const emailForm = reactive({ currentPassword: '', targetEmail: '', code: '', oldCode: '' })
const pendingForm = reactive({ currentPassword: '', targetEmail: '', code: '' })

// 会话动作与资料加载各自计数：发码等动作不会作废正在进行的资料加载。
let authGeneration = 0
let profileGeneration = 0
// 当前页面的取消句柄，只在登录成功、换号或退出时整体取消。
let page = new AbortController()

function beginAuth() {
  authGeneration += 1
  return { signal: page.signal, gen: authGeneration }
}

function beginProfile() {
  profileGeneration += 1
  return { signal: page.signal, gen: profileGeneration }
}

// 换页即取消上一页所有未完成请求，避免旧响应写回当前页面。
function newPage() {
  page.abort()
  page = new AbortController()
  authGeneration += 1
  profileGeneration += 1
}

function isAbort(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
}

function authAborted(error: unknown, gen: number): boolean {
  return gen !== authGeneration || isAbort(error)
}

function profileAborted(error: unknown, gen: number): boolean {
  return gen !== profileGeneration || phase.value !== 'home' || isAbort(error)
}

function finish(gen: number) {
  if (gen === authGeneration) {
    submitting.value = false
  }
}

function messageOf(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message
  }
  return '网络异常，请稍后重试'
}

// 任何接口返回 401 都回到登录页，并清空上一位用户的个人信息与未完成请求。
function resetToLogin(message: string) {
  newPage()
  session.value = null
  activation.value = null
  profile.value = null
  activationPending.value = null
  changePending.value = null
  passwordPending.value = null
  submitting.value = false
  notice.value = message
  emailNotice.value = ''
  passwordNotice.value = ''
  recoveryNotice.value = ''
  loginForm.login = ''
  loginForm.password = ''
  recoveryForm.login = ''
  recoveryForm.code = ''
  recoveryForm.newPassword = ''
  passwordForm.currentPassword = ''
  passwordForm.newPassword = ''
  passwordForm.confirmPassword = ''
  passwordForm.code = ''
  emailForm.currentPassword = ''
  emailForm.targetEmail = ''
  emailForm.code = ''
  emailForm.oldCode = ''
  pendingForm.currentPassword = ''
  pendingForm.targetEmail = ''
  pendingForm.code = ''
  phase.value = 'login'
}

// 只按 activationState 判定阶段，mustChangePassword 不再参与路由。
function apply(next: SessionView) {
  newPage()
  submitting.value = false
  session.value = next
  activation.value = next.activationState
  notice.value = ''
  activationPending.value = null
  changePending.value = null
  passwordPending.value = null
  if (next.activationState === 'must_change') {
    passwordForm.currentPassword = ''
    passwordForm.newPassword = ''
    passwordForm.confirmPassword = ''
    phase.value = 'change'
    return
  }
  if (next.activationState === 'pending_email') {
    phase.value = 'pending'
    return
  }
  phase.value = 'home'
  profile.value = null
  void loadProfile()
}

// 个人中心资料只读，邮箱仅展示已验证地址；发码不会取消这次加载。
async function loadProfile() {
  if (activation.value !== 'active') {
    return
  }
  const { signal, gen } = beginProfile()
  try {
    const next = await accountApi.profile(signal)
    if (gen !== profileGeneration) {
      return
    }
    profile.value = next
  } catch (error) {
    if (profileAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    notice.value = messageOf(error)
  }
}

async function restore() {
  const { signal, gen } = beginAuth()
  try {
    const view = await sessionApi.current(signal)
    if (gen !== authGeneration) {
      return
    }
    apply(view)
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('')
      return
    }
    resetToLogin(messageOf(error))
  }
}

async function submitLogin() {
  if (!loginForm.login.trim() || !loginForm.password) {
    notice.value = '请填写学号或工号与密码'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    const view = await sessionApi.login(loginForm.login, loginForm.password, signal)
    if (gen !== authGeneration) {
      return
    }
    loginForm.password = ''
    apply(view)
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    notice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

// 首次改密只核验当前密码；日常改密必须同时提交原邮箱验证码。
async function submitPassword() {
  const firstChange = phase.value === 'change'
  if (passwordForm.newPassword !== passwordForm.confirmPassword) {
    notice.value = '两次输入的新密码不一致'
    return
  }
  if (!firstChange) {
    if (!passwordPending.value) {
      passwordNotice.value = '请先发送改密验证码'
      return
    }
    if (!passwordForm.code) {
      passwordNotice.value = '请输入收到的验证码'
      return
    }
  }
  const verification = passwordPending.value
    ? { verificationId: passwordPending.value.verificationId, code: passwordForm.code }
    : undefined
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    const view = await sessionApi.changePassword(
      passwordForm.currentPassword,
      passwordForm.newPassword,
      firstChange ? undefined : verification,
      signal,
    )
    if (gen !== authGeneration) {
      return
    }
    passwordForm.currentPassword = ''
    passwordForm.newPassword = ''
    passwordForm.confirmPassword = ''
    passwordForm.code = ''
    passwordPending.value = null
    passwordNotice.value = firstChange ? '' : '密码已更新，其他设备需重新登录。'
    apply(view)
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    if (error instanceof ApiError && error.status === 409) {
      passwordPending.value = null
      passwordNotice.value = '验证请求已失效，请重新发送验证码'
      return
    }
    if (firstChange) {
      notice.value = messageOf(error)
    } else {
      passwordNotice.value = messageOf(error)
    }
  } finally {
    finish(gen)
  }
}

// 申请改密验证码：限频或失败时保留原有请求与已填内容。
async function requestPasswordCode() {
  passwordNotice.value = ''
  if (!passwordForm.currentPassword) {
    passwordNotice.value = '请填写当前密码'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    const pending = await accountApi.requestEmailVerification(
      passwordForm.currentPassword,
      '',
      'change_password',
      signal,
    )
    if (gen !== authGeneration) {
      return
    }
    passwordPending.value = pending
    passwordForm.code = ''
    passwordNotice.value = '验证码已发送至已验证邮箱。'
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    // 429 与其他失败都保留原请求和输入框，用户可直接重试。
    passwordNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

// 待绑阶段：申请激活码并确认目标邮箱。中断后重新登录仍停在本页。
async function requestActivationCode() {
  emailNotice.value = ''
  if (!pendingForm.currentPassword || !pendingForm.targetEmail) {
    emailNotice.value = '请填写当前密码与目标邮箱'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    const targetEmail = pendingForm.targetEmail
    const pending = await accountApi.requestEmailVerification(
      pendingForm.currentPassword,
      targetEmail,
      'activate',
      signal,
    )
    if (gen !== authGeneration) {
      return
    }
    activationPending.value = { ...pending, targetEmail }
    pendingForm.code = ''
    emailNotice.value = `验证码已发送至 ${targetEmail}，请在有效期前输入。`
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    emailNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

async function confirmActivation() {
  if (!activationPending.value) {
    return
  }
  if (!pendingForm.code) {
    emailNotice.value = '请输入收到的验证码'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    const next = await accountApi.confirmEmailVerification(
      activationPending.value.verificationId,
      activationPending.value.targetEmail,
      pendingForm.code,
      undefined,
      signal,
    )
    if (gen !== authGeneration) {
      return
    }
    activationPending.value = null
    pendingForm.currentPassword = ''
    pendingForm.code = ''
    profile.value = next
    activation.value = 'active'
    emailNotice.value = ''
    notice.value = ''
    submitting.value = false
    newPage()
    phase.value = 'home'
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    if (error instanceof ApiError && error.status === 409) {
      activationPending.value = null
      emailNotice.value = '验证请求已失效，请重新发送验证码'
      return
    }
    emailNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

// 换绑需要新地址码与原地址码各一封，任一不符都不改动绑定。
async function requestEmailCode() {
  emailNotice.value = ''
  if (!emailForm.currentPassword || !emailForm.targetEmail) {
    emailNotice.value = '请填写当前密码与目标邮箱'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    const targetEmail = emailForm.targetEmail
    const pending = await accountApi.requestEmailVerification(
      emailForm.currentPassword,
      targetEmail,
      'change_email',
      signal,
    )
    if (gen !== authGeneration) {
      return
    }
    changePending.value = { ...pending, targetEmail }
    emailForm.code = ''
    emailForm.oldCode = ''
    emailNotice.value = `验证码已分别发送至原邮箱与 ${targetEmail}。`
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    emailNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

async function confirmEmailChange() {
  if (!changePending.value) {
    return
  }
  if (!emailForm.code || !emailForm.oldCode) {
    emailNotice.value = '请填写两封邮件中的验证码'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    const next = await accountApi.confirmEmailVerification(
      changePending.value.verificationId,
      changePending.value.targetEmail,
      emailForm.code,
      emailForm.oldCode,
      signal,
    )
    if (gen !== authGeneration) {
      return
    }
    changePending.value = null
    emailForm.currentPassword = ''
    emailForm.targetEmail = ''
    emailForm.code = ''
    emailForm.oldCode = ''
    profile.value = next
    emailNotice.value = '邮箱已更换，下次登录显示新地址。'
    submitting.value = false
    newPage()
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    if (error instanceof ApiError && error.status === 409) {
      changePending.value = null
      emailNotice.value = '验证请求已失效，请重新发送验证码'
      return
    }
    emailNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

async function requestRecovery() {
  if (!recoveryForm.login.trim()) {
    recoveryNotice.value = '请填写学号或工号'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    await recoveryApi.request(recoveryForm.login, signal)
    if (gen !== authGeneration) {
      return
    }
    recoveryNotice.value = '如账号可找回，验证码已发送至已验证邮箱。'
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    recoveryNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

async function confirmRecovery() {
  if (!recoveryForm.code || !recoveryForm.newPassword) {
    recoveryNotice.value = '请填写验证码与新密码'
    return
  }
  const { signal, gen } = beginAuth()
  submitting.value = true
  try {
    await recoveryApi.confirm(recoveryForm.login, recoveryForm.code, recoveryForm.newPassword, signal)
    if (gen !== authGeneration) {
      return
    }
    resetToLogin('密码已重设，请使用新密码登录')
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    recoveryNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

async function logout() {
  // 退出前取消所有未完成请求，避免旧响应把上一位用户的数据写回页面。
  newPage()
  submitting.value = true
  try {
    await sessionApi.logout()
    resetToLogin('已退出登录')
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      // 会话已在服务端失效，等价于退出成功。
      resetToLogin('已退出登录')
      return
    }
    submitting.value = false
    notice.value = '退出失败，请检查网络后重试'
  }
}

onMounted(async () => {
  await restore()
  try {
    const response = await fetch('/healthz')
    const body = response.ok ? await response.json() : null
    health.value = body?.status === 'ok' ? '服务在线' : '服务不可用'
  } catch {
    health.value = '服务不可用'
  }
})
</script>

<template>
  <main>
    <h1>研改</h1>
    <p>课程作业互评与修订平台</p>

    <section v-if="phase === 'checking'" aria-live="polite">
      <p>正在确认登录状态…</p>
    </section>

    <section v-else-if="phase === 'login'">
      <h2>登录</h2>
      <form @submit.prevent="submitLogin">
        <label>
          学号或工号
          <input v-model="loginForm.login" autocomplete="username" required />
        </label>
        <label>
          密码
          <input v-model="loginForm.password" type="password" autocomplete="current-password" required />
        </label>
        <button type="submit" :disabled="submitting">登录</button>
      </form>
      <button type="button" class="secondary" @click="phase = 'recovery'">忘记密码</button>
    </section>

    <section v-else-if="phase === 'recovery'">
      <h2>找回密码</h2>
      <p>验证码只会发送到该账号已验证的邮箱。为保护隐私，无论账号是否存在都显示同一提示。</p>
      <form @submit.prevent="requestRecovery">
        <label>
          学号或工号
          <input v-model="recoveryForm.login" autocomplete="username" required />
        </label>
        <button type="submit" :disabled="submitting">发送验证码</button>
      </form>
      <form @submit.prevent="confirmRecovery">
        <label>
          验证码
          <input v-model="recoveryForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <label>
          新密码
          <input v-model="recoveryForm.newPassword" type="password" autocomplete="new-password" minlength="8" required />
        </label>
        <button type="submit" :disabled="submitting">重设密码</button>
      </form>
      <p v-if="recoveryNotice" role="status">{{ recoveryNotice }}</p>
      <button type="button" class="secondary" @click="resetToLogin('')">返回登录</button>
    </section>

    <section v-else-if="phase === 'change'">
      <h2>首次登录：设置新密码</h2>
      <p>临时密码只能查询会话、修改密码或退出。改密后需要绑定邮箱才能进入课程。</p>
      <form @submit.prevent="submitPassword">
        <label>
          当前密码（临时密码）
          <input v-model="passwordForm.currentPassword" type="password" autocomplete="current-password" required />
        </label>
        <label>
          新密码
          <input v-model="passwordForm.newPassword" type="password" autocomplete="new-password" minlength="8" required />
        </label>
        <label>
          再次输入新密码
          <input v-model="passwordForm.confirmPassword" type="password" autocomplete="new-password" minlength="8" required />
        </label>
        <button type="submit" :disabled="submitting">保存并继续</button>
        <button type="button" class="secondary" :disabled="submitting" @click="logout">退出</button>
      </form>
    </section>

    <section v-else-if="phase === 'pending'">
      <h2>绑定邮箱</h2>
      <p>激活完成前无法访问课程与作业。中断后可用新密码重新登录，继续本页。</p>
      <form @submit.prevent="requestActivationCode">
        <label>
          当前密码
          <input v-model="pendingForm.currentPassword" type="password" autocomplete="current-password" required />
        </label>
        <label>
          目标邮箱
          <input v-model="pendingForm.targetEmail" type="email" autocomplete="email" required />
        </label>
        <button type="submit" :disabled="submitting">发送验证码</button>
      </form>
      <form v-if="activationPending" @submit.prevent="confirmActivation">
        <p>正在验证 {{ activationPending.targetEmail }}，修改目标邮箱需重新发送验证码。</p>
        <label>
          验证码
          <input v-model="pendingForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <button type="submit" :disabled="submitting">确认激活</button>
        <button type="button" class="secondary" :disabled="submitting" @click="requestActivationCode">
          重新发送
        </button>
      </form>
      <p v-if="emailNotice" role="status">{{ emailNotice }}</p>
      <button type="button" class="secondary" :disabled="submitting" @click="logout">退出</button>
    </section>

    <section v-else>
      <h2>个人中心</h2>
      <p>{{ profile?.name ?? session?.name }} · {{ profile?.login ?? session?.login }}（只读）</p>
      <p v-if="!profile" role="status">
        资料尚未加载完成。
        <button type="button" class="secondary" :disabled="submitting" @click="loadProfile">重新加载</button>
      </p>

      <h3>我的课程</h3>
      <ul v-if="profile?.courses.length">
        <li v-for="course in profile.courses" :key="course.courseId">
          {{ course.courseName }}（{{ course.role }}）
        </li>
      </ul>
      <p v-else>暂未加入课程。</p>

      <CourseMembers
        v-if="teachingCourses.length"
        :key="profile?.accountId"
        :courses="teachingCourses"
        @session-expired="resetToLogin('会话已过期，请重新登录')"
      />

      <GrantSettings
        v-if="teachingCourses.length"
        :key="profile?.accountId"
        :courses="teachingCourses"
        @session-expired="resetToLogin('会话已过期，请重新登录')"
      />

      <h3>邮箱</h3>
      <p>已验证邮箱：{{ profile?.email ?? '未绑定' }}</p>
      <form @submit.prevent="requestEmailCode">
        <label>
          当前密码
          <input v-model="emailForm.currentPassword" type="password" autocomplete="current-password" required />
        </label>
        <label>
          新邮箱
          <input v-model="emailForm.targetEmail" type="email" autocomplete="email" required />
        </label>
        <button type="submit" :disabled="submitting">发送验证码</button>
      </form>
      <form v-if="changePending" @submit.prevent="confirmEmailChange">
        <p>正在更换为 {{ changePending.targetEmail }}，修改目标邮箱需重新发送验证码。</p>
        <label>
          新邮箱 {{ changePending.targetEmail }} 收到的验证码
          <input v-model="emailForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <label>
          原邮箱 {{ profile?.email ?? '已验证邮箱' }} 收到的验证码
          <input v-model="emailForm.oldCode" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <button type="submit" :disabled="submitting">确认换绑</button>
        <button type="button" class="secondary" :disabled="submitting" @click="requestEmailCode">
          重新发送
        </button>
      </form>
      <p v-if="emailNotice" role="status">{{ emailNotice }}</p>

      <h3>修改密码</h3>
      <form @submit.prevent="requestPasswordCode">
        <label>
          当前密码
          <input v-model="passwordForm.currentPassword" type="password" autocomplete="current-password" required />
        </label>
        <button type="submit" :disabled="submitting">发送改密验证码</button>
      </form>
      <form @submit.prevent="submitPassword">
        <label>
          邮箱验证码
          <input v-model="passwordForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <label>
          新密码
          <input v-model="passwordForm.newPassword" type="password" autocomplete="new-password" minlength="8" required />
        </label>
        <label>
          再次输入新密码
          <input v-model="passwordForm.confirmPassword" type="password" autocomplete="new-password" minlength="8" required />
        </label>
        <button type="submit" :disabled="submitting">保存新密码</button>
      </form>
      <p v-if="passwordNotice" role="status">{{ passwordNotice }}</p>

      <button type="button" :disabled="submitting" @click="logout">退出登录</button>
    </section>

    <p v-if="notice" role="alert">{{ notice }}</p>
    <p role="status">{{ health }}</p>
  </main>
</template>

<style>
body {
  margin: 2rem;
  font-family: 'Instrument Sans', system-ui, sans-serif;
}

form {
  display: grid;
  gap: 0.75rem;
  max-width: 22rem;
}

label {
  display: grid;
  gap: 0.25rem;
}

input {
  padding: 0.4rem 0.5rem;
  font: inherit;
}

button {
  padding: 0.45rem 0.9rem;
  font: inherit;
  width: fit-content;
}

button.secondary {
  background: transparent;
}

[role='alert'] {
  color: #a12222;
}
</style>
