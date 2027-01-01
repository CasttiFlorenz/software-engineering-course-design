export type Role = 'student' | 'teacher' | 'ta'

export interface CourseRole {
  courseId: number
  courseName: string
  role: Role
  canManageAssignments: boolean
}

// 客户端只按 activationState 判定阶段，mustChangePassword 仅作旧字段兼容。
export type ActivationState = 'must_change' | 'pending_email' | 'active'

export type EmailPurpose = 'activate' | 'change_email' | 'change_password'

export interface SessionView {
  mustChangePassword: boolean
  activationState: ActivationState
  expiresAt: string
  accountId?: number
  name?: string
  login?: string
  courses?: CourseRole[]
}

export interface PasswordCode {
  verificationId: number
  code: string
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details?: { fields?: string[]; field?: string; currentVersionNo?: number },
  ) {
    super(message)
  }
}

export async function request<T>(path: string, init?: RequestInit, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, {
    credentials: 'same-origin',
    headers: init?.body ? { 'Content-Type': 'application/json' } : undefined,
    ...init,
    signal,
  })
  if (response.status === 204) {
    return undefined as T
  }
  const data = await response.json().catch(() => null)
  if (!response.ok) {
    // 服务异常时不展示网关或数据库的原始错误。
    const message = response.status >= 500
      ? '服务暂时不可用，请稍后重试'
      : data?.message ?? '请求失败'
    throw new ApiError(response.status, data?.code ?? 'UNKNOWN', message, data?.details)
  }
  return data as T
}

// 登录、恢复会话、改密与退出统一走这里，401 由界面转为重新登录。
export const sessionApi = {
  current: (signal?: AbortSignal) => request<SessionView>('/api/session', undefined, signal),
  login: (login: string, password: string, signal?: AbortSignal) =>
    request<SessionView>(
      '/api/session',
      { method: 'POST', body: JSON.stringify({ login, password }) },
      signal,
    ),
  changePassword: (
    currentPassword: string,
    newPassword: string,
    verification?: PasswordCode,
    signal?: AbortSignal,
  ) =>
    request<SessionView>(
      '/api/me/password',
      {
        method: 'PUT',
        body: JSON.stringify({
          currentPassword,
          newPassword,
          ...(verification
            ? { verificationId: verification.verificationId, code: verification.code }
            : {}),
        }),
      },
      signal,
    ),
  logout: () => request<void>('/api/session', { method: 'DELETE' }),
}

export interface Profile {
  accountId: number
  login: string
  name: string
  courses: CourseRole[]
  email: string | null
}

export interface EmailPending {
  verificationId: number
  expiresAt: string
}

// 个人中心只开放邮箱与密码：姓名、学号或工号与课程由服务端只读返回。
export const accountApi = {
  profile: (signal?: AbortSignal) => request<Profile>('/api/me', undefined, signal),
  requestEmailVerification: (
    currentPassword: string,
    targetEmail: string,
    purpose: EmailPurpose,
    signal?: AbortSignal,
  ) =>
    request<EmailPending>(
      '/api/me/email-verifications',
      { method: 'POST', body: JSON.stringify({ purpose, currentPassword, targetEmail }) },
      signal,
    ),
  confirmEmailVerification: (
    verificationId: number,
    targetEmail: string,
    code: string,
    oldCode?: string,
    signal?: AbortSignal,
  ) =>
    request<Profile>(
      `/api/me/email-verifications/${verificationId}/confirm`,
      {
        method: 'POST',
        body: JSON.stringify(oldCode ? { targetEmail, code, oldCode } : { targetEmail, code }),
      },
      signal,
    ),
}

// 找回密码不询问绑定状态，申请始终得到同一答复。
export const recoveryApi = {
  request: (login: string, signal?: AbortSignal) =>
    request<void>('/api/password-recovery', { method: 'POST', body: JSON.stringify({ login }) }, signal),
  confirm: (login: string, code: string, newPassword: string, signal?: AbortSignal) =>
    request<void>(
      '/api/password-recovery/confirm',
      { method: 'POST', body: JSON.stringify({ login, code, newPassword }) },
      signal,
    ),
}
