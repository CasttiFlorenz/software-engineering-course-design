<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import {
  ApiError,
  accountApi,
  sessionApi,
  type EmailPending,
  type Profile,
  type SessionView,
} from './features/session/api'

type Phase = 'checking' | 'login' | 'change' | 'home'

const phase = ref<Phase>('checking')
const session = ref<SessionView | null>(null)
const profile = ref<Profile | null>(null)
const pending = ref<EmailPending | null>(null)
const notice = ref('')
const emailNotice = ref('')
const submitting = ref(false)
const health = ref('')

const loginForm = reactive({ login: '', password: '' })
const passwordForm = reactive({ currentPassword: '', newPassword: '', confirmPassword: '' })
const emailForm = reactive({ currentPassword: '', targetEmail: '', code: '' })

function messageOf(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message
  }
  return '网络异常，请稍后重试'
}

// 任何接口返回 401 都回到登录页，并清空上一位用户的个人信息。
function resetToLogin(message: string) {
  session.value = null
  profile.value = null
  pending.value = null
  emailNotice.value = ''
  loginForm.login = ''
  loginForm.password = ''
  passwordForm.currentPassword = ''
  passwordForm.newPassword = ''
  passwordForm.confirmPassword = ''
  emailForm.currentPassword = ''
  emailForm.targetEmail = ''
  emailForm.code = ''
  notice.value = message
  phase.value = 'login'
}

function apply(next: SessionView) {
  session.value = next
  notice.value = ''
  if (next.mustChangePassword) {
    passwordForm.currentPassword = ''
    phase.value = 'change'
    return
  }
  phase.value = 'home'
  void loadProfile()
}

// 个人中心资料只读，邮箱仅展示已验证地址。
async function loadProfile() {
  try {
    profile.value = await accountApi.profile()
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    notice.value = messageOf(error)
  }
}

async function restore() {
  try {
    apply(await sessionApi.current())
  } catch (error) {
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
  submitting.value = true
  try {
    apply(await sessionApi.login(loginForm.login, loginForm.password))
    loginForm.password = ''
  } catch (error) {
    notice.value = messageOf(error)
  } finally {
    submitting.value = false
  }
}

async function submitPassword() {
  if (passwordForm.newPassword !== passwordForm.confirmPassword) {
    notice.value = '两次输入的新密码不一致'
    return
  }
  submitting.value = true
  try {
    apply(await sessionApi.changePassword(passwordForm.currentPassword, passwordForm.newPassword))
    passwordForm.currentPassword = ''
    passwordForm.newPassword = ''
    passwordForm.confirmPassword = ''
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    notice.value = messageOf(error)
  } finally {
    submitting.value = false
  }
}

// 发送验证码：失败时保留原邮箱与表单，用户可直接重试。
async function requestEmailCode() {
  emailNotice.value = ''
  if (!emailForm.currentPassword || !emailForm.targetEmail) {
    emailNotice.value = '请填写当前密码与目标邮箱'
    return
  }
  submitting.value = true
  try {
    pending.value = await accountApi.requestEmailVerification(emailForm.currentPassword, emailForm.targetEmail)
    emailForm.code = ''
    emailNotice.value = `验证码已发送至 ${emailForm.targetEmail}，请在有效期前输入。`
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    pending.value = null
    emailNotice.value = messageOf(error)
  } finally {
    submitting.value = false
  }
}

async function confirmEmail() {
  if (!pending.value) {
    return
  }
  if (!emailForm.code) {
    emailNotice.value = '请输入收到的验证码'
    return
  }
  submitting.value = true
  try {
    profile.value = await accountApi.confirmEmailVerification(
      pending.value.verificationId,
      emailForm.targetEmail,
      emailForm.code,
    )
    pending.value = null
    emailForm.currentPassword = ''
    emailForm.code = ''
    emailNotice.value = '邮箱已验证，下次登录时显示该地址。'
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      resetToLogin('会话已过期，请重新登录')
      return
    }
    emailNotice.value = messageOf(error)
  } finally {
    submitting.value = false
  }
}

async function logout() {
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
    notice.value = '退出失败，请检查网络后重试'
  } finally {
    submitting.value = false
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
    </section>

    <section v-else-if="phase === 'change'">
      <h2>首次登录：设置新密码</h2>
      <p>临时密码只能查询会话、修改密码或退出。改密前无法访问课程与作业。</p>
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
        <button type="submit" :disabled="submitting">保存并进入</button>
        <button type="button" class="secondary" :disabled="submitting" @click="logout">退出</button>
      </form>
    </section>

    <section v-else>
      <h2>个人中心</h2>
      <p>{{ profile?.name ?? session?.name }} · {{ profile?.login ?? session?.login }}（只读）</p>

      <h3>我的课程</h3>
      <ul v-if="profile?.courses.length">
        <li v-for="course in profile.courses" :key="course.courseId">
          {{ course.courseName }}（{{ course.role }}）
        </li>
      </ul>
      <p v-else>暂未加入课程。</p>

      <h3>邮箱</h3>
      <p>已验证邮箱：{{ profile?.email ?? '未绑定' }}</p>
      <form @submit.prevent="requestEmailCode">
        <label>
          当前密码
          <input v-model="emailForm.currentPassword" type="password" autocomplete="current-password" required />
        </label>
        <label>
          目标邮箱
          <input v-model="emailForm.targetEmail" type="email" autocomplete="email" required />
        </label>
        <button type="submit" :disabled="submitting">发送验证码</button>
      </form>
      <form v-if="pending" @submit.prevent="confirmEmail">
        <label>
          验证码
          <input v-model="emailForm.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
        </label>
        <button type="submit" :disabled="submitting">确认绑定</button>
        <button type="button" class="secondary" :disabled="submitting" @click="requestEmailCode">
          重新发送
        </button>
      </form>
      <p v-if="emailNotice" role="status">{{ emailNotice }}</p>

      <h3>修改密码</h3>
      <form @submit.prevent="submitPassword">
        <label>
          当前密码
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
        <button type="submit" :disabled="submitting">保存新密码</button>
      </form>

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
