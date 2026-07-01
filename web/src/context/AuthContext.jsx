import { createContext, useContext, useEffect, useState } from 'react'
import { api, clearTokens, getToken, setAuthFailureHandler, setTokens } from '../api/client'

const AuthContext = createContext(null)

async function fetchProfileWithRetry(attempts = 5, delayMs = 400) {
  let lastError
  for (let i = 0; i < attempts; i++) {
    try {
      return await api.getMe()
    } catch (err) {
      lastError = err
      const retryable = err.message?.toLowerCase().includes('not found')
      if (!retryable || i === attempts - 1) {
        throw err
      }
      await new Promise((resolve) => setTimeout(resolve, delayMs))
    }
  }
  throw lastError
}

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    setAuthFailureHandler(() => setUser(null))
    return () => setAuthFailureHandler(null)
  }, [])

  useEffect(() => {
    if (!getToken()) {
      setLoading(false)
      return
    }
    api.getMe()
      .then(setUser)
      .catch(() => {
        clearTokens()
        setUser(null)
      })
      .finally(() => setLoading(false))
  }, [])

  const login = async (email, password) => {
    const tokens = await api.login(email, password)
    setTokens(tokens)
    const profile = await api.getMe()
    setUser(profile)
    return profile
  }

  const register = async (email, password) => {
    const tokens = await api.register(email, password)
    setTokens(tokens)
    const profile = await fetchProfileWithRetry()
    setUser(profile)
    return profile
  }

  const logout = async () => {
    try {
      await api.logout()
    } catch {
      /* ignore */
    }
    clearTokens()
    setUser(null)
  }

  return (
    <AuthContext.Provider value={{ user, loading, login, register, logout, isAuthenticated: !!user }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
