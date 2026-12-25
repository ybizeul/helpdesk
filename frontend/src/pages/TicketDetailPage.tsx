import React, { useEffect, useState, useMemo, useCallback, useRef } from 'react'
import { useParams } from 'react-router-dom'
import { Title, Text, Paper, Badge, Stack, Group, Box, ActionIcon, Tooltip, Alert, Button as MButton, Modal, Menu, Avatar, Skeleton, TextInput, Table, Anchor, UnstyledButton, useComputedColorScheme } from '@mantine/core'
import { IconRefresh, IconSend, IconArrowLeft, IconTrash, IconExternalLink, IconCheck } from '@tabler/icons-react'
import { api } from '../api/client'
import { formatDistanceToNow } from 'date-fns'
import { ReplyEditor } from '../components/ReplyEditor'
import { ParkCaseModal } from '../components/ParkCaseModal'
import { notifications } from '@mantine/notifications'
import { useDisclosure, useMediaQuery } from '@mantine/hooks'
import DOMPurify from 'dompurify'
import { splitEmailHtml, splitEmailText } from '../utils/emailContent'

const REPLY_PREFIXES = ['Re: ', 'RE: ', 're: ', 'AW: ', 'Aw: ', 'aw: ', 'Fwd: ', 'FWD: ', 'fwd: ', 'WG: ', 'Wg: ', 'SV: ', 'Sv: ', 'VS: ', 'Vs: ', 'TR: ', 'Tr: ']

type TicketMessageAttachment = {
  filename?: string
  size?: number
  content_type?: string
  inline?: boolean
}

function stripReplyPrefixes(subject: string): string {
  let s = subject
  let stripped = true
  while (stripped) {
    stripped = false
    for (const p of REPLY_PREFIXES) {
      if (s.startsWith(p)) { s = s.slice(p.length); stripped = true }
    }
  }
  return s
}

function buildReplySubject(number: number, subject: string): string {
  const tag = `[#${number}]`
  const bare = stripReplyPrefixes(subject)
  if (subject.includes(tag)) return `Re: ${bare}`
  return `Re: ${tag} ${bare}`
}


const statusColors: Record<string, string> = {
  unassigned: 'gray',
  active: 'orange',
  waiting: 'green',
  closed: 'dark',
  parked: '#6c757d',
}

const avatarColors = ['red', 'pink', 'grape', 'violet', 'indigo', 'blue', 'cyan', 'teal', 'green', 'lime', 'yellow', 'orange']

function hashColor(str: string): string {
  let hash = 0
  for (let i = 0; i < str.length; i++) hash = ((hash << 5) - hash + str.charCodeAt(i)) | 0
  return avatarColors[Math.abs(hash) % avatarColors.length]
}

function getInitials(name: string): string {
  const parts = name.trim().split(/\s+/)
  if (parts.length >= 2) return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
  return name.slice(0, 2).toUpperCase()
}

function formatDate(d: string | Date): string {
  return formatDistanceToNow(new Date(d), { addSuffix: true })
}

function formatUploadedAt(d: string | Date): string {
  const parsed = new Date(d)
  if (Number.isNaN(parsed.getTime())) return ''
  return parsed.toLocaleString()
}

function formatFileSize(size: number): string {
  if (!Number.isFinite(size) || size < 0) return ''
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 * 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`
  return `${(size / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

function sanitizeHtml(html: string): string {
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ['script', 'style', 'iframe', 'object', 'embed', 'form'],
    FORBID_ATTR: ['onerror', 'onload', 'onclick', 'onmouseover', 'onfocus'],
    ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto|tel|cid|data:image\/)|[^a-z]|[a-z+.-]+(?:[^a-z+.-]|$))/i,
  })
}

// Customer emails often hard-code their own colors (Outlook writes
// `color: rgb(0, 0, 0)` on every run of text). On a dark surface that renders
// as black-on-dark, so in dark mode we drop the email's text/background colors
// when they clash with the surface and let the message inherit the theme's
// colors instead. Light mode is left untouched.
const DARK_MODE_MAX_TEXT_BRIGHTNESS = 110
const DARK_MODE_MIN_BACKGROUND_BRIGHTNESS = 200

let colorProbe: CanvasRenderingContext2D | null | undefined

