import { describe, expect, it } from 'vitest'
import { formatNumber, formatRupiah, jakartaToday, timeAgo } from './format'

describe('formatRupiah', () => {
  it.each([
    [0, 'Rp 0'],
    [999, 'Rp 999'],
    [1000, 'Rp 1.000'],
    [1234567, 'Rp 1.234.567'],
    [100000000, 'Rp 100.000.000'],
  ])('formats %d as %s', (input, expected) => {
    expect(formatRupiah(input)).toBe(expected)
  })

  it('keeps the sign on negative numbers', () => {
    expect(formatNumber(-1500)).toBe('-1.500')
  })
})

describe('timeAgo', () => {
  const now = Date.parse('2026-12-01T12:00:00Z')

  it('returns Never for null', () => {
    expect(timeAgo(null, now)).toBe('Never')
  })

  it.each([
    ['2026-12-01T11:59:30Z', 'just now'],
    ['2026-12-01T11:55:00Z', '5m ago'],
    ['2026-12-01T10:00:00Z', '2h ago'],
    ['2026-11-28T12:00:00Z', '3d ago'],
  ])('%s -> %s', (iso, expected) => {
    expect(timeAgo(iso, now)).toBe(expected)
  })

  it('falls back to an absolute date after 30 days', () => {
    expect(timeAgo('2026-09-15T08:00:00Z', now)).toBe('15 Sept 2026')
  })
})

describe('jakartaToday', () => {
  it('uses the GMT+7 calendar day', () => {
    expect(jakartaToday(new Date('2026-12-01T18:30:00Z'))).toBe('2026-12-02')
    expect(jakartaToday(new Date('2026-12-01T16:59:00Z'))).toBe('2026-12-01')
  })
})
