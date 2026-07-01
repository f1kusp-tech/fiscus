import { DEFAULT_CURRENCY } from '../config'

const API_BASE = import.meta.env.VITE_API_URL || '/api/v1'

let refreshPromise = null
let authFailureHandler = null

export function setAuthFailureHandler(handler) {
  authFailureHandler = handler
}

function notifyAuthFailure() {
  clearTokens()
  authFailureHandler?.()
}

function getToken() {
  return localStorage.getItem('access_token')
}

function setTokens({ access_token, refresh_token }) {
  localStorage.setItem('access_token', access_token)
  localStorage.setItem('refresh_token', refresh_token)
}

function clearTokens() {
  localStorage.removeItem('access_token')
  localStorage.removeItem('refresh_token')
}

async function refreshAccessToken() {
  if (refreshPromise) {
    return refreshPromise
  }

  refreshPromise = (async () => {
    const refresh = localStorage.getItem('refresh_token')
    if (!refresh) return false

    const res = await fetch(`${API_BASE}/auth/refresh`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refresh }),
    })

    if (!res.ok) {
      notifyAuthFailure()
      return false
    }

    const data = await res.json()
    setTokens(data)
    return true
  })()

  try {
    return await refreshPromise
  } finally {
    refreshPromise = null
  }
}

async function request(path, options = {}) {
  const headers = {
    'Content-Type': 'application/json',
    ...options.headers,
  }

  const token = getToken()
  if (token) {
    headers.Authorization = `Bearer ${token}`
  }

  let res = await fetch(`${API_BASE}${path}`, { ...options, headers })

  if (res.status === 401 && token) {
    const refreshed = await refreshAccessToken()
    if (refreshed) {
      headers.Authorization = `Bearer ${getToken()}`
      res = await fetch(`${API_BASE}${path}`, { ...options, headers })
    } else if (!getToken()) {
      throw new Error('Сессия истекла. Войдите снова.')
    }
  }

  if (res.status === 204) return null

  const data = await res.json().catch(() => ({}))

  if (!res.ok) {
    const message = data?.error?.message || 'Ошибка запроса'
    throw new Error(message)
  }

  return data
}

export const api = {
  register: (email, password) =>
    request('/auth/register', { method: 'POST', body: JSON.stringify({ email, password }) }),

  login: (email, password) =>
    request('/auth/login', { method: 'POST', body: JSON.stringify({ email, password }) }),

  logout: () => {
    const refresh_token = localStorage.getItem('refresh_token')
    return request('/auth/logout', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: refresh_token || '' }),
    })
  },

  getMe: () => request('/me'),

  getDashboard: (currency = DEFAULT_CURRENCY) =>
    request(`/analytics/dashboard?currency=${currency}`),

  getCashflow: (params = {}) => {
    const q = new URLSearchParams(params).toString()
    return request(`/analytics/cashflow?${q}`)
  },

  getCategorySpending: (params = {}) => {
    const q = new URLSearchParams(params).toString()
    return request(`/analytics/categories?${q}`)
  },

  getAccounts: () => request('/accounts'),

  createAccount: (body) =>
    request('/accounts', { method: 'POST', body: JSON.stringify(body) }),

  getCategories: () => request('/categories'),

  createCategory: (body) =>
    request('/categories', { method: 'POST', body: JSON.stringify(body) }),

  updateCategory: (id, body) =>
    request(`/categories/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),

  deleteCategory: (id) =>
    request(`/categories/${id}`, { method: 'DELETE' }),

  getTransactions: (params = {}) => {
    const q = new URLSearchParams(params).toString()
    return request(`/transactions?${q}`)
  },

  createTransaction: (body) =>
    request('/transactions', { method: 'POST', body: JSON.stringify(body) }),

  createTransfer: (body) =>
    request('/transfers', { method: 'POST', body: JSON.stringify(body) }),

  getBudgets: () => request('/budgets'),

  createBudget: (body) =>
    request('/budgets', { method: 'POST', body: JSON.stringify(body) }),

  getBudgetCurrent: (id) => request(`/budgets/${id}/current`),

  getGoals: () => request('/goals'),

  createGoal: (body) =>
    request('/goals', { method: 'POST', body: JSON.stringify(body) }),

  getGoalCurrent: (id) => request(`/goals/${id}/current`),

  getNotifications: (page = 1) =>
    request(`/notifications?page=${page}&limit=20`),

  markNotificationRead: (id) =>
    request(`/notifications/${id}/read`, { method: 'PATCH', body: '{}' }),
}

export { setTokens, clearTokens, getToken }