// Perceived brightness (0-255) of any CSS color, or null if the value isn't a valid color.
// The canvas normalizes named/hex/rgb() colors and ignores invalid values, so an
// unchanged sentinel means the input was rejected.
function cssColorBrightness(value: string): number | null {
  if (colorProbe === undefined) colorProbe = document.createElement('canvas').getContext('2d')
  if (!colorProbe) return null
  const sentinel = '#010203'
  colorProbe.fillStyle = sentinel
  colorProbe.fillStyle = value
  const normalized = String(colorProbe.fillStyle)
  if (normalized === sentinel) return null

  let r: number, g: number, b: number
  const hex = normalized.match(/^#([0-9a-f]{6})$/i)
  const rgb = normalized.match(/^rgba?\((\d+),\s*(\d+),\s*(\d+)/i)
  if (hex) {
    const n = parseInt(hex[1], 16)
    r = (n >> 16) & 255
    g = (n >> 8) & 255
    b = n & 255
  } else if (rgb) {
    r = Number(rgb[1])
    g = Number(rgb[2])
    b = Number(rgb[3])
  } else {
    return null
  }
  return 0.299 * r + 0.587 * g + 0.114 * b
}

function isUnreadableOnDark(value: string, role: 'text' | 'background'): boolean {
  const brightness = cssColorBrightness(value)
  if (brightness === null) return false
  return role === 'text'
    ? brightness < DARK_MODE_MAX_TEXT_BRIGHTNESS
    : brightness > DARK_MODE_MIN_BACKGROUND_BRIGHTNESS
}

function adaptEmailColorsForDarkMode(html: string): string {
  // Parsed in an inert document: no scripts run and no images load.
  const doc = new DOMParser().parseFromString(html, 'text/html')
  doc.body.querySelectorAll('*').forEach((el) => {
    // Legacy presentational attributes: <font color>, <td bgcolor>, ...
    const colorAttr = el.getAttribute('color')
    if (colorAttr !== null && isUnreadableOnDark(colorAttr, 'text')) el.removeAttribute('color')
    const bgAttr = el.getAttribute('bgcolor')
    if (bgAttr !== null && isUnreadableOnDark(bgAttr, 'background')) el.removeAttribute('bgcolor')

    const style = el.getAttribute('style')
    if (!style) return
    const declarations = style.split(';')
    const kept = declarations.filter((declaration) => {
      const colon = declaration.indexOf(':')
      if (colon === -1) return true
      const property = declaration.slice(0, colon).trim().toLowerCase()
      const value = declaration.slice(colon + 1).replace(/!\s*important\s*$/i, '').trim()
      if (property === 'color') return !isUnreadableOnDark(value, 'text')
      if (property === 'background-color' || property === 'background') return !isUnreadableOnDark(value, 'background')
      return true
    })
    if (kept.length === declarations.length) return
    const remaining = kept.join(';').trim()
    if (remaining) el.setAttribute('style', remaining)
    else el.removeAttribute('style')
  })
  return doc.body.innerHTML
}

function withAuthTokenIfNeeded(rawUrl: string): string {
  try {
    const url = new URL(rawUrl, window.location.origin)
    const isSameOrigin = url.origin === window.location.origin
    const isApiPath = url.pathname.startsWith('/api/')
    if (!isSameOrigin || !isApiPath) return url.toString()
    if (url.searchParams.has('token')) return url.toString()
    const token = localStorage.getItem('token')
    if (!token) return url.toString()
    url.searchParams.set('token', token)
    return url.toString()
  } catch {
    return rawUrl
  }
}

function openImageWindow(src: string) {
  const imageSrc = withAuthTokenIfNeeded(src)
  const popup = window.open('', '_blank')
  if (!popup) return

  const escapedSrc = imageSrc
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')

  popup.document.open()
  popup.document.write(`<!doctype html><html><head><meta charset="utf-8"><title>Image</title><style>html,body{margin:0;height:100%;background:#111}body{display:flex;align-items:center;justify-content:center;padding:12px;box-sizing:border-box}img{max-width:100%;max-height:100%;width:auto;height:auto;object-fit:contain}.error{max-width:900px;color:#f5f5f5;background:#262626;border:1px solid #4a4a4a;border-radius:8px;padding:12px;font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace;white-space:pre-wrap;word-break:break-word}</style></head><body><img id="popup-image" src="${escapedSrc}" alt="image" /><script>const img=document.getElementById('popup-image');img.addEventListener('error',()=>{document.body.innerHTML='<div class="error">Failed to load image in popup.\n\nSource:\n${escapedSrc}</div>'});</script></body></html>`)
  popup.document.close()
}

function stripSignature(html: string): string {
  // Remove signature block starting with <p>--</p> or plain -- separator
  return html.replace(/<p>--<\/p>[\s\S]*$/, '').replace(/\n--\n[\s\S]*$/, '')
}

function touchDistance(t1: { clientX: number; clientY: number }, t2: { clientX: number; clientY: number }): number {
  const dx = t1.clientX - t2.clientX
  const dy = t1.clientY - t2.clientY
  return Math.hypot(dx, dy)
}

function EmailHtml({ html, onOpenImage }: { html: string; onOpenImage: (src: string) => void }) {
  const refCallback = useCallback((node: HTMLDivElement | null) => {
    if (!node) return
    node.querySelectorAll('a').forEach((link) => {
      link.target = '_blank'
      link.rel = 'noopener noreferrer'
    })
    node.querySelectorAll('img').forEach((img) => {
      img.style.cursor = 'pointer'
    })

    const handleClick = (e: MouseEvent) => {
      const target = e.target as HTMLElement | null
      if (!target) return
      const img = target.closest('img') as HTMLImageElement | null
      if (!img) return
      e.preventDefault()
      e.stopPropagation()
      const imageUrl = img.currentSrc || img.src || img.getAttribute('src') || ''
      if (!imageUrl) return
      onOpenImage(imageUrl)
    }

    node.addEventListener('click', handleClick)
    return () => node.removeEventListener('click', handleClick)
  }, [onOpenImage])
  return <div className="msg-body" ref={refCallback} style={{ overflowX: 'auto' }} dangerouslySetInnerHTML={{ __html: html }} />
}

function MessageBody({ msg, isOutgoing, onOpenImage }: { msg: any; isOutgoing?: boolean; onOpenImage: (src: string) => void }) {
  const colorScheme = useComputedColorScheme('light')
  const [showQuoted, setShowQuoted] = useState(false)
  const { visible, quoted } = useMemo(() => {
    if (!msg.html) {
      const body = msg.body ?? ''
      return splitEmailText(isOutgoing ? body.replace(/\n--\n[\s\S]*$/, '') : body)
    }
    const html = sanitizeHtml(msg.html)
    const themed = colorScheme === 'dark' ? adaptEmailColorsForDarkMode(html) : html
    return splitEmailHtml(isOutgoing ? stripSignature(themed) : themed)
  }, [msg.html, msg.body, isOutgoing, colorScheme])

  const renderPart = (content: string) => msg.html
    ? <EmailHtml html={content} onOpenImage={onOpenImage} />
    : <Text style={{ whiteSpace: 'pre-wrap', fontFamily: 'monospace' }} size="sm">{content}</Text>

  return (
    <Box>
      {renderPart(visible)}
      {quoted && (
        <MButton variant="subtle" color="gray" size="compact-xs" my="xs" aria-expanded={showQuoted} onClick={() => setShowQuoted((shown) => !shown)}>
          {showQuoted ? 'Hide quoted text' : 'Show quoted text'}
        </MButton>
      )}
      {quoted && showQuoted && renderPart(quoted)}
    </Box>
  )
}

function attachmentUrl(ticketId: string, msgIdx: number, attIdx: number): string {
  const token = localStorage.getItem('token') || ''
  return `/api/v1/tickets/${ticketId}/messages/${msgIdx}/attachments/${attIdx}?token=${encodeURIComponent(token)}`
}

interface TicketDetailPageProps {
  ticketId?: string
  onBack?: () => void
  onTicketUpdate?: () => void
  onNotFound?: () => void
  mailbox?: any
  currentUser?: { role?: string } | null
}

interface OwnerUser {
  id: string
  name: string
  email?: string
  role: string
  avatar?: string
  mailboxes?: string[]
}

export function TicketDetailPage({ ticketId: propId, onBack, onTicketUpdate, onNotFound, mailbox, currentUser }: TicketDetailPageProps = {}) {
  const { id: paramId } = useParams<{ id: string }>()
  const id = propId || paramId
  const isMobile = useMediaQuery('(max-width: 768px)')
  const [ticket, setTicket] = useState<any>(null)
  const [users, setUsers] = useState<OwnerUser[] | null>(null)
  const [usersError, setUsersError] = useState(false)
  const [assigningOwnerId, setAssigningOwnerId] = useState<string | null>(null)
  const [huploadEnabled, setHuploadEnabled] = useState(false)
  const [sharedFiles, setSharedFiles] = useState<Array<{ filename: string; size: number; uploaded_at: string; download_url: string }>>([])
  const [sharedFilesLoading, setSharedFilesLoading] = useState(false)
  const [shareURL, setShareURL] = useState('')

  const signature = mailbox?.signature || ''
  const [resendOpened, { open: openResend, close: closeResend }] = useDisclosure(false)
  const [resendIdx, setResendIdx] = useState<number | null>(null)
  const [deleteOpened, { open: openDelete, close: closeDelete }] = useDisclosure(false)
  const [deleteMessageOpened, { open: openDeleteMessage, close: closeDeleteMessage }] = useDisclosure(false)
  const [parkOpened, { open: openPark, close: closePark }] = useDisclosure(false)
  const [deleteMessageIdx, setDeleteMessageIdx] = useState<number | null>(null)
  const [previewImageSrc, setPreviewImageSrc] = useState<string | null>(null)
  const [previewZoom, setPreviewZoom] = useState(1)
  const [previewOffset, setPreviewOffset] = useState({ x: 0, y: 0 })
  const pinchRef = useRef<{ startDistance: number; startZoom: number } | null>(null)
  const panRef = useRef<{ startX: number; startY: number; originX: number; originY: number } | null>(null)
  const tapMovedRef = useRef(false)
  const lastTapRef = useRef<{ time: number; x: number; y: number } | null>(null)
  const previewContainerRef = useRef<HTMLDivElement | null>(null)
  const previewImageRef = useRef<HTMLImageElement | null>(null)

  useEffect(() => {
    if (id) api.tickets.get(id).then((t) => { setTicket(t); onTicketUpdate?.() }).catch(() => onNotFound?.())
    api.settings.getPublic().then((s) => setHuploadEnabled(Boolean(s?.hupload_enabled))).catch(() => setHuploadEnabled(false))
  }, [id])

  const loadUsers = useCallback(() => {
    setUsers(null)
    setUsersError(false)
    api.users.list()
      .then((result) => setUsers(result))
      .catch(() => setUsersError(true))
  }, [])

  useEffect(() => {
    if (currentUser?.role === 'admin') loadUsers()
  }, [currentUser?.role, loadUsers])

  const handleAddNote = async (html: string, text: string) => {
    if (!id) return
    await api.tickets.note(id, { body: text, html })
    notifications.show({ title: 'Note added', message: 'Private note saved', color: 'green' })
    api.tickets.get(id).then(setTicket)
    onTicketUpdate?.()
  }

  const handleSend = async (html: string, text: string, files: File[] = []) => {
    if (!id) return
    const result = await api.tickets.reply(id, { body: text, html }, files)
    if (result.send_error) {
      notifications.show({ title: 'Send failed', message: result.send_error, color: 'red' })
    } else {
      notifications.show({ title: 'Reply sent', message: 'Email delivered successfully', color: 'green' })
    }
    api.tickets.get(id).then(setTicket)
    onTicketUpdate?.()
  }

  const handleSendAndClose = async (html: string, text: string, files: File[] = []) => {
    if (!id) return
    const result = await api.tickets.reply(id, { body: text, html }, files)
    let closed = true
    try {
      await api.tickets.setStatus(id, 'closed')
    } catch (e: any) {
      // The reply is already saved, so report this here instead of failing the whole send.
      closed = false
      notifications.show({ title: 'Could not close case', message: e?.message || 'Failed to update status', color: 'red' })
    }
    if (result.send_error) {
      notifications.show({ title: 'Send failed', message: result.send_error, color: 'red' })
    } else {
      notifications.show({ title: closed ? 'Reply sent & case closed' : 'Reply sent', message: 'Email delivered successfully', color: 'green' })
    }
    api.tickets.get(id).then(setTicket)
    onTicketUpdate?.()
  }

  const handleSendAndLeaveActive = async (html: string, text: string, files: File[] = []) => {
    if (!id) return
    const result = await api.tickets.reply(id, { body: text, html }, files)
    let active = true
    try {
      await api.tickets.setStatus(id, 'active')
    } catch (e: any) {
      // The reply is already saved, so report this here instead of failing the whole send.
      active = false
      notifications.show({ title: 'Could not set case active', message: e?.message || 'Failed to update status', color: 'red' })
    }
    if (result.send_error) {
      notifications.show({ title: 'Send failed', message: result.send_error, color: 'red' })
    } else {
      notifications.show({ title: active ? 'Reply sent & left active' : 'Reply sent', message: 'Email delivered successfully', color: 'green' })
    }
    api.tickets.get(id).then(setTicket)
    onTicketUpdate?.()
  }

  const refreshSharedFiles = useCallback(async (ticketId: string) => {
    setSharedFilesLoading(true)
    try {
      const res = await api.tickets.listHuploadItems(ticketId)
      setSharedFiles(res.items || [])
      setShareURL(res.share_url || '')
    } catch (e: any) {
      notifications.show({ title: 'Hupload', message: e.message || 'Failed to load shared files', color: 'red' })
      setSharedFiles([])
    } finally {
      setSharedFilesLoading(false)
    }
  }, [])

  const handleInsertHuploadShare = async (): Promise<string> => {
    if (!id) throw new Error('Missing ticket id')
    const res = await api.tickets.createHuploadShare(id)
    setTicket((t: any) => ({ ...(t || {}), hupload_share: res.share, hupload_url: res.share_url }))
    setShareURL(res.share_url || '')
    await refreshSharedFiles(id)
    return res.share_url
  }

  const handleSetStatus = async (status: string) => {
    if (!id) return
    if (status === 'parked') {
      openPark()
      return
    }
    await api.tickets.setStatus(id, status)
    api.tickets.get(id).then(setTicket)
    onTicketUpdate?.()
  }

  const handlePark = async (days: number): Promise<boolean> => {
    if (!id) return false
    try {
      await api.tickets.setStatus(id, 'parked', days)
    } catch (e: unknown) {
      notifications.show({ title: 'Could not park case', message: e instanceof Error ? e.message : 'Failed to update status', color: 'red' })
      return false
    }
    api.tickets.get(id).then(setTicket)
    onTicketUpdate?.()
    return true
  }

  const confirmDeleteMessage = async () => {
    if (!id || deleteMessageIdx === null) return
    closeDeleteMessage()
    try {
      await api.tickets.deleteMessage(id, deleteMessageIdx)
      notifications.show({ title: 'Message deleted', message: 'The message has been removed', color: 'green' })
      api.tickets.get(id).then(setTicket)
      onTicketUpdate?.()
    } catch {
      notifications.show({ title: 'Delete failed', message: 'Could not delete message', color: 'red' })
    } finally {
      setDeleteMessageIdx(null)
    }
  }

  const handleOpenImage = (src: string) => {
    const resolved = withAuthTokenIfNeeded(src)
    if (isMobile) {
      setPreviewZoom(1)
      setPreviewOffset({ x: 0, y: 0 })
      pinchRef.current = null
      panRef.current = null
      lastTapRef.current = null
      setPreviewImageSrc(resolved)
      return
    }
    openImageWindow(resolved)
  }

  const clampPreviewOffset = (x: number, y: number, zoom: number) => {
    const container = previewContainerRef.current
    const image = previewImageRef.current
    if (!container || !image) return { x, y }
    const maxX = Math.max(0, (image.clientWidth * zoom - container.clientWidth) / 2)
    const maxY = Math.max(0, (image.clientHeight * zoom - container.clientHeight) / 2)
    return {
      x: Math.max(-maxX, Math.min(maxX, x)),
      y: Math.max(-maxY, Math.min(maxY, y)),
    }
  }

  const handleClosePreview = () => {
    pinchRef.current = null
    panRef.current = null
    lastTapRef.current = null
    setPreviewZoom(1)
    setPreviewOffset({ x: 0, y: 0 })
    setPreviewImageSrc(null)
  }

  const handlePreviewTouchStart = (e: React.TouchEvent<HTMLDivElement>) => {
    if (e.touches.length === 2) {
      e.preventDefault()
      panRef.current = null
      pinchRef.current = {
        startDistance: touchDistance(e.touches[0], e.touches[1]),
        startZoom: previewZoom,
      }
      return
    }

    if (e.touches.length === 1) {
      const t = e.touches[0]
      tapMovedRef.current = false
      if (previewZoom > 1) {
        panRef.current = {
          startX: t.clientX,
          startY: t.clientY,
          originX: previewOffset.x,
          originY: previewOffset.y,
        }
      }
    }
  }

  const handlePreviewTouchMove = (e: React.TouchEvent<HTMLDivElement>) => {
    if (e.touches.length === 2 && pinchRef.current) {
      e.preventDefault()
      const currentDistance = touchDistance(e.touches[0], e.touches[1])
      const nextZoom = pinchRef.current.startZoom * (currentDistance / pinchRef.current.startDistance)
      const boundedZoom = Math.max(1, Math.min(5, nextZoom))
      setPreviewZoom(boundedZoom)
      setPreviewOffset((prev) => clampPreviewOffset(prev.x, prev.y, boundedZoom))
      return
    }

    if (e.touches.length === 1 && panRef.current && previewZoom > 1) {
      e.preventDefault()
      const t = e.touches[0]
      const dx = t.clientX - panRef.current.startX
      const dy = t.clientY - panRef.current.startY
      if (Math.abs(dx) > 3 || Math.abs(dy) > 3) tapMovedRef.current = true
      const next = clampPreviewOffset(panRef.current.originX + dx, panRef.current.originY + dy, previewZoom)
      setPreviewOffset(next)
    }
  }

  const handlePreviewTouchEnd = (e: React.TouchEvent<HTMLDivElement>) => {
    if (e.touches.length < 2) pinchRef.current = null
    if (e.touches.length === 0) panRef.current = null
    if (e.changedTouches.length !== 1 || tapMovedRef.current) return

    const t = e.changedTouches[0]
    const now = Date.now()
    const prev = lastTapRef.current
    if (prev && now - prev.time < 300) {
      const closeEnough = Math.hypot(t.clientX - prev.x, t.clientY - prev.y) < 24
      if (closeEnough) {
        setPreviewZoom((z) => {
          const next = z > 1 ? 1 : 2.5
          if (next === 1) {
            setPreviewOffset({ x: 0, y: 0 })
          } else {
            setPreviewOffset((curr) => clampPreviewOffset(curr.x, curr.y, next))
          }
          return next
        })
        lastTapRef.current = null
        return
      }
    }
    lastTapRef.current = { time: now, x: t.clientX, y: t.clientY }
  }

  const replyCc = useMemo(() => {
    if (!ticket || !mailbox) return []
    const ownAddr = (mailbox.email?.smtp_from || mailbox.email?.smtp_user || mailbox.email?.imap_user || '').toLowerCase()
    const requester = (ticket.requester?.email || '').toLowerCase()
    for (let i = ticket.messages.length - 1; i >= 0; i--) {
      const msg = ticket.messages[i]
      if (msg.from === 'agent' || !msg.cc?.length) continue
      return msg.cc
        .map((addr: string) => { const idx = addr.indexOf('<'); return idx >= 0 ? addr.slice(idx + 1).replace(/[> ]+$/, '').trim() : addr.trim() })
        .filter((addr: string) => { const l = addr.toLowerCase(); return l && l !== ownAddr && l !== requester })
    }
    return []
  }, [ticket, mailbox])

  useEffect(() => {
    if (!id || !ticket?.hupload_share) {
      setSharedFiles([])
      setShareURL(ticket?.hupload_url || '')
      return
    }
    refreshSharedFiles(id)
  }, [id, ticket?.hupload_share, ticket?.hupload_url, refreshSharedFiles])

  if (!ticket) return (
    <Box style={{ display: 'flex', flexDirection: 'column', position: 'absolute', inset: 0 }}>
      <Box style={{ flexShrink: 0, padding: 'var(--mantine-spacing-md)', paddingBottom: 'var(--mantine-spacing-xs)', boxShadow: '0 2px 8px rgba(0,0,0,0.15)' }}>
        <Group gap="xs" mb={8}>
          <Skeleton circle height={36} width={36} />
          <Skeleton height={24} width="55%" radius="sm" />
        </Group>
        <Skeleton height={16} width="30%" radius="sm" />
      </Box>
      <Stack gap="md" p="md" style={{ flex: 1, overflowY: 'auto' }}>
        {Array.from({ length: 3 }).map((_, i) => (
          <Paper key={i} withBorder p={0} radius="md" style={{ overflow: 'hidden' }}>
            <Box p="xs" style={{ background: 'light-dark(var(--mantine-color-gray-1), var(--mantine-color-dark-6))' }}>
              <Skeleton height={12} width="25%" radius="sm" mb={6} />
              <Skeleton height={10} width="40%" radius="sm" />
            </Box>
            <Box p="md">
              <Skeleton height={12} radius="sm" mb={6} />
              <Skeleton height={12} radius="sm" mb={6} width="85%" />
              <Skeleton height={12} radius="sm" width="60%" />
            </Box>
          </Paper>
        ))}
      </Stack>
    </Box>
  )

  const ownerUser = users?.find((user) => user.id === ticket.owner_id)
  const isOwned = !!ticket.owner_id

  const handleClaim = async () => {
    if (!id || assigningOwnerId) return
    setAssigningOwnerId('self')
    try {
      await api.tickets.claim(id)
      const updatedTicket = await api.tickets.get(id)
      setTicket(updatedTicket)
      onTicketUpdate?.()
    } catch (error: unknown) {
      notifications.show({ title: 'Assignment failed', message: error instanceof Error ? error.message : 'Could not claim case', color: 'red' })
    } finally {
      setAssigningOwnerId(null)
    }
  }

  const handleSetOwner = async (ownerId: string) => {
    if (!id || assigningOwnerId) return
    setAssigningOwnerId(ownerId)
    try {
      await api.tickets.setOwner(id, ownerId)
      setTicket((current: any) => ({
        ...current,
        owner_id: ownerId,
        status: current.status === 'unassigned' ? 'active' : current.status,
      }))
      const assignedUser = users?.find((user) => user.id === ownerId)
      notifications.show({ title: 'Owner assigned', message: assignedUser?.name || 'Case owner updated', color: 'green' })
      onTicketUpdate?.()
    } catch (error: unknown) {
      notifications.show({ title: 'Assignment failed', message: error instanceof Error ? error.message : 'Could not assign owner', color: 'red' })
    } finally {
      setAssigningOwnerId(null)
    }
  }

  const handleRename = async (newSubject: string) => {
    const trimmed = newSubject.trim()
    if (!id || !trimmed || trimmed === ticket.subject) return
    try {
      await api.tickets.rename(id, trimmed)
      setTicket((t: any) => ({ ...t, subject: trimmed }))
      onTicketUpdate?.()
    } catch {
      notifications.show({ title: 'Rename failed', message: 'Could not update subject', color: 'red' })
    }
  }

  const eligibleOwners = (users || [])
    .filter((user) => user.role === 'admin' || user.mailboxes?.includes(ticket.mailbox_id))
    .sort((a, b) => a.name.localeCompare(b.name))

  const ownerAvatar = (
    <Avatar
      size={isMobile ? 'sm' : undefined}
      radius="xl"
      color={isOwned ? hashColor(ticket.owner_id) : 'gray'}
      src={isOwned && ownerUser?.avatar ? ownerUser.avatar : null}
    >
      {isOwned && ownerUser?.avatar ? null : (isOwned ? getInitials(ownerUser?.name || '?') : 'U')}
    </Avatar>
  )

  const ownerControl = currentUser?.role === 'admin' ? (
    <Menu shadow="md" width={240} position="bottom-start" withArrow closeOnItemClick={!usersError}>
      <Menu.Target>
        <Tooltip label={isOwned ? `Owner: ${ownerUser?.name || 'Unknown'}` : 'Assign owner'} withArrow events={{ hover: true, focus: true, touch: false }}>
          <UnstyledButton
            aria-label={isOwned ? `Change owner from ${ownerUser?.name || 'unknown user'}` : 'Assign case owner'}
            disabled={assigningOwnerId !== null}
            style={{ display: 'flex', borderRadius: 'var(--mantine-radius-xl)', cursor: assigningOwnerId ? 'wait' : 'pointer' }}
          >
            {ownerAvatar}
          </UnstyledButton>
        </Tooltip>
      </Menu.Target>
      <Menu.Dropdown mah={320} style={{ overflowY: 'auto' }}>
        <Menu.Label>Assign owner</Menu.Label>
        {usersError ? (
          <Menu.Item onClick={loadUsers}>Couldn&apos;t load users — retry</Menu.Item>
        ) : users === null ? (
          <Menu.Item disabled>Loading users…</Menu.Item>
        ) : eligibleOwners.length === 0 ? (
          <Menu.Item disabled>No users can access this mailbox</Menu.Item>
        ) : eligibleOwners.map((user) => (
          <Menu.Item
            key={user.id}
            disabled={user.id === ticket.owner_id || assigningOwnerId !== null}
            leftSection={(
              <Avatar size="sm" radius="xl" color={hashColor(user.id)} src={user.avatar || null}>
                {user.avatar ? null : getInitials(user.name)}
              </Avatar>
            )}
            rightSection={user.id === ticket.owner_id ? <IconCheck size={16} /> : null}
            onClick={() => handleSetOwner(user.id)}
          >
            <Text size="sm">{user.name || user.email || 'Unnamed user'}</Text>
            {user.email && <Text size="xs" c="dimmed">{user.email}</Text>}
          </Menu.Item>
        ))}
      </Menu.Dropdown>
    </Menu>
  ) : currentUser?.role === 'agent' && !isOwned ? (
    <Tooltip label="Assign to me" withArrow events={{ hover: true, focus: true, touch: false }}>
      <UnstyledButton
        aria-label="Assign this case to me"
        disabled={assigningOwnerId !== null}
        style={{ display: 'flex', borderRadius: 'var(--mantine-radius-xl)', cursor: assigningOwnerId ? 'wait' : 'pointer' }}
        onClick={handleClaim}
      >
        {ownerAvatar}
      </UnstyledButton>
    </Tooltip>
  ) : (
    <Tooltip label={isOwned ? (ownerUser?.name || 'Unknown') : 'Unassigned'} withArrow>
      <Box component="span" style={{ display: 'flex' }}>{ownerAvatar}</Box>
    </Tooltip>
  )

  return (
    <Box style={{ display: 'flex', flexDirection: 'column', position: 'absolute', inset: 0 }}>
      {isMobile ? (
        <Box style={{ flexShrink: 0, padding: 'var(--mantine-spacing-xs) var(--mantine-spacing-sm)', boxShadow: '0 2px 8px rgba(0,0,0,0.15)', position: 'relative', zIndex: 1 }}>
          <Group justify="space-between" wrap="nowrap" gap="xs" mb={4}>
            <Group gap="xs" wrap="nowrap">
              {onBack && (
                <ActionIcon variant="subtle" onClick={onBack}>
                  <IconArrowLeft size={18} />
                </ActionIcon>
              )}
              {ownerControl}
            </Group>
            <Group gap="xs" wrap="nowrap">
              <Menu shadow="md" width={160}>
                <Menu.Target>
                  <Badge color={statusColors[ticket.status] || 'gray'} size="lg" style={{ cursor: 'pointer' }}>{ticket.status}</Badge>
                </Menu.Target>
                <Menu.Dropdown>
                  {(['unassigned', 'active', 'waiting', 'closed', 'parked'] as const).map(s => (
                    <Menu.Item key={s} disabled={ticket.status === s} leftSection={<Badge color={statusColors[s]} size="xs" circle />} onClick={() => handleSetStatus(s)}>
                      {s.charAt(0).toUpperCase() + s.slice(1)}
                    </Menu.Item>
                  ))}
                </Menu.Dropdown>
              </Menu>
              <ActionIcon variant="subtle" color="red" onClick={openDelete}>
                <IconTrash size={18} />
              </ActionIcon>
            </Group>
          </Group>
          <Group gap={4} wrap="nowrap" align="center" style={{ minWidth: 0 }}>
            <Title order={4} style={{ flexShrink: 0, cursor: 'pointer' }} onClick={() => { navigator.clipboard.writeText(`${window.location.origin}/#/tickets/${ticket.number}`); notifications.show({ title: 'Link copied', message: `Direct link to #${ticket.number} copied to clipboard`, color: 'blue' }) }}>#{ticket.number}</Title>
            <TextInput
              key={ticket.id}
              defaultValue={ticket.subject}
              onBlur={(e) => handleRename(e.currentTarget.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur() }}
              className="inline-edit-subject"
              styles={{ root: { flex: 1, minWidth: 0 }, input: { fontSize: 'var(--mantine-h4-font-size)', fontWeight: 700, lineHeight: 'var(--mantine-h4-line-height)', padding: '0 4px', height: 'auto', minHeight: 'unset' } }}
            />
          </Group>
        </Box>
      ) : (
      <Group justify="space-between" wrap="nowrap" style={{ flexShrink: 0, padding: 'var(--mantine-spacing-md)', paddingBottom: 'var(--mantine-spacing-xs)', boxShadow: '0 2px 8px rgba(0,0,0,0.15)', position: 'relative', zIndex: 1 }}>
        <Group gap="xs" style={{ flex: 1, minWidth: 0 }} wrap="nowrap">
          {onBack && (
            <ActionIcon variant="subtle" onClick={onBack}>
              <IconArrowLeft size={18} />
            </ActionIcon>
          )}
          {ownerControl}
          <Title order={2} style={{ flexShrink: 0, cursor: 'pointer' }} onClick={() => { navigator.clipboard.writeText(`${window.location.origin}/#/tickets/${ticket.number}`); notifications.show({ title: 'Link copied', message: `Direct link to #${ticket.number} copied to clipboard`, color: 'blue' }) }}>#{ticket.number}</Title>
          <TextInput
            key={ticket.id}
            defaultValue={ticket.subject}
            onBlur={(e) => handleRename(e.currentTarget.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur() }}
            className="inline-edit-subject"
            styles={{ root: { flex: 1, minWidth: 0 }, input: { fontSize: 'var(--mantine-h2-font-size)', fontWeight: 700, lineHeight: 'var(--mantine-h2-line-height)', padding: '0 4px', height: 'auto', minHeight: 'unset' } }}
          />
        </Group>
        <Group gap="sm" style={{ flexShrink: 0 }}>
          <Menu shadow="md" width={160}>
            <Menu.Target>
              <Badge color={statusColors[ticket.status] || 'gray'} size="lg" style={{ cursor: 'pointer' }}>{ticket.status}</Badge>
            </Menu.Target>
            <Menu.Dropdown>
              {(['unassigned', 'active', 'waiting', 'closed', 'parked'] as const).map(s => (
                <Menu.Item key={s} disabled={ticket.status === s} leftSection={<Badge color={statusColors[s]} size="xs" circle />} onClick={() => handleSetStatus(s)}>
                  {s.charAt(0).toUpperCase() + s.slice(1)}
                </Menu.Item>
              ))}
            </Menu.Dropdown>
          </Menu>
        </Group>
      </Group>
      )}
      <Box style={{ flex: 1, overflowY: 'auto', minHeight: 0, padding: 'var(--mantine-spacing-md)', paddingTop: 'var(--mantine-spacing-sm)', position: 'relative', zIndex: 0 }}>

      <Stack gap="md">
        {ticket.hupload_share && (
          <Paper withBorder p="md" radius="md" style={{ overflow: 'hidden' }}>
            <Group justify="space-between" mb="sm">
              <Group gap="xs">
                <Text fw={600}>Shared files</Text>
                {shareURL && (
                  <Anchor href={shareURL} target="_blank" rel="noopener noreferrer" size="sm">
                    Open share <IconExternalLink size={14} style={{ verticalAlign: 'text-bottom' }} />
                  </Anchor>
                )}
              </Group>
              <ActionIcon variant="light" onClick={() => id && refreshSharedFiles(id)} loading={sharedFilesLoading} aria-label="Refresh shared files">
                <IconRefresh size={14} />
              </ActionIcon>
            </Group>
            <Box style={{ overflowX: 'auto' }}>
              <Table striped highlightOnHover withTableBorder withColumnBorders>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Upload date</Table.Th>
                    <Table.Th>File size</Table.Th>
                    <Table.Th>Download link</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {sharedFiles.length === 0 ? (
                    <Table.Tr>
                      <Table.Td colSpan={3}>
                        <Text size="sm" c="dimmed">No files uploaded yet.</Text>
                      </Table.Td>
                    </Table.Tr>
                  ) : sharedFiles.map((file, idx) => (
                    <Table.Tr key={`${file.filename}-${idx}`}>
                      <Table.Td>{formatUploadedAt(file.uploaded_at)}</Table.Td>
                      <Table.Td>{formatFileSize(file.size)}</Table.Td>
                      <Table.Td>
                        <Anchor href={file.download_url} target="_blank" rel="noopener noreferrer">{file.filename}</Anchor>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Box>
          </Paper>
        )}
        <Paper withBorder p={0} radius="md" style={{ overflow: 'hidden', marginBottom: 'var(--mantine-spacing-md)' }}>
          <Box p="xs" style={{ background: 'light-dark(var(--mantine-color-gray-1), var(--mantine-color-dark-6))' }}>
            <Text size="sm" mb={2}><Text span fw={600}>Subject:</Text> {buildReplySubject(ticket.number, ticket.subject)}</Text>
            <Text size="sm" mb={2}><Text span fw={600}>To:</Text> {ticket.requester?.email}</Text>
            {replyCc.length > 0 && (
              <Text size="sm" mb={2}><Text span fw={600}>Cc:</Text> {replyCc.join(', ')}</Text>
            )}
          </Box>
          <ReplyEditor
            onSend={handleSend}
            onSendAndLeaveActive={handleSendAndLeaveActive}
            onSendAndClose={ticket.status !== 'closed' ? handleSendAndClose : undefined}
            onAddNote={handleAddNote}
            signature={signature}
            showHuploadControl={huploadEnabled}
            onInsertHuploadShare={handleInsertHuploadShare}
          />
        </Paper>
        {ticket.messages?.map((msg: any, i: number) => ({ msg, i })).reverse().map(({ msg, i }: { msg: any; i: number }) => {
          const smtpFrom = mailbox?.email?.smtp_from
          const isOutgoing = msg.from === 'agent' || (smtpFrom && msg.from === smtpFrom)
          const displayFrom = msg.from === 'agent' ? smtpFrom || 'agent' : msg.from
          const nonInlineAttachments: Array<{ att: TicketMessageAttachment; attIdx: number }> = (msg.attachments ?? [])
            .map((att: TicketMessageAttachment, attIdx: number) => ({ att, attIdx }))
            .filter(({ att, attIdx }: { att: TicketMessageAttachment; attIdx: number }) => {
              const isImage = typeof att.content_type === 'string' && att.content_type.startsWith('image/')
              const isInline = att.inline === true
              const attachmentPath = `/api/v1/tickets/${ticket.id}/messages/${i}/attachments/${attIdx}`
              const isRenderedInlineImage = isImage && typeof msg.html === 'string' && msg.html.includes(attachmentPath)
              if ((isImage && isInline) || isRenderedInlineImage) return false
              return true
            })
          const headerBg = msg.private
            ? 'light-dark(var(--mantine-color-red-1), var(--mantine-color-red-7))'
            : 'light-dark(var(--mantine-color-gray-1), var(--mantine-color-dark-6))'
          return (<React.Fragment key={i}>
          <Paper withBorder p={0} radius="md" style={{ overflow: 'hidden' }}>
            <Box p="xs" style={{ background: headerBg, position: 'relative' }}>
              {msg.private ? (
                <Box style={{ display: 'flex', alignItems: 'center', minHeight: 24 }}>
                  <Badge color="red" variant="filled" size="sm" style={{ '--badge-bg': 'light-dark(var(--mantine-color-red-6), white)', '--badge-color': 'light-dark(white, var(--mantine-color-red-7))' } as React.CSSProperties}>Private Note</Badge>
                  <Text size="xs" style={{ position: 'absolute', top: '50%', transform: 'translateY(-50%)', right: 40, color: 'light-dark(var(--mantine-color-gray-6), var(--mantine-color-red-2))' }}>{formatDate(msg.created_at)}</Text>
                  <Tooltip label="Delete message">
                    <ActionIcon
                      variant="default"
                      style={{ position: 'absolute', top: '50%', transform: 'translateY(-50%)', right: 8 }}
                      onClick={() => { setDeleteMessageIdx(i); openDeleteMessage() }}
                    >
                      <IconTrash size={14} />
                    </ActionIcon>
                  </Tooltip>
                </Box>
              ) : (
                <>
                  <Text size="xs" c="dimmed" style={{ position: 'absolute', top: 8, right: 8 }}>{formatDate(msg.created_at)}</Text>
                  <Tooltip label="Delete message">
                    <ActionIcon
                      variant="default"
                      style={{ position: 'absolute', bottom: 8, right: 8 }}
                      onClick={() => { setDeleteMessageIdx(i); openDeleteMessage() }}
                    >
                      <IconTrash size={14} />
                    </ActionIcon>
                  </Tooltip>
                  {isOutgoing && !msg.send_error && (
                    <Tooltip label="Re-send">
                      <ActionIcon
                        variant="default"
                        style={{ position: 'absolute', bottom: 8, right: 40 }}
                        onClick={() => { setResendIdx(i); openResend() }}
                      >
                        <IconSend size={14} />
                      </ActionIcon>
                    </Tooltip>
                  )}
                  {msg.subject && (
                    <Text size="sm" mb={2}><Text span fw={600}>Subject:</Text> {msg.subject}</Text>
                  )}
                  <Group gap="xs" mb={2}>
                    <Text size="sm"><Text span fw={600}>From:</Text> <Text span c={msg.from === 'agent' ? 'dimmed' : undefined}>{displayFrom}</Text></Text>
                    {msg.send_error && <Badge color="red" size="sm" variant="light">Unsent</Badge>}
                  </Group>
                  {msg.to?.length > 0 && (
                    <Text size="sm" mb={2}><Text span fw={600}>To:</Text> {msg.to.join(', ')}</Text>
                  )}
                  {msg.cc?.length > 0 && (
                    <Text size="sm" mb={2}><Text span fw={600}>Cc:</Text> {msg.cc.join(', ')}</Text>
                  )}
                </>
              )}
              {nonInlineAttachments.length > 0 && (
                <Group gap="xs" wrap="wrap" align="center" mt={4} mr={56}>
                  <Text size="sm" fw={600}>Attachments:</Text>
                  {nonInlineAttachments.map(({ att, attIdx }: { att: TicketMessageAttachment; attIdx: number }) => (
                    <Anchor
                      key={`${att.filename || 'attachment'}-${attIdx}`}
                      href={attachmentUrl(ticket.id, i, attIdx)}
                      size="sm"
                      underline="always"
                    >
                      {att.filename || 'attachment'}{att.size ? ` (${formatFileSize(att.size)})` : ''}
                    </Anchor>
                  ))}
                </Group>
              )}
            </Box>
            <Box p="md">
            {msg.send_error && (
              <Alert color="red" variant="light" mb="sm" p="xs">
                <Group justify="space-between" align="center">
                  <Text size="xs" c="red">Failed to send: {msg.send_error}</Text>
                  <Tooltip label="Retry sending">
                    <ActionIcon
                      variant="light"
                      color="red"
                      size="sm"
                      onClick={async () => {
                        try {
                          await api.tickets.retrySend(id!, i)
                          notifications.show({ title: 'Message sent', message: 'Email delivered successfully', color: 'green' })
                        } catch { /* refresh will show updated error */ }
                        api.tickets.get(id!).then(setTicket)
                      }}
                    >
                      <IconRefresh size={14} />
                    </ActionIcon>
                  </Tooltip>
                </Group>
              </Alert>
            )}
            <MessageBody msg={msg} isOutgoing={isOutgoing || msg.private} onOpenImage={handleOpenImage} />
            {msg.attachments?.some((att: any) => att.content_type?.startsWith('image/')) && (
              <Stack gap="xs" mt="sm">
                {msg.attachments.map((att: any, j: number) =>
                  att.content_type?.startsWith('image/') ? (
                    <Box key={j}>
                      <img
                        src={attachmentUrl(ticket.id, i, j)}
                        alt={att.filename}
                        style={{ maxWidth: 'min(100%, 800px)', width: 'auto', height: 'auto', maxHeight: '70vh', objectFit: 'contain', borderRadius: 4, cursor: 'pointer' }}
                        onClick={() => handleOpenImage(attachmentUrl(ticket.id, i, j))}
                      />
                      <Text size="xs" c="dimmed">{att.filename}</Text>
                    </Box>
                  ) : null
                )}
              </Stack>
            )}
            </Box>
          </Paper>
        </React.Fragment>)})}
      </Stack>

      </Box>

      <ParkCaseModal opened={parkOpened} onClose={closePark} onPark={handlePark} />

      <Modal opened={deleteOpened} onClose={closeDelete} title="Delete ticket" centered size="sm">
        <Text size="sm" mb="md">Are you sure you want to delete this ticket? This action cannot be undone.</Text>
        <Group justify="flex-end" gap="sm">
          <MButton variant="default" onClick={closeDelete}>Cancel</MButton>
          <MButton color="red" onClick={async () => {
            closeDelete()
            try {
              await api.tickets.delete(id!)
              notifications.show({ title: 'Ticket deleted', message: 'Ticket has been removed', color: 'green' })
              onBack?.()
            } catch {
              notifications.show({ title: 'Delete failed', message: 'Could not delete ticket', color: 'red' })
            }
          }}>Delete</MButton>
        </Group>
      </Modal>

      <Modal
        opened={!!previewImageSrc}
        onClose={handleClosePreview}
        fullScreen={isMobile}
        centered={!isMobile}
        withCloseButton
        title="Image preview"
        size="xl"
      >
        {previewImageSrc && (
          <Box
            ref={previewContainerRef}
            style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: isMobile ? 'calc(100vh - 120px)' : '70vh', overflow: 'hidden', touchAction: 'none' }}
            onTouchStart={handlePreviewTouchStart}
            onTouchMove={handlePreviewTouchMove}
            onTouchEnd={handlePreviewTouchEnd}
            onTouchCancel={handlePreviewTouchEnd}
          >
            <img ref={previewImageRef} src={previewImageSrc} alt="preview" style={{ maxWidth: '100%', maxHeight: isMobile ? '100%' : '70vh', width: 'auto', height: 'auto', objectFit: 'contain', borderRadius: 6, transform: `translate(${previewOffset.x}px, ${previewOffset.y}px) scale(${previewZoom})`, transformOrigin: 'center center' }} />
          </Box>
        )}
      </Modal>

      <Modal opened={resendOpened} onClose={closeResend} title="Re-send message" centered size="sm">
        <Text size="sm" mb="md">Are you sure you want to re-send this message?</Text>
        <Group justify="flex-end" gap="sm">
          <MButton variant="default" onClick={closeResend}>Cancel</MButton>
          <MButton color="blue" onClick={async () => {
            closeResend()
            if (resendIdx !== null) {
              try {
                await api.tickets.retrySend(id!, resendIdx)
                notifications.show({ title: 'Message sent', message: 'Email delivered successfully', color: 'green' })
              } catch { /* refresh will show error */ }
              api.tickets.get(id!).then(setTicket)
            }
          }}>Re-send</MButton>
        </Group>
      </Modal>

      <Modal opened={deleteMessageOpened} onClose={closeDeleteMessage} title="Delete message" centered size="sm">
        <Text size="sm" mb="md">Are you sure you want to delete this message? This action cannot be undone.</Text>
        <Group justify="flex-end" gap="sm">
          <MButton variant="default" onClick={() => { closeDeleteMessage(); setDeleteMessageIdx(null) }}>Cancel</MButton>
          <MButton color="red" onClick={confirmDeleteMessage}>Delete</MButton>
        </Group>
      </Modal>
    </Box>
  )
}
