export function firstId(items) {
  return items?.[0]?.id || ''
}

export function validateAmount(value) {
  const amount = parseFloat(String(value).replace(',', '.'))
  if (!value || Number.isNaN(amount) || amount <= 0) {
    return 'Укажите сумму больше нуля'
  }
  return null
}

export function validateRequired(value, message) {
  if (!value || (typeof value === 'string' && !value.trim())) {
    return message
  }
  return null
}

export function validateSelect(value, message) {
  if (!value) {
    return message
  }
  return null
}
