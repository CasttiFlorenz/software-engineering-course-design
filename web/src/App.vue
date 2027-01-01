<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { BookOpen, ShieldCheck, UserRound, LogOut, BookOpenCheck, KeyRound, Mail, LoaderCircle, ArrowLeft } from '@lucide/vue'
import GrantSettings from './features/access/GrantSettings.vue'
import Coursework from './features/assignment/Coursework.vue'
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

// 发码时把邮箱一起保存：确认必须使用发码时的目标，而不是输入框的当前值。
interface PendingCode extends EmailPending {
  targetEmail: string
}

const phase = ref<Phase>('checking')
const activation = ref<ActivationState | null>(null)
const session = ref<SessionView | null>(null)
const profile = ref<Profile | null>(null)
type AccountView = 'overview' | 'email' | 'password'
const accountView = ref<AccountView>('overview')
const roleNames = { teacher: '教师', ta: '助教', student: '学生' }
const accountHeading = ref<HTMLElement | null>(null)

function showAccount(view: AccountView) {
  accountView.value = view
  passwordPending.value = null
  changePending.value = null
  passwordNotice.value = ''
  emailNotice.value = ''
  Object.assign(passwordForm, { currentPassword: '', newPassword: '', confirmPassword: '', code: '' })
  Object.assign(emailForm, { currentPassword: '', targetEmail: '', code: '', oldCode: '' })
  void nextTick(() => {
    accountHeading.value?.focus({ preventScroll: true })
    window.scrollTo(0, 0)
  })
}

function navigatePanel(title: string) {
  if (panel.value === '个人中心' && accountView.value !== 'overview') {
    if (submitting.value) return
    showAccount('overview')
  }
  panel.value = title
  window.scrollTo(0, 0)
}
const panel = ref('课程作业')
const links = [
  ['课程作业', BookOpen],
  ['助教授权', ShieldCheck],
  ['个人中心', UserRound],
] as const
const activeForm = ref('')
const teachingCourses = computed(() => (profile.value?.courses ?? []).filter((course) => course.role === 'teacher'))
const activationPending = ref<PendingCode | null>(null)
const changePending = ref<PendingCode | null>(null)
const passwordPending = ref<EmailPending | null>(null)
const notice = ref('')
const emailNotice = ref('')
const passwordNotice = ref('')
const recoveryNotice = ref('')
const submitting = ref(false)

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
  accountView.value = 'overview'
  panel.value = '课程作业'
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
      resetToLogin('登录已过期，请重新登录')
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
      passwordNotice.value = '请先发送验证码'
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
      resetToLogin('登录已过期，请重新登录')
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
    passwordNotice.value = '验证码已发送。'
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('登录已过期，请重新登录')
      return
    }
    // 429 与其他失败都保留原请求和输入框，用户可直接重试。
    passwordNotice.value = messageOf(error)
  } finally {
    finish(gen)
  }
}

// 待绑阶段：申请激活码并确认邮箱。中断后重新登录仍停在本页。
async function requestActivationCode() {
  emailNotice.value = ''
  if (!pendingForm.currentPassword || !pendingForm.targetEmail) {
    emailNotice.value = '请填写密码和邮箱'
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
    emailNotice.value = `验证码已发送。`
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('登录已过期，请重新登录')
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
      resetToLogin('登录已过期，请重新登录')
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
    emailNotice.value = '请填写密码和邮箱'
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
    emailNotice.value = `验证码已发送至新旧邮箱。`
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('登录已过期，请重新登录')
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
    emailNotice.value = '邮箱已更换'
    submitting.value = false
    newPage()
  } catch (error) {
    if (authAborted(error, gen)) {
      return
    }
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('登录已过期，请重新登录')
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
    recoveryNotice.value = '如账号可找回，验证码已发送。'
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
    resetToLogin('')
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      // 会话已在服务端失效，等价于退出成功。
      resetToLogin('')
      return
    }
    submitting.value = false
    notice.value = '退出失败，请检查网络后重试'
  }
}

onMounted(restore)
</script>

