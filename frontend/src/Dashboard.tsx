import { Timeline, type TimelineEntry } from './Timeline'
import { useEffect, useState } from 'react'
import { Call } from '@wailsio/runtime'

type Totals = { name: string; today: number; week: number; month: number; all: number }
type Bar = { label: string; seconds: number }
type Data = { selected: Totals; categories: Totals[]; days: Bar[]; weeks: Bar[]; months: Bar[] }
type SessionRow = {
  id: number; category: string; task: string; active: number; drifts: number; final: number
  rating: string; focus: number; cadence: string; accomplished: string; started: number
}

const hours = (s: number) => s < 3600 ? `${Math.round(s / 60)}m` : `${(s / 3600).toFixed(1)}h`

export default function Dashboard() {
  const [data, setData] = useState<Data>()
  const [filter, setFilter] = useState('')
  const [period, setPeriod] = useState<'days' | 'weeks' | 'months'>('days')
  const [sessions, setSessions] = useState<SessionRow[]>([])
  const [openTimeline, setOpenTimeline] = useState<{ id: number; events: TimelineEntry[] }>()

  useEffect(() => {
    const load = () => Call.ByName('main.App.Stats', filter).then(d => setData(d as Data))
    load()
    const id = setInterval(load, 5000)
    return () => clearInterval(id)
  }, [filter])

  useEffect(() => {
    Call.ByName('main.App.Sessions', filter).then(rows => setSessions((rows as SessionRow[]) ?? []))
  }, [filter, data])

  if (!data) return null
  const bars = data[period], top = Math.max(1, ...bars.map(b => b.seconds)), t = data.selected

  const toggleTimeline = (id: number) =>
    openTimeline?.id === id
      ? setOpenTimeline(undefined)
      : Call.ByName('main.App.Timeline', id).then(events => setOpenTimeline({ id, events: (events as TimelineEntry[]) ?? [] }))

  return (
    <section className="flex w-full flex-col gap-4 text-sm">
      <select aria-label="Show category" className="bg-teal-950 p-2" value={filter} onChange={e => setFilter(e.target.value)}>
        <option value="">All categories</option>
        {data.categories.map(c => <option key={c.name}>{c.name}</option>)}
      </select>
      <div className="grid grid-cols-2 gap-2">
        {([['Today', t.today], ['This week', t.week], ['This month', t.month], ['All time', t.all]] as const).map(([label, s]) =>
          <div key={label} className="rounded-xl bg-teal-950 p-3"><div className="text-2xl">{hours(s)}</div>{label}</div>)}
      </div>
      <div className="flex justify-center gap-2">
        {(['days', 'weeks', 'months'] as const).map(p => <button key={p} aria-pressed={period === p} onClick={() => setPeriod(p)}>{p === 'days' ? 'Daily' : p === 'weeks' ? 'Weekly' : 'Monthly'}</button>)}
      </div>
      <ul className="flex flex-col gap-1">
        {bars.map(b => <li key={b.label} className="flex items-center gap-2">
          <span className="w-16 text-left">{b.label}</span>
          <span className="flex-1"><span className="block h-3 rounded bg-teal-300" style={{ width: `${(b.seconds / top) * 100}%` }} /></span>
          <span className="w-10 text-right tabular-nums">{hours(b.seconds)}</span>
        </li>)}
      </ul>
      <table className="w-full text-right tabular-nums">
        <thead><tr><th className="text-left">Category</th><th>Today</th><th>Week</th><th>Month</th><th>Total</th></tr></thead>
        <tbody>{data.categories.map(c => <tr key={c.name}><td className="text-left">{c.name}</td><td>{hours(c.today)}</td><td>{hours(c.week)}</td><td>{hours(c.month)}</td><td>{hours(c.all)}</td></tr>)}</tbody>
      </table>
      <div className="flex flex-col gap-2 text-left">
        <h2 className="font-medium">Session history</h2>
        {sessions.map(s => (
          <div key={s.id} className="rounded-xl bg-teal-950 p-3">
            <button className="w-full text-left" onClick={() => toggleTimeline(s.id)}>
              <div>{s.category}{s.task ? ` — ${s.task}` : ''}</div>
              <div className="text-xs opacity-75">
                {Math.round(s.active / 60)}m · {s.drifts} drifts · final {Math.round(s.final)}s
                {s.focus ? ` · A:${s.focus}/5` : ''}
                {s.cadence ? ` · B:${s.cadence.replace('_', ' ')}` : ''}
                {s.accomplished ? ` · C:${s.accomplished}` : ''}
              </div>
            </button>
            {openTimeline?.id === s.id && (
              <Timeline events={openTimeline.events} />
            )}
          </div>
        ))}
      </div>
    </section>
  )
}
