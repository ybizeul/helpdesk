const API_BASE = '/api/v1'

let authToken: string | null = null

export function setAuthToken(token: string | null) {
  authToken = token
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  // For FormData the browser sets the multipart Content-Type (with its boundary).
  const headers: Record<string, string> = options?.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }
  if (authToken) headers['Authorization'] = `Bearer ${authToken}`
  const res = await fetch(`${API_BASE}${path}`, {
    headers,
    ...options,
  })
  if (res.status === 401) {
    localStorage.removeItem('token')
    window.location.reload()
    throw new Error('Session expired')
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error?.message || res.statusText)
  }
  if (res.status === 204) return undefined as T
  return res.json()
}

async function requestWithout401Reload<T>(path: string, options?: RequestInit): Promise<T> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (authToken) headers['Authorization'] = `Bearer ${authToken}`
  const res = await fetch(`${API_BASE}${path}`, {
    headers,
    ...options,
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error?.message || res.statusText)
  }
  if (res.status === 204) return undefined as T
  return res.json()
}

export interface CustomerCase {
  id: string
  number: number
  subject: string
  mailbox_id?: string
  status: string
  role: 'requester' | 'participant'
  messages: number
  private_notes: number
  attachments: number
  erased?: boolean
  created_at: string
  updated_at: string
}

interface CustomerTotals { cases: number; messages: number; attachments: number }

export interface CustomerLookup {
  email: string
  requester: CustomerTotals
  participant: CustomerTotals
  cases: CustomerCase[]
}

export interface CustomerErase {
  email: string
  mode: 'delete' | 'anonymize'
  dry_run: boolean
  cases: number
  messages: number
  attachments: number
  deleted: number
  anonymized: number
  failed: number
  purge_mail: boolean
  mail_messages: number
  mail_purged: number
  mail_skipped: string[]
  not_erased: Array<{ id: string; number: number; subject: string }>
  note?: string
}

