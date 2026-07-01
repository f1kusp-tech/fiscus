import { DEFAULT_CURRENCY, LOCALE } from '../config'

function pad2(n) {
  return String(n).padStart(2, '0')
}

/** Local calendar date as YYYY-MM-DD (avoids UTC skew from toISOString). */
export function localDateISO(date = new Date()) {
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`
}

export function formatMoney(minor, currency = DEFAULT_CURRENCY) {
  if (minor == null || Number.isNaN(minor)) {
    return '—'
  }
  const value = minor / 100
  return new Intl.NumberFormat(LOCALE, {
    style: 'currency',
    currency,
    minimumFractionDigits: 2,
  }).format(value)
}

/** Parse user-entered decimal amount to minor units without float rounding errors. */
export function parseMoneyToMinor(value) {
  const normalized = String(value).trim().replace(',', '.')
  if (!normalized) return 0
  const negative = normalized.startsWith('-')
  const unsigned = negative ? normalized.slice(1) : normalized
  const [wholePart = '0', fracPart = ''] = unsigned.split('.')
  const whole = parseInt(wholePart, 10)
  const frac = parseInt(fracPart.padEnd(2, '0').slice(0, 2), 10)
  if (Number.isNaN(whole) || Number.isNaN(frac)) {
    return NaN
  }
  const minor = whole * 100 + frac
  return negative ? -minor : minor
}

export function formatDate(dateStr) {
  return new Date(dateStr + 'T00:00:00').toLocaleDateString(LOCALE, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  })
}

export function formatDateTime(iso) {
  return new Date(iso).toLocaleString(LOCALE)
}

export function todayISO() {
  return localDateISO()
}

export function monthStartISO() {
  const d = new Date()
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-01`
}
