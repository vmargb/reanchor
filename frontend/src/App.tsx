import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Call, Events } from '@wailsio/runtime'
import './style.css'
import Dashboard from './Dashboard'

type Settings = { start: number; min: number; max: number; minutes: number; volume: number; onTop: boolean; category: number }
type View = { categories: { id: number; name: string; start: number }[]; status: string; task: string; interval: number; remaining: number; bells: number; drifts: number; chunk: string; queue: string[] | null; settings: Settings; history: { id: number; category: string; task: string; active: number; drifts: number; final: number }[] | null; shortcutError: string }
type ReviewInput = { rating: string; focus: number; cadence: string; accomplished: string }

const call = (method: string, ...args: unknown[]) => Call.ByName(`main.App.${method}`, ...args)
let audio: AudioContext | undefined

function beep(volume: number) {
  if (!audio) return
  audio.resume()
  const o = audio.createOscillator(), g = audio.createGain()
  o.frequency.value = 528
  g.gain.setValueAtTime(volume * volume, audio.currentTime)
  g.gain.exponentialRampToValueAtTime(0.001, audio.currentTime + 0.8)
  o.connect(g).connect(audio.destination)
  o.start()
  o.stop(audio.currentTime + 0.8)
}

type Entry = { kind: string; at: number; since: number; interval: number }
const labels: Record<string, string> = {
  start: 'Session started',
  bell: 'Bell',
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

const clock = (s: number) => `${Math.floor(Math.ceil(s) / 60)}:${String(Math.ceil(s) % 60).padStart(2, '0')}`

function App() {
  const [v, setV] = useState<View>()
  const [task, setTask] = useState('')
  const [page, setPage] = useState<'focus' | 'stats'>('focus')
  const [picked, setPicked] = useState<number>()
  const [name, setName] = useState('')
  const [rename, setRename] = useState<{ id: number; name: string }>()
  const [renameError, setRenameError] = useState('')
  const [minutes, setMinutes] = useState<number>()
  const [draft, setDraft] = useState<Settings>()
  const [next, setNext] = useState('')
  const [chunks, setChunks] = useState<{ name: string; active: number; done: boolean }[]>([])
  const [error, setError] = useState('')
  const [timeline, setTimeline] = useState<{ id: number; events: Entry[] }>()
  const [detailReview, setDetailReview] = useState(false)
  const [focusScore, setFocusScore] = useState(3)
  const [cadence, setCadence] = useState('about_right')
  const [accomplished, setAccomplished] = useState('half')

  useEffect(() => {
    call('State').then(setV)
    const offState = Events.On('state', e => setV(e.data as View))
    const offBeep = Events.On('beep', e => beep(e.data as number))
    return () => { offState(); offBeep() }
  }, [])

  if (!v) return null
  const idle = v.status === 'idle', review = v.status === 'review'
  const length = minutes ?? v.settings.minutes
  const start = () => { audio ??= new AudioContext(); audio.resume(); call('Start', category, task, length) }
  const category = v.categories.some(c => c.id === (picked ?? v.settings.category)) ? (picked ?? v.settings.category) : 0
  const refresh = () => call('State').then(setV)
  const addCategory = () => call('AddCategory', name).then(id => { setPicked(id as number); setName(''); refresh() }, () => {})
  const saveName = () => rename && call('RenameCategory', rename.id, rename.name).then(() => { setRename(undefined); setRenameError(''); refresh() }, e => setRenameError(String(e)))
  const showTimeline = (id: number) => (call('Chunks', id).then(c => setChunks(c as typeof chunks)), timeline?.id === id ? setTimeline(undefined) : call('Timeline', id).then(events => setTimeline({ id, events: events as Entry[] })))
  const interval = idle ? v.categories.find(c => c.id === category)?.start || v.settings.start : v.interval
  const field = 'w-24 border-b border-teal-600 bg-transparent text-center'
  const save = () => call('Save', draft).then(() => { setDraft(undefined); setMinutes(undefined); call('State').then(setV) }, e => setError(String(e)))
  const preview = () => { audio ??= new AudioContext(); if (draft) call('TestBell', Number((document.querySelector('input[type=range]') as HTMLInputElement).value)) }
  const num = (label: string, key: 'start' | 'min' | 'max' | 'volume', step = 1) => draft &&
    <label className="flex justify-between">{label}<input type="number" step={step} min="0" max={key === 'volume' ? 1 : undefined} className={field} value={draft[key]} onChange={e => setDraft({ ...draft, [key]: Number(e.target.value) })} /></label>

  const sendReview = (rating: string) => {
    const payload: ReviewInput = detailReview
      ? { rating, focus: focusScore, cadence, accomplished }
      : { rating, focus: 0, cadence: '', accomplished: '' }
    call('Review', payload).then(() => setDetailReview(false))
  }

  const eventLabel = (e: Entry) =>
    e.kind === 'drift' && e.since <= 15 ? 'Drift shortly after bell' : (labels[e.kind] ?? e.kind)

  return (
    <main className="mx-auto flex max-w-sm flex-col items-center gap-5 p-8 text-center">
      <h1 className="text-xl">ReAnchor</h1>
      <nav className="flex gap-2"><button aria-pressed={page === 'focus'} onClick={() => setPage('focus')}>Focus</button><button aria-pressed={page === 'stats'} onClick={() => setPage('stats')}>Dashboard</button></nav>
      {page === 'stats' ? <Dashboard /> : <>
      {idle && <>
        <div className="flex flex-wrap justify-center gap-2">
          <select aria-label="Category" className="bg-teal-950 p-2" value={category} onChange={e => setPicked(Number(e.target.value))}>
            <option value={0}>Uncategorised ({Math.round(v.settings.start)}s)</option>
            {v.categories.map(c => <option key={c.id} value={c.id}>{c.name}{c.start ? ` (${Math.round(c.start)}s)` : ''}</option>)}
          </select>
          {category > 0 && <button className="text-sm" onClick={() => { setRenameError(''); setRename({ id: category, name: v.categories.find(c => c.id === category)!.name }) }}>Rename</button>}
          {category > 0 && <button className="text-sm" onClick={() => call('RemoveCategory', category).then(refresh)}>Remove</button>}
          <button className="text-sm" onClick={() => call('ResetCategoryInterval', category).then(refresh)}>Reset interval</button>
        </div>
        {rename && rename.id === category && <form className="flex gap-2" onSubmit={e => { e.preventDefault(); saveName() }}>
          <input autoFocus aria-label="New name" className="border-b border-teal-600 bg-transparent" value={rename.name} onChange={e => setRename({ ...rename, name: e.target.value })} />
          <button className="text-sm">Save</button>
          <button type="button" className="text-sm" onClick={() => setRename(undefined)}>Cancel</button>
        </form>}
        {rename && renameError && <p role="alert" className="text-sm">{renameError}</p>}
        <form className="flex gap-2" onSubmit={e => { e.preventDefault(); addCategory() }}>
          <input className="border-b border-teal-600 bg-transparent" placeholder="New category" value={name} onChange={e => setName(e.target.value)} />
          <button className="text-sm">Add</button>
        </form>
      </>}
      {idle && <>
        <textarea rows={3} aria-label="Tasks" className="w-full border-b border-teal-600 bg-transparent p-2 text-center" placeholder="Small next steps, one per line (optional)" value={task} onChange={e => setTask(e.target.value)} />
        <label>Session length <input type="number" min="1" className={field} value={length} onChange={e => setMinutes(Number(e.target.value))} /> minutes</label>
      </>}
      {!idle && !review && <p>{v.chunk || 'Focus session'}{v.status === 'paused' && ', paused'}</p>}
      {!review && <div className="flex size-52 shrink-0 items-center justify-center rounded-full border-4 border-teal-700 text-5xl tabular-nums">{clock(idle ? length * 60 : v.remaining)}</div>}
      {review ? <div className="flex w-full flex-col gap-2 text-left text-sm">
        <p className="text-center">Session over. When you heard the bell, where was your mind usually?</p>
        <button onClick={() => sendReview('focused')}>Mostly on the work</button>
        <button onClick={() => sendReview('mixed')}>About half and half</button>
        <button onClick={() => sendReview('distracted')}>Mostly drifted already</button>
        <button type="button" className="text-sm opacity-80" onClick={() => setDetailReview(d => !d)}>
          {detailReview ? 'Hide A/B/C details' : 'Detailed review (A/B/C)'}
        </button>
        {detailReview && <div className="flex flex-col gap-2 rounded-xl bg-teal-950 p-3">
          <label className="flex justify-between">A. Focus (1–5)
            <select className="bg-teal-900 px-2 py-1" value={focusScore} onChange={e => setFocusScore(Number(e.target.value))}>
              {[1, 2, 3, 4, 5].map(n => <option key={n} value={n}>{n}</option>)}
            </select>
          </label>
          <label className="flex justify-between">B. Reminders
            <select className="bg-teal-900 px-2 py-1" value={cadence} onChange={e => setCadence(e.target.value)}>
              <option value="too_frequent">Too frequent</option>
              <option value="about_right">About right</option>
              <option value="too_infrequent">Too infrequent</option>
            </select>
          </label>
          <label className="flex justify-between">C. Accomplished
            <select className="bg-teal-900 px-2 py-1" value={accomplished} onChange={e => setAccomplished(e.target.value)}>
              <option value="nothing">Nothing</option>
              <option value="little">A little</option>
              <option value="half">About half</option>
              <option value="most">Most of it</option>
              <option value="everything">Everything</option>
            </select>
          </label>
          <button onClick={() => sendReview('')}>Submit A/B/C review</button>
        </div>}
        <button className="text-sm opacity-70" onClick={() => sendReview('skipped')}>Skip rating</button>
      </div> : idle ? <button className="bg-teal-200 text-teal-950" onClick={start}>Start session</button> : <>
        <p className="text-sm">When you hear the bell, come back to your work. No need to open this.</p>
        <button className="w-full bg-teal-200 text-teal-950" onClick={() => call('Drifted')}>My mind drifted</button>
        {v.chunk && <button onClick={() => call('NextChunk')}>Done, next (Ctrl+Shift+Enter)</button>}
        {v.queue && v.queue.length > 0 && <p className="text-sm opacity-70">Up next: {v.queue.join(', ')}</p>}
        <form onSubmit={e => { e.preventDefault(); call('AddChunk', next); setNext('') }}>
          <input aria-label="Add a task" className="border-b border-teal-600 bg-transparent text-center" placeholder="Add a task, press Enter" value={next} onChange={e => setNext(e.target.value)} />
        </form>
        <div className="flex gap-2">
          <button onClick={() => call('TogglePause')}>{v.status === 'paused' ? 'Resume' : 'Pause'}</button>
          <button onClick={() => call('End')}>End session</button>
        </div>
      </>}
      <p className="text-sm opacity-70">Bell every {Math.round(interval)}s{!idle && `. ${v.bells} bells, ${v.drifts} drifts reported`}.</p>
      <p className="text-sm opacity-70">{v.shortcutError ? `Shortcut unavailable: ${v.shortcutError}` : 'Press Ctrl+Shift+Space anywhere when you notice you drifted.'}</p>
      {idle && (draft ? <div className="flex w-full flex-col gap-2 text-left text-sm">
        {num('Bell interval (seconds)', 'start')}{num('Shortest (seconds)', 'min')}{num('Longest (seconds)', 'max')}<label className="flex justify-between">Volume<input type="range" min="0" max="1" step="0.05" value={draft.volume} onChange={e => setDraft({ ...draft, volume: Number(e.target.value) })} onPointerUp={preview} onKeyUp={preview} /></label>
        <button onClick={preview}>Play bell</button>
        <label className="flex justify-between">Keep window on top<input type="checkbox" checked={draft.onTop} onChange={e => setDraft({ ...draft, onTop: e.target.checked })} /></label>
        {error && <p role="alert">{error}</p>}
        <button onClick={save}>Save settings</button>
      </div> : <button className="text-sm" onClick={() => { setError(''); setDraft(v.settings) }}>Settings</button>)}
      {idle && v.history && <ul className="w-full text-left text-sm opacity-80">
        {v.history.map(h => <li key={h.id}>
          <button className="text-left" aria-expanded={timeline?.id === h.id} onClick={() => showTimeline(h.id)}>{h.category}{h.task && `, ${h.task}`}: {Math.round(h.active / 60)} min, {h.drifts} drifts, ended at {Math.round(h.final)}s</button>
          {timeline?.id === h.id && chunks.map((c, i) => <p key={i}>{c.done ? '✓' : '…'} {c.name}: {clock(c.active)}</p>)}
          {timeline?.id === h.id && (timeline.events.length === 0 ? <p>No events were recorded for this session.</p> : <ol className="my-2 border-l border-teal-700 pl-3">
            {timeline.events.map((e, i, all) => <li key={i} className="mb-1">
              <span className="tabular-nums">{clock(e.at)}</span> {eventLabel(e)}
              <div className="opacity-70">{i === 0 ? `Initial interval: ${e.interval}s` : `${Math.round(e.since)}s since checkpoint. ${e.interval === all[i - 1].interval ? `Interval stays ${e.interval}s` : `Interval ${all[i - 1].interval}s → ${e.interval}s`}`}</div>
            </li>)}
          </ol>)}
        </li>)}
      </ul>}
      </>}
    </main>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