// Tickets
export const api = {
  tickets: {
    list: (params?: Record<string, string>) => {
      const qs = params ? '?' + new URLSearchParams(params).toString() : ''
      return request<any[]>(`/tickets${qs}`)
    },
    get: (id: string) => request<any>(`/tickets/${id}`),
    create: (data: any) => request<any>('/tickets', { method: 'POST', body: JSON.stringify(data) }),
    update: (id: string, data: any) => request<void>(`/tickets/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
    delete: (id: string) => request<void>(`/tickets/${id}`, { method: 'DELETE' }),
    bulk: (ids: string[], action: string, extra?: { status?: string; park_days?: number }) => request<any>('/tickets/bulk', { method: 'POST', body: JSON.stringify({ ids, action, ...extra }) }),
    merge: (ids: string[]) => request<any>('/tickets/merge', { method: 'POST', body: JSON.stringify({ ids }) }),
    reply: (id: string, msg: any, files?: File[]) => {
      if (!files?.length) return request<any>(`/tickets/${id}/reply`, { method: 'POST', body: JSON.stringify(msg) })
      const form = new FormData()
      form.append('message', JSON.stringify(msg))
      for (const file of files) form.append('files', file, file.name)
      return request<any>(`/tickets/${id}/reply`, { method: 'POST', body: form })
    },
    createHuploadShare: (id: string) => request<{ share: string; share_url: string; reused: boolean }>(`/tickets/${id}/hupload/share`, { method: 'POST' }),
    listHuploadItems: (id: string) => request<{ share: string; share_url: string; items: Array<{ filename: string; size: number; uploaded_at: string; download_url: string }> }>(`/tickets/${id}/hupload/items`),
    note: (id: string, msg: { body: string; html: string }) => request<void>(`/tickets/${id}/note`, { method: 'POST', body: JSON.stringify(msg) }),
    retrySend: (id: string, messageIndex: number) => request<any>(`/tickets/${id}/retry-send`, { method: 'POST', body: JSON.stringify({ message_index: messageIndex }) }),
    deleteMessage: (id: string, messageIndex: number) => request<void>(`/tickets/${id}/messages/${messageIndex}`, { method: 'DELETE' }),
    assign: (id: string, assigneeId: string) => request<void>(`/tickets/${id}/assign`, { method: 'PUT', body: JSON.stringify({ assignee_id: assigneeId }) }),
    claim: (id: string) => request<void>(`/tickets/${id}/claim`, { method: 'PUT' }),
    setOwner: (id: string, ownerId: string) => request<void>(`/tickets/${id}/owner`, { method: 'PUT', body: JSON.stringify({ owner_id: ownerId }) }),
    setStatus: (id: string, status: string, parkDays?: number) => request<void>(`/tickets/${id}/status`, { method: 'PUT', body: JSON.stringify({ status, park_days: parkDays }) }),
    rename: (id: string, subject: string) => request<void>(`/tickets/${id}/subject`, { method: 'PUT', body: JSON.stringify({ subject }) }),
  },
  users: {
    list: () => request<any[]>('/users'),
    get: (id: string) => request<any>(`/users/${id}`),
    create: (data: any) => request<any>('/users', { method: 'POST', body: JSON.stringify(data) }),
    update: (id: string, data: any) => request<void>(`/users/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
    delete: (id: string) => request<void>(`/users/${id}`, { method: 'DELETE' }),
  },
  settings: {
    get: () => request<any>('/settings'),
    getPublic: () => fetch('/api/v1/settings/general/public').then(r => r.json()) as Promise<{ site_name: string; hupload_enabled?: boolean }>,
    getOIDCCallbackInfo: () => request<{ callback_endpoint: string }>('/settings/auth/oidc-callback'),
    updateGeneral: (data: { site_name: string; website_url: string }) => request<void>('/settings/general', { method: 'PUT', body: JSON.stringify(data) }),
    updateNotifications: (data: { pushover_app_token: string }) => request<void>('/settings/notifications', { method: 'PUT', body: JSON.stringify(data) }),
    updateLLM: (data: any) => request<void>('/settings/llm', { method: 'PUT', body: JSON.stringify(data) }),
    updateHupload: (data: { website_url: string; api_key: string; share_message?: string }) => request<void>('/settings/hupload', { method: 'PUT', body: JSON.stringify(data) }),
    updateAuth: (data: any) => request<void>('/settings/auth', { method: 'PUT', body: JSON.stringify(data) }),
    updateRetention: (data: { enabled: boolean; days: number }) => request<void>('/settings/retention', { method: 'PUT', body: JSON.stringify(data) }),
  },
  mailboxes: {
    list: () => request<any[]>('/mailboxes'),
    get: (id: string) => request<any>(`/mailboxes/${id}`),
    getBySlug: (slug: string) => request<any>(`/mailboxes/by-slug/${slug}`),
    create: (data: { name: string }) => request<any>('/mailboxes', { method: 'POST', body: JSON.stringify(data) }),
    update: (id: string, data: any) => request<void>(`/mailboxes/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
    delete: (id: string) => request<void>(`/mailboxes/${id}`, { method: 'DELETE' }),
    fetch: (id: string) => request<any>(`/mailboxes/${id}/fetch`, { method: 'POST' }),
    listIMAPFolders: (config: any) => request<any[]>(`/mailboxes/list-imap-folders`, { method: 'POST', body: JSON.stringify(config) }),
  },
  email: {
    reparse: () => request<any>('/email/reparse', { method: 'POST' }),
  },
  attachments: {
    cleanup: (dryRun: boolean) =>
      request<{ orphans: number; bytes: number; deleted: number; dry_run: boolean }>(
        `/attachments/cleanup${dryRun ? '?dry_run=true' : ''}`,
        { method: 'POST' },
      ),
  },
  customers: {
    lookup: (email: string) => request<CustomerLookup>(`/customers?${new URLSearchParams({ email })}`),
    erase: (email: string, mode: 'delete' | 'anonymize', purgeMail: boolean, dryRun = false) =>
      request<CustomerErase>('/customers/erase', { method: 'POST', body: JSON.stringify({ email, mode, purge_mail: purgeMail, dry_run: dryRun }) }),
    // The archive needs the auth header, so it is fetched and saved as a file.
    export: async (email: string, includePrivate: boolean) => {
      const headers: Record<string, string> = {}
      if (authToken) headers['Authorization'] = `Bearer ${authToken}`
      const qs = new URLSearchParams({ email, include_private: String(includePrivate) })
      const res = await fetch(`${API_BASE}/customers/export?${qs}`, { headers })
      if (res.status === 401) {
        localStorage.removeItem('token')
        window.location.reload()
        throw new Error('Session expired')
      }
      if (!res.ok) {
        const body = await res.json().catch(() => ({}))
        throw new Error(body?.error?.message || res.statusText)
      }
      const blob = await res.blob()
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `customer-export-${new Date().toISOString().slice(0, 10)}.zip`
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
    },
  },
  stats: () => request<any>('/stats'),
  login: (email: string, password: string) => request<any>('/auth/login', { method: 'POST', body: JSON.stringify({ email, password }) }),
  oidc: {
    status: () => requestWithout401Reload<{ enabled: boolean; disable_local_login: boolean }>('/auth/oidc/status'),
    startUrl: (redirect = '/') => `${API_BASE}/auth/oidc/start?` + new URLSearchParams({ redirect }).toString(),
  },
  me: () => request<any>('/auth/me'),
  changePassword: (currentPassword: string, newPassword: string) => request<void>('/auth/password', { method: 'PUT', body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }) }),
  updateAvatar: (avatar: string) => request<void>('/auth/avatar', { method: 'PUT', body: JSON.stringify({ avatar }) }),
  updateLocale: (locale: string) => request<void>('/auth/locale', { method: 'PUT', body: JSON.stringify({ locale }) }),
  updatePushoverKey: (pushoverKey: string) => request<void>('/auth/pushover', { method: 'PUT', body: JSON.stringify({ pushover_key: pushoverKey }) }),
  updateEmailNotifications: (data: {
    email_notify_new_cases: boolean
    email_notify_reply_to_my_cases: boolean
    email_notify_any_email: boolean
  }) => request<void>('/auth/email-notifications', { method: 'PUT', body: JSON.stringify(data) }),
  passkeys: {
    list: () => request<any[]>('/auth/passkeys'),
    delete: (id: string) => request<void>(`/auth/passkeys/${id}`, { method: 'DELETE' }),
    beginRegistration: () => request<any>('/auth/passkeys/register/begin', { method: 'POST' }),
    finishRegistration: (sessionId: string, name: string, response: any) => request<any>('/auth/passkeys/register/finish', { method: 'POST', body: JSON.stringify({ session_id: sessionId, name, response }) }),
    beginLogin: () => request<any>('/auth/passkeys/login/begin', { method: 'POST' }),
    finishLogin: (sessionId: string, response: any) => request<any>('/auth/passkeys/login/finish', { method: 'POST', body: JSON.stringify({ session_id: sessionId, response }) }),
  },
}