<template>
  <main :class="phase === 'home' ? 'workspace' : 'auth'">
    <aside v-if="phase !== 'home'" class="cover">
      <BookOpenCheck :size="54" aria-hidden="true" />
      <h1>研改</h1>
      <p>课程作业互评与修订平台</p>
    </aside>

    <section v-if="phase === 'checking'" aria-live="polite">
      <p>加载中…</p>
    </section>

    <section v-else-if="phase === 'login'">
      <h2>登录</h2>
      <form @submit.capture="activeForm = 'submitLogin'" @submit.prevent="submitLogin">
        <label>
          学号或工号
          <input v-model="loginForm.login" autocomplete="username" required />
        </label>
        <label>
          密码
          <input v-model="loginForm.password" type="password" autocomplete="current-password" required />
        </label>
        <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'submitLogin'">
          <LoaderCircle v-if="submitting && activeForm === 'submitLogin'" class="spin" aria-hidden="true" />
          {{ submitting ? '登录中…' : '登录' }}
        </button>
      </form>
      <button type="button" class="secondary" @click="phase = 'recovery'">忘记密码</button>
    </section>

    <section v-else-if="phase === 'recovery'">
      <h2>找回密码</h2>
      <form @submit.capture="activeForm = 'requestRecovery'" @submit.prevent="requestRecovery">
        <label>
          学号或工号
          <input v-model="recoveryForm.login" autocomplete="username" required />
        </label>
        <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'requestRecovery'">
          <LoaderCircle v-if="submitting && activeForm === 'requestRecovery'" class="spin" aria-hidden="true" />
          发送验证码
        </button>
      </form>
      <form @submit.capture="activeForm = 'confirmRecovery'" @submit.prevent="confirmRecovery">
        <label>
          验证码
          <input v-model="recoveryForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <label>
          新密码
          <input v-model="recoveryForm.newPassword" type="password" autocomplete="new-password" minlength="8" required />
        </label>
        <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'confirmRecovery'">
          <LoaderCircle v-if="submitting && activeForm === 'confirmRecovery'" class="spin" aria-hidden="true" />
          重设密码
        </button>
      </form>
      <p v-if="recoveryNotice" role="status">{{ recoveryNotice }}</p>
      <button type="button" class="secondary" @click="resetToLogin('')">返回登录</button>
    </section>

    <section v-else-if="phase === 'change'">
      <h2>设置新密码</h2>
      <p>设置密码后，请绑定邮箱。</p>
      <form @submit.capture="activeForm = 'submitPassword'" @submit.prevent="submitPassword">
        <label>
          临时密码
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
        <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'submitPassword'">
          <LoaderCircle v-if="submitting && activeForm === 'submitPassword'" class="spin" aria-hidden="true" />
          保存并继续
        </button>
        <button type="button" class="secondary" :disabled="submitting" @click="logout">退出</button>
      </form>
    </section>

    <section v-else-if="phase === 'pending'">
      <h2>绑定邮箱</h2>
      <p>验证邮箱后即可进入课程。</p>
      <form @submit.capture="activeForm = 'requestActivationCode'" @submit.prevent="requestActivationCode">
        <label>
          当前密码
          <input v-model="pendingForm.currentPassword" type="password" autocomplete="current-password" required />
        </label>
        <label>
          邮箱
          <input v-model="pendingForm.targetEmail" type="email" autocomplete="email" required />
        </label>
        <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'requestActivationCode'">
          <LoaderCircle v-if="submitting && activeForm === 'requestActivationCode'" class="spin" aria-hidden="true" />
          {{ activationPending && pendingForm.targetEmail === activationPending.targetEmail ? '重新发送' : '发送验证码' }}
        </button>
      </form>
      <form v-if="activationPending && pendingForm.targetEmail === activationPending.targetEmail" @submit.capture="activeForm = 'confirmActivation'" @submit.prevent="confirmActivation">
        <label>
          验证码
          <input v-model="pendingForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'confirmActivation'">
          <LoaderCircle v-if="submitting && activeForm === 'confirmActivation'" class="spin" aria-hidden="true" />
          确认激活
        </button>
      </form>
      <p v-if="emailNotice" role="status">{{ emailNotice }}</p>
      <button type="button" class="secondary" :disabled="submitting" @click="logout">退出</button>
    </section>

    <section v-else>
      <nav class="rail" aria-label="主导航">
        <strong>研改</strong>
        <template v-for="[title, icon] in links" :key="title">
          <button v-if="title !== '助教授权' || teachingCourses.length"
            :aria-current="panel === title ? 'page' : undefined" :disabled="submitting" @click="navigatePanel(title)">
            <component :is="icon" :size="23" aria-hidden="true" />
            {{ title }}
          </button>
        </template>
        <button :disabled="submitting" @click="logout"><LogOut :size="19" aria-hidden="true" />退出登录</button>
      </nav>
      <header class="page-head">
        <div id="course-toggle" v-show="panel === '课程作业'"></div><h1 :key="panel">{{ panel }}</h1>
        <button class="secondary user" :disabled="submitting" @click="navigatePanel('个人中心')"><span aria-hidden="true">{{ (profile?.name ?? session?.name ?? "").slice(0,1) }}</span>{{ profile?.name ?? session?.name }}</button>
      </header>
      <p v-if="!profile && !notice" role="status">
        加载中…
      </p>

      <div data-pane v-show="panel === '课程作业'">
      <Coursework
        v-if="profile"
        :key="profile.accountId"
        :courses="profile.courses"
        @session-expired="resetToLogin('登录已过期，请重新登录')"
      />
      </div>

      <div data-pane v-show="panel === '助教授权'">
      <GrantSettings
        v-if="teachingCourses.length"
        :key="profile?.accountId"
        :courses="teachingCourses"
        @session-expired="resetToLogin('登录已过期，请重新登录')"
      />
      </div>

      <div data-pane v-if="panel === '个人中心'" class="account">
        <section v-if="accountView === 'overview' && profile" class="overview">
          <h2 ref="accountHeading" tabindex="-1">个人信息</h2>
          <dl>
            <div><dt>姓名</dt><dd>{{ profile.name }}</dd></div>
            <div><dt>学号或工号</dt><dd>{{ profile.login }}</dd></div>
            <div>
              <dt>课程与身份</dt>
              <dd>
                <span v-if="!profile.courses.length">暂未加入课程</span>
                <div v-for="course in profile.courses" :key="course.courseId" class="membership">
                  {{ course.courseName }} <span>{{ roleNames[course.role] }}</span>
                </div>
              </dd>
            </div>
          </dl>
          <h2>账号安全</h2>
          <dl>
            <div>
              <dt><Mail aria-hidden="true" />绑定邮箱</dt>
              <dd>{{ profile.email ?? '未绑定' }}</dd>
              <dd><button @click="showAccount('email')">更换邮箱</button></dd>
            </div>
            <div>
              <dt><KeyRound aria-hidden="true" />登录密码</dt>
              <dd class="password-action"><button @click="showAccount('password')">修改密码</button></dd>
            </div>
          </dl>
        </section>
        <template v-else-if="accountView !== 'overview'">
          <button class="back" :disabled="submitting" @click="showAccount('overview')">
            <ArrowLeft aria-hidden="true" />返回个人信息
          </button>
          <h2 ref="accountHeading" tabindex="-1">{{ accountView === 'email' ? '更换邮箱' : '修改密码' }}</h2>
          <section v-if="accountView === 'email'">
            <p>当前邮箱：{{ profile?.email ?? '未绑定' }}</p>
            <form @submit.capture="activeForm = 'requestEmailCode'" @submit.prevent="requestEmailCode">
              <label>
                当前密码
                <input v-model="emailForm.currentPassword" type="password" autocomplete="current-password" required />
              </label>
              <label>
                新邮箱
                <input v-model="emailForm.targetEmail" type="email" autocomplete="email" required />
              </label>
              <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'requestEmailCode'">
                <LoaderCircle v-if="submitting && activeForm === 'requestEmailCode'" class="spin" aria-hidden="true" />
                {{ changePending && emailForm.targetEmail === changePending.targetEmail ? '重新发送' : '发送验证码' }}
              </button>
            </form>
            <form v-if="changePending && emailForm.targetEmail === changePending.targetEmail" @submit.capture="activeForm = 'confirmEmailChange'" @submit.prevent="confirmEmailChange">
              <label>
                新邮箱验证码（{{ changePending.targetEmail }}）
                <input v-model="emailForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
              </label>
              <label>
                原邮箱验证码
                <input v-model="emailForm.oldCode" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
              </label>
              <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'confirmEmailChange'">
                <LoaderCircle v-if="submitting && activeForm === 'confirmEmailChange'" class="spin" aria-hidden="true" />
                确认换绑
              </button>
            </form>
            <p v-if="emailNotice" role="status">{{ emailNotice }}</p>

          </section>
          <section v-else>
            <form @submit.capture="activeForm = 'requestPasswordCode'" @submit.prevent="requestPasswordCode">
              <label>
                当前密码
                <input v-model="passwordForm.currentPassword" type="password" autocomplete="current-password" required />
              </label>
              <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'requestPasswordCode'">
                <LoaderCircle v-if="submitting && activeForm === 'requestPasswordCode'" class="spin" aria-hidden="true" />
                发送验证码
              </button>
            </form>
            <form v-if="passwordPending" @submit.capture="activeForm = 'submitPassword'" @submit.prevent="submitPassword">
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
              <button type="submit" class="primary" :disabled="submitting" :aria-busy="submitting && activeForm === 'submitPassword'">
                <LoaderCircle v-if="submitting && activeForm === 'submitPassword'" class="spin" aria-hidden="true" />
                保存新密码
              </button>
            </form>
            <p v-if="passwordNotice" role="status">{{ passwordNotice }}</p>
          </section>
        </template>
      </div>
    </section>

    <p v-if="notice" role="alert">
      {{ notice }}
      <button v-if="phase === 'home' && !profile" :disabled="submitting" @click="notice = ''; loadProfile()">重试</button>
    </p>
  </main>
</template>

<style src="./workspace.css"></style>
