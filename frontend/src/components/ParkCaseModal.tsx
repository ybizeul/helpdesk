import { useState } from 'react'
import { Modal, NumberInput, Button, Group, Stack, Text } from '@mantine/core'

const DEFAULT_PARK_DAYS = 7
const MAX_PARK_DAYS = 3650

interface ParkCaseModalProps {
  opened: boolean
  onClose: () => void
  /** Number of cases being parked. */
  count?: number
  /** Parks the case(s). Handles its own errors, and resolves to whether it worked. */
  onPark: (days: number) => Promise<boolean>
}

export function ParkCaseModal({ opened, onClose, count = 1, onPark }: ParkCaseModalProps) {
  const [days, setDays] = useState<number | string>(DEFAULT_PARK_DAYS)
  const [loading, setLoading] = useState(false)
  const valid = typeof days === 'number' && Number.isInteger(days) && days >= 1 && days <= MAX_PARK_DAYS

  const handleClose = () => {
    if (loading) return
    setDays(DEFAULT_PARK_DAYS)
    onClose()
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!valid || loading) return
    setLoading(true)
    const parked = await onPark(days)
    setLoading(false)
    if (parked) {
      setDays(DEFAULT_PARK_DAYS)
      onClose()
    }
  }

  return (
    <Modal opened={opened} onClose={handleClose} title={count > 1 ? `Park ${count} cases` : 'Park case'} centered size="sm">
      <form onSubmit={handleSubmit}>
        <Stack gap="md">
          <NumberInput
            label="Number of days"
            value={days}
            onChange={setDays}
            min={1}
            max={MAX_PARK_DAYS}
            allowDecimal={false}
            allowNegative={false}
            required
            data-autofocus
            error={valid ? undefined : `Enter a number of days from 1 to ${MAX_PARK_DAYS}`}
          />
          <Text size="sm" c="dimmed">
            {count > 1 ? 'The cases become' : 'The case becomes'} active again after this period.
          </Text>
          <Group justify="flex-end" gap="sm">
            <Button variant="default" onClick={handleClose} disabled={loading}>Cancel</Button>
            <Button type="submit" loading={loading} disabled={!valid}>Park</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
