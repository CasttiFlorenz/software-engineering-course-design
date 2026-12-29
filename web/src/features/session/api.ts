export type Role = 'student' | 'teacher' | 'ta'

export interface CourseRole {
  courseId: number
  courseName: string
  role: Role
}

export interface SessionView {
  mustChangePassword: boolean
  expiresAt: string
  accountId?: number
  name?: string
  login?: string
  courses?: CourseRole[]
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message)
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    credentials: 'same-origin',
    headers: init?.body ? { 'Content-Type': 'application/json' } : undefined,
    ...init,
  })
  if (response.status === 204) {
    return undefined as T
  }
  const data = await response.json().catch(() => null)
  if (!response.ok) {
    throw new ApiError(response.status, data?.code ?? 'UNKNOWN', data?.message ?? '请求失败')
  }
  return data as T
}

// 登录、恢复会话、首次改密与退出统一走这里，401 由界面转为重新登录。
export const sessionApi = {
  current: () => request<SessionView>('/api/session'),
  login: (login: string, password: string) =>
    request<SessionView>('/api/session', {
      method: 'POST',
      body: JSON.stringify({ login, password }),
    }),
  changePassword: (currentPassword: string, newPassword: string) =>
    request<SessionView>('/api/me/password', {
      method: 'PUT',
      body: JSON.stringify({ currentPassword, newPassword }),
    }),
  logout: () => request<void>('/api/session', { method: 'DELETE' }),
}
