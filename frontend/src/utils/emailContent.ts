// Display-time clean-up of email bodies. Nothing here changes what is stored.

export interface SplitContent {
  visible: string
  /** The reply chain, or '' when none was recognised. */
  quoted: string
}

// Quote containers written by Gmail, Apple Mail, Thunderbird and Proton Mail.
const QUOTE_SELECTOR = '.gmail_quote, .protonmail_quote, .moz-cite-prefix, blockquote[type="cite"]'
// Markers after which everything is the earlier conversation (Outlook, Yahoo).
const CHAIN_SELECTOR = '#appendonsend, #divRplyFwdMsg, .yahoo_quoted'

function hasContent(node: ParentNode & Node): boolean {
  return Boolean(node.textContent?.trim()) || node.querySelector('img') !== null
}

// Outlook desktop has no class or id on its reply header. It is a block with a
// top border that starts with bold labels (From:, Sent:, To:, Subject:). Labels
// are localised, so match their shape rather than their text.
function isOutlookReplyHeader(el: Element): boolean {
  if (!/border-top\s*:[^;]*solid/i.test(el.getAttribute('style') ?? '')) return false
  const labels = Array.from(el.querySelectorAll('b, strong'))
    .map((b) => b.textContent?.trim() ?? '')
    .filter((label) => label.endsWith(':'))
  return labels.length >= 3 && (el.textContent ?? '').trim().startsWith(labels[0])
}

// True when the author wrote below or between the quotes, in which case
// folding the quote would hide part of the answer.
function hasTextAfterQuote(fragment: DocumentFragment): boolean {
  const first = fragment.querySelector('blockquote')
  if (!first) return true // e.g. a Gmail forward: the "quote" is the message
  const rest = document.createRange()
  rest.setStartAfter(first)
  rest.setEnd(fragment, fragment.childNodes.length)
  const after = rest.cloneContents()
  after.querySelectorAll('blockquote').forEach((quote) => quote.remove())
  return hasContent(after)
}

// Outlook rewrites a multi-line <pre> as one <pre> per line. Join runs of
// single-line blocks back together; multi-line blocks are left alone.
function mergeSplitPreBlocks(root: Element) {
  const isSingleLine = (pre: Element) => !(pre.textContent ?? '').trim().includes('\n')

  Array.from(root.querySelectorAll('pre')).forEach((pre) => {
    if (!pre.parentNode || !isSingleLine(pre)) return
    for (;;) {
      let next = pre.nextSibling
      while (next && next.nodeType === Node.TEXT_NODE && !next.textContent?.trim()) next = next.nextSibling
      if (!(next instanceof Element) || next.tagName !== 'PRE' || !isSingleLine(next)) return
      while (pre.nextSibling !== next) pre.nextSibling?.remove()
      pre.append('\n', ...Array.from(next.childNodes))
      next.remove()
    }
  })
}

/** Repairs already sanitized email HTML and separates the reply chain from it. */
export function splitEmailHtml(html: string): SplitContent {
  // Parsed in an inert document: no scripts run and no images load.
  const { body } = new DOMParser().parseFromString(html, 'text/html')
  mergeSplitPreBlocks(body)
  const whole = { visible: body.innerHTML, quoted: '' }

  const marker = Array.from(body.querySelectorAll('*')).find(
    (el) => el.matches(QUOTE_SELECTOR) || el.matches(CHAIN_SELECTOR) || isOutlookReplyHeader(el),
  )
  if (!marker) return whole

  const range = body.ownerDocument.createRange()
  range.setStartBefore(marker)
  range.setEnd(body, body.childNodes.length)
  const isQuote = marker.matches(QUOTE_SELECTOR)
  const chain = range.extractContents()

  // Keep a message that is nothing but a quote or a forward fully visible.
  if (!hasContent(body) || !hasContent(chain) || (isQuote && hasTextAfterQuote(chain))) return whole

  const holder = body.ownerDocument.createElement('div')
  holder.append(chain)
  return { visible: body.innerHTML, quoted: holder.innerHTML }
}

/** Same as splitEmailHtml for messages that only have a plain text body. */
export function splitEmailText(text: string): SplitContent {
  const lines = text.split(/\r?\n/)
  let start = lines.findIndex(
    (line, i) =>
      /^-{2,}\s*Original Message\s*-{2,}\s*$/i.test(line.trim()) ||
      (/^From: /.test(line) && /^(Sent|Date): /.test(lines[i + 1] ?? '')),
  )

  if (start === -1) {
    // A trailing block of "> " lines, with the "On ... wrote:" line above it.
    let i = lines.length
    while (i > 0 && (lines[i - 1].startsWith('>') || !lines[i - 1].trim())) i--
    if (!lines.slice(i).some((line) => line.startsWith('>'))) return { visible: text, quoted: '' }
    start = i
    if (i > 0 && lines[i - 1].trim().endsWith(':')) {
      // The attribution line is often wrapped: take its whole paragraph if short.
      let top = i - 1
      while (top > 0 && lines[top - 1].trim()) top--
      start = i - top <= 3 ? top : i - 1
    }
  }

  const visible = lines.slice(0, start).join('\n').trimEnd()
  if (!visible.trim()) return { visible: text, quoted: '' }
  return { visible, quoted: lines.slice(start).join('\n') }
}
