/**
 * Item deadlines are UTC instants, except legacy date-only values represented
 * at UTC midnight. Keep that calendar day stable in every browser timezone.
 */
export function dueAtInputValue(
  value?: string,
  timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone,
): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  if (
    date.getUTCHours() === 0 &&
    date.getUTCMinutes() === 0 &&
    date.getUTCSeconds() === 0 &&
    date.getUTCMilliseconds() === 0
  ) {
    return `${date.toISOString().slice(0, 10)}T00:00`
  }
  const parts = localParts(date, timeZone)
  return `${parts.day}T${parts.time}`
}

/**
 * Convert a datetime-local control value to its UTC instant. Midnight retains
 * the historic date-only contract; other values are interpreted in local time.
 * A nonexistent wall time at a DST jump is rejected rather than silently moved.
 */
export function dueAtFromInputValue(
  value: string,
  timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone,
): string | undefined | null {
  if (!value) return undefined
  const match = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})$/.exec(value)
  if (!match) return null
  const day = match[1]!
  const hours = match[2]!
  const minutes = match[3]!
  if (hours === '00' && minutes === '00') return `${day}T00:00:00Z`

  const wallTime = Date.UTC(
    Number(day.slice(0, 4)),
    Number(day.slice(5, 7)) - 1,
    Number(day.slice(8, 10)),
    Number(hours),
    Number(minutes),
  )
  const offsets = new Set<number>()
  for (let dayOffset = -2; dayOffset <= 2; dayOffset++) {
    const instant = wallTime + dayOffset * 86_400_000
    const parts = localParts(new Date(instant), timeZone)
    const represented = Date.UTC(
      Number(parts.day.slice(0, 4)),
      Number(parts.day.slice(5, 7)) - 1,
      Number(parts.day.slice(8, 10)),
      Number(parts.time.slice(0, 2)),
      Number(parts.time.slice(3, 5)),
    )
    offsets.add(represented - instant)
  }

  const candidates = [...offsets]
    .map((offset) => new Date(wallTime - offset))
    .filter((candidate) => {
      const parts = localParts(candidate, timeZone)
      return parts.day === day && parts.time === `${hours}:${minutes}`
    })

  // A DST gap has no matching instant; a repeated fall-back hour has two.
  // Reject both instead of silently inventing or changing an instant.
  return candidates.length === 1 ? candidates[0]!.toISOString() : null
}

function localParts(date: Date, timeZone: string): { day: string; time: string } {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(date)
  const values = Object.fromEntries(parts.map(({ type, value }) => [type, value]))
  return {
    day: `${values.year}-${values.month}-${values.day}`,
    time: `${values.hour}:${values.minute}`,
  }
}
