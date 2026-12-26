import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Call, Events } from '@wailsio/runtime'
import './style.css'
import Dashboard from './Dashboard'

type Settings = { start: number; min: number; max: number; minutes: number; volume: number; onTop: boolean; category: number }
type View = { categories: { id: number; name: string }[]; status: string; task: string; interval: number; remaining: number; bells: number; drifts: number; settings: Settings; history: { task: string; active: number; drifts: number; final: number }[] | null; shortcutError: string }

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
  const [error, setError] = useState('')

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
  const field = 'w-24 border-b border-teal-600 bg-transparent text-center'
  const save = () => call('Save', draft).then(() => { setDraft(undefined); setMinutes(undefined); call('State').then(setV) }, e => setError(String(e)))
  const preview = () => { audio ??= new AudioContext(); if (draft) call('TestBell', Number((document.querySelector('input[type=range]') as HTMLInputElement).value)) }
  const num = (label: string, key: 'start' | 'min' | 'max' | 'volume', step = 1) => draft &&
    <label className="flex justify-between">{label}<input type="number" step={step} min="0" max={key === 'volume' ? 1 : undefined} className={field} value={draft[key]} onChange={e => setDraft({ ...draft, [key]: Number(e.target.value) })} /></label>

  return (
    <main className="mx-auto flex max-w-sm flex-col items-center gap-5 p-8 text-center">
      <h1 className="text-xl">ReAnchor</h1>
      <nav className="flex gap-2"><button aria-pressed={page === 'focus'} onClick={() => setPage('focus')}>Focus</button><button aria-pressed={page === 'stats'} onClick={() => setPage('stats')}>Dashboard</button></nav>
      {page === 'stats' ? <Dashboard /> : <>
      {idle && <>
        <div className="flex gap-2">
          <select aria-label="Category" className="bg-teal-950 p-2" value={category} onChange={e => setPicked(Number(e.target.value))}>
            <option value={0}>Uncategorised</option>
            {v.categories.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
          {category > 0 && <button className="text-sm" onClick={() => { setRenameError(''); setRename({ id: category, name: v.categories.find(c => c.id === category)!.name }) }}>Rename</button>}
          {category > 0 && <button className="text-sm" onClick={() => call('RemoveCategory', category).then(refresh)}>Remove</button>}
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
        <input className="w-full border-b border-teal-600 bg-transparent p-2 text-center" placeholder="What are you working on? (optional)" value={task} onChange={e => setTask(e.target.value)} />
        <label>Session length <input type="number" min="1" className={field} value={length} onChange={e => setMinutes(Number(e.target.value))} /> minutes</label>
      </>}
      {!idle && !review && <p>{v.task || 'Focus session'}{v.status === 'paused' && ', paused'}</p>}
      {!review && <div className="flex size-52 shrink-0 items-center justify-center rounded-full border-4 border-teal-700 text-5xl tabular-nums">{clock(idle ? length * 60 : v.remaining)}</div>}
      {review ? <div className="flex flex-col gap-2">
        <p>Session over. When you heard the bell, where was your mind usually?</p>
        <button onClick={() => call('Review', 'focused')}>Mostly on the work</button>
        <button onClick={() => call('Review', 'mixed')}>About half and half</button>
        <button onClick={() => call('Review', 'distracted')}>Mostly drifted already</button>
        <button className="text-sm opacity-70" onClick={() => call('Review', 'skipped')}>Skip rating</button>
      </div> : idle ? <button className="bg-teal-200 text-teal-950" onClick={start}>Start session</button> : <>
        <p className="text-sm">When you hear the bell, come back to your work. No need to open this.</p>
        <button className="w-full bg-teal-200 text-teal-950" onClick={() => call('Drifted')}>My mind drifted</button>
        <div className="flex gap-2">
          <button onClick={() => call('TogglePause')}>{v.status === 'paused' ? 'Resume' : 'Pause'}</button>
          <button onClick={() => call('End')}>End session</button>
        </div>
      </>}
      <p className="text-sm opacity-70">Bell every {Math.round(v.interval)}s{!idle && `. ${v.bells} bells, ${v.drifts} drifts reported`}.</p>
      <p className="text-sm opacity-70">{v.shortcutError ? `Shortcut unavailable: ${v.shortcutError}` : 'Press Ctrl+Shift+Space anywhere when you notice you drifted.'}</p>
      {idle && (draft ? <div className="flex w-full flex-col gap-2 text-left text-sm">
        {num('Bell interval (seconds)', 'start')}{num('Shortest (seconds)', 'min')}{num('Longest (seconds)', 'max')}<label className="flex justify-between">Volume<input type="range" min="0" max="1" step="0.05" value={draft.volume} onChange={e => setDraft({ ...draft, volume: Number(e.target.value) })} onPointerUp={preview} onKeyUp={preview} /></label>
        <button onClick={preview}>Play bell</button>
        <label className="flex justify-between">Keep window on top<input type="checkbox" checked={draft.onTop} onChange={e => setDraft({ ...draft, onTop: e.target.checked })} /></label>
        {error && <p role="alert">{error}</p>}
        <button onClick={save}>Save settings</button>
      </div> : <button className="text-sm" onClick={() => { setError(''); setDraft(v.settings) }}>Settings</button>)}
      {idle && v.history && <ul className="w-full text-left text-sm opacity-80">
        {v.history.map((h, i) => <li key={i}>{h.task || 'Focus session'}: {Math.round(h.active / 60)} min, {h.drifts} drifts, ended at {Math.round(h.final)}s</li>)}
      </ul>}
      </>}
    </main>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
