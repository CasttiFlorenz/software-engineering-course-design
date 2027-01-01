import { request } from '../session/api'

export interface Requirements {
  title: string
  description: string
  format: { allowedExtensions: string[]; maxSizeBytes: number }
  deadline: string
  timezone: string
  criteria: { id?: number; name: string; description: string }[]
}

export interface Summary {
  id: number
  title: string
  deadline: string
  currentVersionNo: number
  currentRequirementVersionId: number | null
  hasRevision: boolean
  updatedAt: string
}

export interface Assignment extends Requirements, Omit<Summary, 'hasRevision'> {
  courseId: number
  status: 'draft' | 'published'
  allowReplacement: boolean
  draftVersion?: number
  publishedAt: string | null
  revisionSummary: string | null
}

export interface Version extends Requirements {
  requirementVersionId: number
  versionNo: number
  publishedAt: string
  summary: string | null
}

export type Revision = Partial<Requirements> & { baseVersion: number; summary: string }

const course = (id: number) => `/api/courses/${id}/assignments`
const item = (id: number) => `/api/assignments/${id}`
const send = (url: string, method: string, body: Requirements | Revision | undefined, signal: AbortSignal, version?: number) => {
  const headers = new Headers()
  if (body) headers.set('Content-Type', 'application/json')
  if (version !== undefined) headers.set('X-Draft-Version', String(version))
  return request<Assignment>(url, { method, headers, body: JSON.stringify(body) }, signal)
}

export const assignments = {
  list: (id: number, signal: AbortSignal) => request<Summary[]>(course(id), undefined, signal),
  get: (id: number, signal: AbortSignal) => request<Assignment>(item(id), undefined, signal),
  history: (id: number, signal: AbortSignal) => request<Version[]>(item(id) + '/revisions', undefined, signal),
  create: (id: number, draft: Requirements, signal: AbortSignal) => send(course(id), 'POST', draft, signal),
  save: (base: Assignment, draft: Requirements, signal: AbortSignal) => send(item(base.id), 'PUT', draft, signal, base.draftVersion),
  publish: (base: Assignment, signal: AbortSignal) => send(item(base.id) + '/publish', 'POST', undefined, signal, base.draftVersion),
  revise: (id: number, change: Revision, signal: AbortSignal) => send(item(id) + '/revisions', 'POST', change, signal),
}

export function dateLabel(iso: string, zone?: string) {
  if (!iso || !Number.isFinite(Date.parse(iso))) return '暂未设置'
  const date = new Date(iso)
  try {
    return date.toLocaleString('zh-CN', { timeZone: zone, hour12: false })
  } catch {
    // 浏览器的时区库可能比服务器旧。保留 UTC 偏移，避免把本机时间误标为作业时间。
    return date.toISOString()
  }
}
