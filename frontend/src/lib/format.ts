export function formatNumber(n: number): string {
  const sign = n < 0 ? '-' : ''
  const digits = Math.trunc(Math.abs(n)).toString()
  return sign + digits.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
}

/** 1234567 -> "Rp 1.234.567" */
export function formatRupiah(n: number): string {
  return `Rp ${formatNumber(n)}`
}

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const shortDate = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
const dateTime = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
})

/** "just now", "5m ago", "2h ago", "3d ago", then an absolute date after 30 days. */
export function timeAgo(iso: string | null, now: number = Date.now()): string {
  if (!iso) return 'Never'
  const then = Date.parse(iso)
  if (Number.isNaN(then)) return 'Unknown'
  const diff = now - then
  if (diff < MINUTE) return 'just now'
  if (diff < HOUR) return `${Math.floor(diff / MINUTE)}m ago`
  if (diff < DAY) return `${Math.floor(diff / HOUR)}h ago`
  if (diff < 30 * DAY) return `${Math.floor(diff / DAY)}d ago`
  return shortDate.format(then)
}

export function formatDateTime(iso: string): string {
  return dateTime.format(Date.parse(iso))
}

/** Today's date as YYYY-MM-DD in Asia/Jakarta, matching the sales report. */
export function jakartaToday(now: Date = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(now)
}
