import { useEffect, useState } from 'react'
import { api } from '../api/client'
import { Badge, Card, Empty, Spinner } from '../components/ui'
import { formatDateTime } from '../utils/format'
import { notificationTypeLabels } from '../utils/labels'

export function Notifications() {
  const [items, setItems] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = () => {
    setLoading(true)
    setError('')
    api.getNotifications()
      .then((res) => setItems(res.items || []))
      .catch((err) => setError(err.message || 'Не удалось загрузить уведомления'))
      .finally(() => setLoading(false))
  }

  useEffect(load, [])

  const markRead = async (id) => {
    try {
      await api.markNotificationRead(id)
      setItems((prev) => prev.map((n) => (n.id === id ? { ...n, is_read: true } : n)))
    } catch (err) {
      setError(err.message || 'Не удалось отметить уведомление')
    }
  }

  const typeBadge = (type) => {
    if (type === 'budget_exceeded') return 'expense'
    if (type === 'budget_threshold' || type === 'goal_milestone') return 'warning'
    if (type === 'goal_completed') return 'income'
    return 'default'
  }

  if (loading) return <Spinner />

  return (
    <div className="fade-in">
      <header className="page-header">
        <h1 className="page-title">Уведомления</h1>
        <p className="page-subtitle">Оповещения и события</p>
      </header>

      {error && <div className="auth-error" style={{ marginBottom: '1rem' }}>{error}</div>}

      <Card>
        {items.length === 0 ? (
          <Empty title="Всё прочитано" description="Уведомлений пока нет" />
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem' }}>
            {items.map((n) => (
              <div
                key={n.id}
                onClick={() => !n.is_read && markRead(n.id)}
                style={{
                  padding: '1rem',
                  borderRadius: 'var(--radius)',
                  background: n.is_read ? 'transparent' : 'var(--accent-muted)',
                  border: `1px solid ${n.is_read ? 'var(--border-subtle)' : 'transparent'}`,
                  cursor: n.is_read ? 'default' : 'pointer',
                  transition: 'background var(--transition)',
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.25rem' }}>
                  <span style={{ fontWeight: 600, fontSize: '0.9rem' }}>{n.title}</span>
                  <Badge variant={typeBadge(n.type)}>{notificationTypeLabels[n.type] || n.type}</Badge>
                </div>
                <p style={{ fontSize: '0.85rem', color: 'var(--text-secondary)' }}>{n.body}</p>
                <span style={{ fontSize: '0.72rem', color: 'var(--text-muted)', marginTop: '0.35rem', display: 'block' }}>
                  {formatDateTime(n.created_at)}
                </span>
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  )
}
