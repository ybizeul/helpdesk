import { useState } from 'react'
import { Alert, Badge, Button, Checkbox, Group, Modal, SegmentedControl, Stack, Table, Text, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { api, type CustomerCase, type CustomerLookup } from '../api/client'

// Export and erase everything held about one customer, for data access and
// erasure requests. Admin only: the API refuses anyone else.
export function CustomerDataPanel() {
  const [email, setEmail] = useState('')
  const [lookup, setLookup] = useState<CustomerLookup | null>(null)
  const [busy, setBusy] = useState(false)
  const [includePrivate, setIncludePrivate] = useState(true)
  const [eraseOpen, setEraseOpen] = useState(false)
  const [mode, setMode] = useState<'delete' | 'anonymize'>('delete')
  const [confirmEmail, setConfirmEmail] = useState('')
  const [purgeMail, setPurgeMail] = useState(true)

  const fail = (title: string, e: unknown) => notifications.show({ title, message: e instanceof Error ? e.message : String(e), color: 'red' })

  const search = async () => {
    setBusy(true)
    try {
      setLookup(await api.customers.lookup(email.trim()))
    } catch (e) {
      setLookup(null)
      fail('Lookup failed', e)
    } finally {
      setBusy(false)
    }
  }

  const exportData = async () => {
    if (!lookup) return
    setBusy(true)
    try {
      await api.customers.export(lookup.email, includePrivate)
      notifications.show({ title: 'Export ready', message: 'The archive was downloaded', color: 'green' })
    } catch (e) {
      fail('Export failed', e)
    } finally {
      setBusy(false)
    }
  }

  const erase = async () => {
    if (!lookup) return
    setBusy(true)
    try {
      const r = await api.customers.erase(lookup.email, mode, purgeMail)
      let done = r.mode === 'delete' ? `${r.deleted} case(s) deleted` : `${r.anonymized} case(s) anonymized`
      if (r.purge_mail) done += `, ${r.mail_purged} email(s) deleted from the mail server`
      const skipped = r.mail_skipped.length > 0 ? ` No IMAP settings, so mail was not purged for: ${r.mail_skipped.join(', ')}.` : ''
      notifications.show({
        title: 'Erasure complete',
        message: r.failed > 0 ? `${done}, ${r.failed} failed. Run it again.${skipped}` : `${done}.${skipped}`,
        color: r.failed > 0 || skipped ? 'orange' : 'green',
        autoClose: skipped ? false : 5000,
      })
      setEraseOpen(false)
      setConfirmEmail('')
      setLookup(await api.customers.lookup(lookup.email))
    } catch (e) {
      fail('Erasure failed', e)
    } finally {
      setBusy(false)
    }
  }

  const own = lookup?.cases.filter((c: CustomerCase) => c.role === 'requester') ?? []
  const mentioned = lookup?.cases.filter((c: CustomerCase) => c.role === 'participant') ?? []
  const erasable = own.filter((c) => !c.erased)

  const rows = (cases: CustomerCase[]) =>
    cases.map((c) => (
      <Table.Tr key={c.id}>
        <Table.Td>#{c.number}</Table.Td>
        <Table.Td>{c.subject}{c.erased && <Badge ml="xs" size="xs" color="gray">erased</Badge>}</Table.Td>
        <Table.Td>{c.messages}{c.private_notes > 0 ? ` (${c.private_notes} private)` : ''}</Table.Td>
        <Table.Td>{c.attachments}</Table.Td>
      </Table.Tr>
    ))

  const header = (
    <Table.Thead>
      <Table.Tr><Table.Th>Case</Table.Th><Table.Th>Subject</Table.Th><Table.Th>Messages</Table.Th><Table.Th>Files</Table.Th></Table.Tr>
    </Table.Thead>
  )

  return (
    <Stack>
      <Text fw={600}>Customer data</Text>
      <Text size="sm" c="dimmed">
        Find everything held about an email address, to answer a request for a copy or for erasure. Cases the customer started are exported or erased whole, private notes included.
        Cases where the address only appears in someone else's conversation are exported (only the messages that name it) but never erased.
      </Text>
      <Group align="flex-end">
        <TextInput
          style={{ flex: 1 }}
          label="Customer email address"
          placeholder="customer@example.com"
          value={email}
          onChange={(e) => setEmail(e.currentTarget.value)}
          onKeyDown={(e) => { if (e.key === 'Enter' && email.trim()) search() }}
        />
        <Button onClick={search} loading={busy} disabled={!email.trim()}>Find</Button>
      </Group>

      {lookup && (
        <Stack>
          {lookup.cases.length === 0 && <Text size="sm">Nothing found for {lookup.email}.</Text>}
          {own.length > 0 && (
            <>
              <Text size="sm" fw={500}>Cases started by {lookup.email}</Text>
              <Table withTableBorder>{header}<Table.Tbody>{rows(own)}</Table.Tbody></Table>
            </>
          )}
          {mentioned.length > 0 && (
            <>
              <Text size="sm" fw={500}>Cases that only mention {lookup.email}</Text>
              <Table withTableBorder>{header}<Table.Tbody>{rows(mentioned)}</Table.Tbody></Table>
              <Text size="xs" c="dimmed">These belong to other people and will not be erased. Review them by hand.</Text>
            </>
          )}
          {lookup.cases.length > 0 && (
            <>
              <Checkbox
                label="Include private notes in the export"
                checked={includePrivate}
                onChange={(e) => setIncludePrivate(e.currentTarget.checked)}
              />
              <Group>
                <Button variant="light" onClick={exportData} loading={busy}>Export (ZIP)</Button>
                <Button variant="light" color="red" disabled={erasable.length === 0} onClick={() => { setMode('delete'); setConfirmEmail(''); setEraseOpen(true) }}>
                  Erase…
                </Button>
              </Group>
            </>
          )}
        </Stack>
      )}

      <Modal opened={eraseOpen} onClose={() => setEraseOpen(false)} title="Erase customer data" centered>
        <Stack>
          <Text size="sm">
            {erasable.length} case(s) started by <b>{lookup?.email}</b> will be erased, with their messages, private notes, original emails and attachments. This cannot be undone.
          </Text>
          <SegmentedControl
            value={mode}
            onChange={(v) => setMode(v as 'delete' | 'anonymize')}
            data={[
              { value: 'delete', label: 'Delete cases' },
              { value: 'anonymize', label: 'Keep empty cases' },
            ]}
          />
          <Text size="xs" c="dimmed">
            {mode === 'delete'
              ? 'The cases disappear completely.'
              : 'Each case keeps its number, status and dates for statistics, with no subject, name, address or content.'}
          </Text>
          <Checkbox
            label="Also permanently delete the emails from the mail server"
            description="Removes them from the inbox, the Deleted folder and the Sent folder of the mailbox. If the mail server cannot be reached, nothing is erased and you can try again. Without it, source emails are only moved to the Deleted folder."
            checked={purgeMail}
            onChange={(e) => setPurgeMail(e.currentTarget.checked)}
          />
          <Alert color="yellow" variant="light">
            Not covered: backups, and files in Hupload. Remove those separately.
          </Alert>
          <TextInput
            label="Type the email address to confirm"
            value={confirmEmail}
            onChange={(e) => setConfirmEmail(e.currentTarget.value)}
          />
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setEraseOpen(false)}>Cancel</Button>
            <Button color="red" loading={busy} disabled={confirmEmail.trim().toLowerCase() !== lookup?.email} onClick={erase}>
              Erase
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Stack>
  )
}
