export type SchedulePreset = 'hourly' | 'daily' | 'weekdays' | 'weekly' | 'monthly' | 'custom'

export const PRESETS: ReadonlyArray<readonly [SchedulePreset, string]> = [
  ['hourly', 'Every hour'],
  ['daily', 'Every day'],
  ['weekdays', 'Weekdays'],
  ['weekly', 'Every Monday'],
  ['monthly', 'On the 1st of each month'],
  ['custom', 'Custom (cron)'],
]

/** The cron expression for a preset at a local time ("HH:MM"). */
export function presetCron(preset: Exclude<SchedulePreset, 'custom'>, time: string): string {
  const [h, m] = time.split(':').map((n) => Number.parseInt(n, 10))
  const hour = Number.isFinite(h) ? h : 6
  const minute = Number.isFinite(m) ? m : 0
  switch (preset) {
    case 'hourly': return `${minute} * * * *`
    case 'daily': return `${minute} ${hour} * * *`
    case 'weekdays': return `${minute} ${hour} * * 1-5`
    case 'weekly': return `${minute} ${hour} * * 1`
    case 'monthly': return `${minute} ${hour} 1 * *`
  }
}

/** Recognise a cron expression written by presetCron. */
export function parsePreset(cron: string): { preset: SchedulePreset; time: string } {
  const pad = (n: string) => n.padStart(2, '0')
  const f = cron.trim().split(/\s+/)
  const simple = (v: string) => /^\d{1,2}$/.test(v)
  if (f.length === 5 && simple(f[0])) {
    if (f[1] === '*' && f[2] === '*' && f[3] === '*' && f[4] === '*') return { preset: 'hourly', time: `06:${pad(f[0])}` }
    if (simple(f[1]) && f[3] === '*') {
      const time = `${pad(f[1])}:${pad(f[0])}`
      if (f[2] === '*' && f[4] === '*') return { preset: 'daily', time }
      if (f[2] === '*' && f[4] === '1-5') return { preset: 'weekdays', time }
      if (f[2] === '*' && f[4] === '1') return { preset: 'weekly', time }
      if (f[2] === '1' && f[4] === '*') return { preset: 'monthly', time }
    }
  }
  return { preset: 'custom', time: '06:00' }
}
