import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'
import { DEFAULT_CURRENCY } from '../config'
import { Button } from './ui'
import './layout.css'

const nav = [
  { to: '/', label: 'Обзор', icon: '◈' },
  { to: '/transactions', label: 'Операции', icon: '⇄' },
  { to: '/accounts', label: 'Счета', icon: '▣' },
  { to: '/budgets', label: 'Бюджеты', icon: '◎' },
  { to: '/goals', label: 'Цели', icon: '◇' },
  { to: '/categories', label: 'Категории', icon: '◆' },
  { to: '/notifications', label: 'Уведомления', icon: '◉' },
]

export function Layout() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()

  const handleLogout = async () => {
    await logout()
    navigate('/login')
  }

  return (
    <div className="layout">
      <aside className="sidebar">
        <div className="sidebar-brand">
          <span className="brand-icon">₣</span>
          <span className="brand-name">Fiscus</span>
        </div>
        <nav className="sidebar-nav">
          {nav.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === '/'}
              className={({ isActive }) => `nav-link ${isActive ? 'active' : ''}`}
            >
              <span className="nav-icon">{item.icon}</span>
              {item.label}
            </NavLink>
          ))}
        </nav>
        <div className="sidebar-footer">
          <div className="user-chip">
            <div className="user-avatar">{(user?.display_name || user?.email || 'П')[0].toUpperCase()}</div>
            <div className="user-info">
              <span className="user-name">{user?.display_name || 'Пользователь'}</span>
              <span className="user-currency">{user?.default_currency || DEFAULT_CURRENCY}</span>
            </div>
          </div>
          <Button variant="ghost" size="sm" onClick={handleLogout}>Выйти</Button>
        </div>
      </aside>
      <main className="main">
        <Outlet />
      </main>
    </div>
  )
}
