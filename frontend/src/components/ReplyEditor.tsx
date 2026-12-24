import { useRef, useState } from 'react'
import { useEditor } from '@tiptap/react'
import { Fragment, Slice } from '@tiptap/pm/model'
import StarterKit from '@tiptap/starter-kit'
import Underline from '@tiptap/extension-underline'
import Link from '@tiptap/extension-link'
import Image from '@tiptap/extension-image'
import Placeholder from '@tiptap/extension-placeholder'
import { RichTextEditor } from '@mantine/tiptap'
import { Button, Group, Box, Pill } from '@mantine/core'
import { IconNotes, IconSend, IconCircleLetterAFilled, IconCircleLetterCFilled, IconMobiledata, IconPaperclip } from '@tabler/icons-react'
import { useMediaQuery } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import '@mantine/tiptap/styles.css'

const MAX_IMAGE_SIZE = 900

// Keep in sync with the limits in backend/internal/api/reply_attachments.go.
const MAX_ATTACHMENTS = 10
const MAX_ATTACHMENT_SIZE = 10 * 1024 * 1024
const MAX_ATTACHMENTS_TOTAL = 20 * 1024 * 1024

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function insertImageFile(view: any, file: File, pos?: number) {
  const reader = new FileReader()
  reader.onload = async () => {
    const src = await resizeImage(reader.result as string)
    const node = view.state.schema.nodes.image.create({ src })
    const { tr } = view.state
    view.dispatch(pos === undefined ? tr.replaceSelectionWith(node) : tr.insert(pos, node))
  }
  reader.readAsDataURL(file)
}

function insertPlainTextWithLineBreaks(view: any, rawText: string): boolean {
  const text = rawText.replace(/\r\n?/g, '\n')
  const lines = text.split('\n')
  const hardBreak = view.state.schema.nodes.hardBreak
  if (!hardBreak) return false

  const nodes = [] as any[]
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (line.length > 0) nodes.push(view.state.schema.text(line))
    if (i < lines.length - 1) nodes.push(hardBreak.create())
  }

  if (nodes.length === 0) return true

  const tr = view.state.tr.replaceSelection(new Slice(Fragment.fromArray(nodes), 0, 0)).scrollIntoView()
  view.dispatch(tr)
  return true
}

function isInCodeBlock(view: any): boolean {
  const { $from } = view.state.selection
  for (let depth = $from.depth; depth >= 0; depth--) {
    const node = $from.node(depth)
    if (node.type.spec.code || node.type.name === 'codeBlock') return true
  }
  return false
}

function resizeImage(dataUrl: string): Promise<string> {
  return new Promise((resolve) => {
    const img = new window.Image()
    img.onload = () => {
      if (img.width <= MAX_IMAGE_SIZE && img.height <= MAX_IMAGE_SIZE) {
        resolve(dataUrl)
        return
      }
      const scale = Math.min(MAX_IMAGE_SIZE / img.width, MAX_IMAGE_SIZE / img.height)
      const canvas = document.createElement('canvas')
      canvas.width = Math.round(img.width * scale)
      canvas.height = Math.round(img.height * scale)
      const ctx = canvas.getContext('2d')!
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
      const isPng = dataUrl.startsWith('data:image/png')
      resolve(canvas.toDataURL(isPng ? 'image/png' : 'image/jpeg', isPng ? undefined : 0.85))
    }
    img.src = dataUrl
  })
}

async function blobUrlToDataUrl(blobUrl: string): Promise<string | null> {
  try {
    const res = await fetch(blobUrl)
    if (!res.ok) return null
    const blob = await res.blob()
    return await new Promise((resolve) => {
      const reader = new FileReader()
      reader.onload = () => resolve(typeof reader.result === 'string' ? reader.result : null)
      reader.onerror = () => resolve(null)
      reader.readAsDataURL(blob)
    })
  } catch {
    return null
  }
}

async function normalizeBlobImageSources(html: string): Promise<string> {
  if (!html.includes('blob:') || typeof window === 'undefined') return html

  const parser = new DOMParser()
  const doc = parser.parseFromString(html, 'text/html')
  const images = Array.from(doc.querySelectorAll('img[src]'))

  for (const img of images) {
    const src = img.getAttribute('src')?.trim() || ''
    if (!src.startsWith('blob:')) continue
    const dataUrl = await blobUrlToDataUrl(src)
    if (dataUrl) {
      img.setAttribute('src', dataUrl)
    }
  }

  return doc.body.innerHTML
}

interface ReplyEditorProps {
  onSend: (html: string, text: string, files: File[]) => void | Promise<void>
  onSendAndLeaveActive?: (html: string, text: string, files: File[]) => void | Promise<void>
  onSendAndClose?: (html: string, text: string, files: File[]) => void | Promise<void>
  onAddNote?: (html: string, text: string) => void | Promise<void>
  signature?: string
  showHuploadControl?: boolean
  onInsertHuploadShare?: () => Promise<string>
}

