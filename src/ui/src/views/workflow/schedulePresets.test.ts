import { describe, expect, it } from 'vitest'
import { parsePreset, presetCron } from './schedulePresets'

describe('schedule presets', () => {
  it('builds cron expressions', () => {
    expect(presetCron('daily', '06:30')).toBe('30 6 * * *')
    expect(presetCron('weekdays', '18:05')).toBe('5 18 * * 1-5')
    expect(presetCron('hourly', '09:15')).toBe('15 * * * *')
  })
  it('round-trips presets and falls back to custom', () => {
    for (const preset of ['daily', 'weekdays', 'weekly', 'monthly'] as const) {
      expect(parsePreset(presetCron(preset, '07:45'))).toEqual({ preset, time: '07:45' })
    }
    expect(parsePreset('*/10 * * * *').preset).toBe('custom')
  })
})
