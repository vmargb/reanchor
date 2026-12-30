export type TimelineEntry = { kind: string; at: number; since: number; interval: number }

const labels: Record<string, string> = {
  start: 'Session started',
  drift: 'You noticed a drift',
  caught: 'Bell caught a drift',
  paused: 'Paused',
  resumed: 'Resumed',
  ended: 'Ended early',
  completed: 'Time completed',
  reviewed: 'Review submitted',
  focused: 'Review: mostly on the work',
  mixed: 'Review: half and half',
  distracted: 'Review: mostly drifted',
  skipped: 'Review skipped',
}

const clock = (s: number) => `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(Math.floor(s % 60)).padStart(2, '0')}`

// folds each run of bells into one row that starts where the quiet stretch began
function fold(events: TimelineEntry[]) {
  const rows: { at: number; title: string; interval: number }[] = []
  let from = 0, last: TimelineEntry | undefined
  const flush = () => {
    if (last) rows.push({ at: from, title: `No drift reported until ${clock(last.at)}`, interval: last.interval })
    last = undefined
  }
  events.forEach((e, i) => {
    if (e.kind === 'bell') {
      // the bell that caught a drift is already covered by the "caught" row
      if (events[i + 1]?.kind !== 'caught') last = e
      return
    }
    flush()
    rows.push({ at: e.at, title: labels[e.kind] ?? e.kind, interval: e.interval })
    from = e.at
  })
  flush()
  return rows
}

export function Timeline({ events }: { events: TimelineEntry[] }) {
  if (events.length === 0) return <p>No events were recorded for this session.</p>
  return (
    <ol className="my-2 border-l border-teal-700 pl-3">
      {fold(events).map((r, i, all) => (
        <li key={i} className="mb-1">
          <span className="tabular-nums">{clock(r.at)}</span> {r.title}
          {(i === 0 || r.interval !== all[i - 1].interval) && (
            <div className="opacity-70">{i === 0 ? 'Initial' : 'New'} interval: {r.interval}s</div>
          )}
        </li>
      ))}
    </ol>
  )
}