export function ReplyEditor({ onSend, onSendAndLeaveActive, onSendAndClose, onAddNote, signature, showHuploadControl, onInsertHuploadShare }: ReplyEditorProps) {
  const isMobile = useMediaQuery('(max-width: 768px)')
  const initialContent = signature ? `<p></p><p>--</p>${signature}` : ''
  const [isInsertingHupload, setIsInsertingHupload] = useState(false)
  // Files pasted, dropped or picked for this reply. They are not part of the
  // editor document: they travel with the reply as real email attachments.
  const [files, setFiles] = useState<File[]>([])
  const filesRef = useRef<File[]>([])
  const fileInputRef = useRef<HTMLInputElement>(null)

  const updateFiles = (next: File[]) => {
    filesRef.current = next
    setFiles(next)
  }

  const addFiles = (incoming: File[]) => {
    let next = filesRef.current
    let total = next.reduce((sum, f) => sum + f.size, 0)
    for (const file of incoming) {
      let problem = ''
      if (file.size === 0) problem = 'is empty'
      else if (file.size > MAX_ATTACHMENT_SIZE) problem = `is larger than ${formatFileSize(MAX_ATTACHMENT_SIZE)}`
      else if (next.length >= MAX_ATTACHMENTS) problem = `would exceed the limit of ${MAX_ATTACHMENTS} files`
      else if (total + file.size > MAX_ATTACHMENTS_TOTAL) problem = `would exceed ${formatFileSize(MAX_ATTACHMENTS_TOTAL)} in total`
      if (problem) {
        notifications.show({ title: 'File not attached', message: `${file.name || 'File'} ${problem}`, color: 'red' })
        continue
      }
      next = [...next, file]
      total += file.size
    }
    if (next !== filesRef.current) updateFiles(next)
  }

  const editor = useEditor({
    extensions: [
      StarterKit,
      Underline,
      Link.configure({ openOnClick: false }),
      Image.configure({ inline: true, allowBase64: true }),
      Placeholder.configure({ placeholder: 'Write a reply...' }),
    ],
    content: initialContent,
    editorProps: {
      handlePaste(view, event) {
        // A file copied from a file manager arrives as a file (often together with its
        // name as plain text), so check for non-image files before anything else.
        const pastedFiles = Array.from(event.clipboardData?.files ?? [])
        if (pastedFiles.some((f) => !f.type.startsWith('image/'))) {
          event.preventDefault()
          const others: File[] = []
          for (const file of pastedFiles) {
            if (file.type.startsWith('image/')) insertImageFile(view, file)
            else others.push(file)
          }
          addFiles(others)
          return true
        }

        const plainText = event.clipboardData?.getData('text/plain')
        const htmlText = event.clipboardData?.getData('text/html')
        if (plainText && !htmlText) {
          if (isInCodeBlock(view)) {
            // Let ProseMirror handle plain text paste in code blocks to keep raw newlines.
            return false
          }
          event.preventDefault()
          return insertPlainTextWithLineBreaks(view, plainText)
        }

        const items = event.clipboardData?.items
        if (!items) return false
        for (const item of items) {
          if (item.type.startsWith('image/')) {
            event.preventDefault()
            const file = item.getAsFile()
            if (file) insertImageFile(view, file)
            return true
          }
        }
        return false
      },
      handleDrop(view, event) {
        const dropped = Array.from(event.dataTransfer?.files ?? [])
        if (!dropped.length) return false
        event.preventDefault()
        const pos = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos ?? view.state.selection.from
        const others: File[] = []
        for (const file of dropped) {
          if (file.type.startsWith('image/')) insertImageFile(view, file, pos)
          else others.push(file)
        }
        addFiles(others)
        return true
      },
    },
  })

  // Clears the editor right away, and puts the draft (text and files) back if sending fails.
  const submit = async (callback: ((html: string, text: string, files: File[]) => void | Promise<void>) | undefined) => {
    if (!editor || !callback || (editor.isEmpty && filesRef.current.length === 0)) return
    const html = await normalizeBlobImageSources(editor.getHTML())
    const text = editor.getText()
    const attached = filesRef.current
    editor.commands.setContent(initialContent)
    updateFiles([])
    try {
      await callback(html, text, attached)
    } catch (e: any) {
      editor.commands.setContent(html)
      updateFiles(attached)
      notifications.show({ title: 'Send failed', message: e?.message || 'Failed to send the reply', color: 'red' })
    }
  }

  const handleSend = () => submit(onSend)

  const handleSendAndLeaveActive = () => submit(onSendAndLeaveActive)

  const handleSendAndClose = () => submit(onSendAndClose)

  const handleAddNote = async () => {
    if (!editor || editor.isEmpty || !onAddNote) return
    if (filesRef.current.length > 0) {
      notifications.show({ title: 'Attachments not supported', message: 'Private notes cannot have attachments. Remove the files first.', color: 'red' })
      return
    }
    const html = await normalizeBlobImageSources(editor.getHTML())
    const text = editor.getText()
    editor.commands.setContent(initialContent)
    try {
      await onAddNote(html, text)
    } catch (e: any) {
      editor.commands.setContent(html)
      notifications.show({ title: 'Note failed', message: e?.message || 'Failed to save the note', color: 'red' })
    }
  }

  const handleInsertHupload = async () => {
    if (!editor || !onInsertHuploadShare || isInsertingHupload) return
    try {
      setIsInsertingHupload(true)
      const shareURL = await onInsertHuploadShare()
      if (!shareURL) return
      editor.chain().focus().insertContent(`<a href="${shareURL}">${shareURL}</a>`).run()
    } catch (e: any) {
      notifications.show({ title: 'Hupload error', message: e?.message || 'Failed to create share URL', color: 'red' })
    } finally {
      setIsInsertingHupload(false)
    }
  }

  return (
    <div>
      <RichTextEditor editor={editor} withTypographyStyles={false} styles={{ root: { border: 'none', borderRadius: 0 }, toolbar: { borderTop: '1px solid var(--mantine-color-default-border)', borderRadius: 0 } }}>
        <RichTextEditor.Toolbar sticky stickyOffset={0}>
          <RichTextEditor.ControlsGroup>
            <RichTextEditor.Bold />
            <RichTextEditor.Italic />
            <RichTextEditor.Underline />
            <RichTextEditor.Strikethrough />
          </RichTextEditor.ControlsGroup>
          <RichTextEditor.ControlsGroup>
            <RichTextEditor.BulletList />
            <RichTextEditor.OrderedList />
          </RichTextEditor.ControlsGroup>
          <RichTextEditor.ControlsGroup>
            <RichTextEditor.Link />
            <RichTextEditor.Unlink />
          </RichTextEditor.ControlsGroup>
          <RichTextEditor.ControlsGroup>
            <RichTextEditor.Blockquote />
            <RichTextEditor.Code />
            <RichTextEditor.CodeBlock />
          </RichTextEditor.ControlsGroup>
          <RichTextEditor.ControlsGroup>
            <RichTextEditor.Control
              onClick={() => fileInputRef.current?.click()}
              title="Attach files"
              aria-label="Attach files"
            >
              <IconPaperclip size={16} />
            </RichTextEditor.Control>
          </RichTextEditor.ControlsGroup>
          {showHuploadControl && (
            <RichTextEditor.ControlsGroup>
              <RichTextEditor.Control
                onClick={handleInsertHupload}
                title="Insert Hupload share URL"
                aria-label="Insert Hupload share URL"
                disabled={isInsertingHupload}
              >
                <IconMobiledata size={16} />
              </RichTextEditor.Control>
            </RichTextEditor.ControlsGroup>
          )}
        </RichTextEditor.Toolbar>
        <RichTextEditor.Content />
      </RichTextEditor>
      <input
        ref={fileInputRef}
        type="file"
        multiple
        hidden
        onChange={(e) => {
          addFiles(Array.from(e.target.files ?? []))
          e.target.value = ''
        }}
      />
      {files.length > 0 && (
        <Pill.Group mx="md" mt="xs">
          {files.map((file, i) => (
            <Pill
              key={`${file.name}-${i}`}
              withRemoveButton
              onRemove={() => updateFiles(filesRef.current.filter((_, j) => j !== i))}
              title={file.name}
            >
              {file.name} ({formatFileSize(file.size)})
            </Pill>
          ))}
        </Pill.Group>
      )}
      <Group justify="space-between" m="md">
        <Box>
          {onAddNote && (
            <Button variant="light" color="red" onClick={handleAddNote} size={isMobile ? 'sm' : undefined} px={isMobile ? 'xs' : undefined}>
              {isMobile ? <IconNotes size={16} /> : 'Add Private Note'}
            </Button>
          )}
        </Box>
        <Group gap="xs">
          {isMobile ? (
            <>
              {onSendAndClose && (
                <Button size="sm" px="xs" onClick={handleSendAndClose}>
                  <IconSend size={14} /><span style={{ fontSize: 10, margin: '0 1px' }}>+</span><IconCircleLetterCFilled size={14} />
                </Button>
              )}
              {onSendAndLeaveActive && (
                <Button size="sm" px="xs" onClick={handleSendAndLeaveActive}>
                  <IconSend size={14} /><span style={{ fontSize: 10, margin: '0 1px' }}>+</span><IconCircleLetterAFilled size={14} />
                </Button>
              )}
              <Button size="sm" px="xs" onClick={handleSend}>
                <IconSend size={16} />
              </Button>
            </>
          ) : (
            <>
              {onSendAndClose && (
                <Button variant="default" onClick={handleSendAndClose}>
                  Reply &amp; Close
                </Button>
              )}
              {onSendAndLeaveActive && (
                <Button variant="default" onClick={handleSendAndLeaveActive}>
                  Reply &amp; Leave Active
                </Button>
              )}
              <Button onClick={handleSend}>
                Reply
              </Button>
            </>
          )}
        </Group>
      </Group>
    </div>
  )
}
