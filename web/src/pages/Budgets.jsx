import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api/client'
import { useAuth } from '../context/AuthContext'
import { DEFAULT_CURRENCY } from '../config'
import { Button, Card, Empty, Input, Modal, Select, Spinner } from '../components/ui'
import { formatMoney, localDateISO, parseMoneyToMinor } from '../utils/format'
import { periodTypeLabels } from '../utils/labels'
import { firstId, validateAmount, validateRequired, validateSelect } from '../utils/validate'

function BudgetCard({ budget, categories }) {
  const [current, setCurrent] = useState(null)
  const [loadError, setLoadError] = useState('')
  const cat = categories.find((c) => c.id === budget.category_id)

  useEffect(() => {
    let cancelled = false
    setLoadError('')
    api.getBudgetCurrent(budget.id)
      .then((data) => {
        if (!cancelled) setCurrent(data)
      })
      .catch((err) => {
        if (!cancelled) {
          setCurrent(null)
          setLoadError(err.message || 'Ошибка загрузки')
        }
      })
    return () => { cancelled = true }
  }, [budget.id])

  if (loadError) {
    return (
      <div className="stat-card">
        <div style={{ fontWeight: 600, marginBottom: '0.35rem' }}>{budget.name}</div>
        <div style={{ fontSize: '0.85rem', color: 'var(--expense)' }}>{loadError}</div>
      </div>
    )
  }

  if (!current) {
    return <div className="stat-card skeleton" style={{ height: 120 }} />
  }

  const spent = current.period.spent_amount
  const limit = current.period.limit_amount
  const pct = limit > 0 ? Math.min((spent / limit) * 100, 100) : 0
  const fillClass = pct >= 100 ? 'danger' : pct >= budget.alert_threshold_percent ? 'warning' : ''

  return (
    <div className="stat-card">
      <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '0.35rem' }}>
        <span style={{ fontWeight: 600 }}>{budget.name}</span>
        <span style={{ fontSize: '0.8rem', color: 'var(--text-muted)' }}>{cat?.name}</span>
      </div>
      <div style={{ fontSize: '0.85rem', color: 'var(--text-secondary)', marginBottom: '0.5rem' }}>
        {formatMoney(spent, budget.currency)} из {formatMoney(limit, budget.currency)}
      </div>
      <div className="progress-bar">
        <div className={`progress-fill ${fillClass}`} style={{ width: `${pct}%` }} />
      </div>
      <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginTop: '0.4rem' }}>
        Осталось {formatMoney(current.remaining, budget.currency)}
      </div>
    </div>
  )
}

function emptyBudgetForm(expenseCategories, currency = DEFAULT_CURRENCY) {
  return {
    category_id: firstId(expenseCategories),
    name: '',
    amount_limit: '',
    currency,
    period_type: 'monthly',
  }
}

export function Budgets() {
  const { user } = useAuth()
  const [budgets, setBudgets] = useState([])
  const [categories, setCategories] = useState([])
  const [loading, setLoading] = useState(true)
  const [showModal, setShowModal] = useState(false)
  const [form, setForm] = useState(emptyBudgetForm([]))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loadError, setLoadError] = useState('')

  const load = () => {
    setLoading(true)
    setLoadError('')
    Promise.all([api.getBudgets(), api.getCategories()])
      .then(([b, c]) => {
        const categoryItems = c.items || []
        setBudgets(b.items || [])
        setCategories(categoryItems)
      })
      .catch((err) => setLoadError(err.message || 'Не удалось загрузить бюджеты'))
      .finally(() => setLoading(false))
  }

  useEffect(load, [])

  const expenseCategories = categories.filter((c) => c.type === 'expense')

  const openModal = () => {
    setForm(emptyBudgetForm(expenseCategories, user?.default_currency))
    setError('')
    setShowModal(true)
  }

  const handleSubmit = async (e) => {
    e.preventDefault()
    setError('')

    const nameError = validateRequired(form.name, 'Укажите название бюджета')
    if (nameError) {
      setError(nameError)
      return
    }

    const categoryError = validateSelect(form.category_id, 'Выберите категорию расходов')
    if (categoryError) {
      setError(categoryError)
      return
    }

    const amountError = validateAmount(form.amount_limit)
    if (amountError) {
      setError(amountError)
      return
    }

    setSaving(true)
    try {
      await api.createBudget({
        ...form,
        amount_limit: parseMoneyToMinor(form.amount_limit),
        start_date: localDateISO(),
      })
      setShowModal(false)
      load()
    } catch (err) {
      setError(err.message)
    } finally {
      setSaving(false)
    }
  }

  if (loading) return <Spinner />

  if (loadError) {
    return (
      <div className="fade-in">
        <Card><Empty title="Ошибка загрузки" description={loadError} /></Card>
      </div>
    )
  }

  return (
    <div className="fade-in">
      <header className="page-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
        <div>
          <h1 className="page-title">Бюджеты</h1>
          <p className="page-subtitle">Лимиты и контроль расходов</p>
        </div>
        <Button onClick={openModal}>Новый бюджет</Button>
      </header>

      {budgets.length === 0 ? (
        <Card><Empty title="Нет бюджетов" description="Создайте бюджет для отслеживания расходов по категориям" /></Card>
      ) : (
        <div className="stats-grid" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))' }}>
          {budgets.map((b) => (
            <BudgetCard key={b.id} budget={b} categories={categories} />
          ))}
        </div>
      )}

      {showModal && (
        <Modal title="Новый бюджет" onClose={() => setShowModal(false)}>
          {error && <div className="auth-error">{error}</div>}
          {expenseCategories.length === 0 && (
            <p className="form-hint">
              Нет категорий расходов. <Link to="/categories">Добавьте категории</Link> перед созданием бюджета.
            </p>
          )}
          <form className="form-grid" onSubmit={handleSubmit} noValidate>
            <Input label="Название" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            <Select
              label="Категория"
              value={form.category_id}
              onChange={(e) => setForm({ ...form, category_id: e.target.value })}
              disabled={expenseCategories.length === 0}
            >
              {expenseCategories.length === 0 ? (
                <option value="">Нет категорий расходов</option>
              ) : (
                expenseCategories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)
              )}
            </Select>
            <Input label="Лимит на месяц" type="number" step="0.01" min="0.01" value={form.amount_limit} onChange={(e) => setForm({ ...form, amount_limit: e.target.value })} placeholder="0,00" />
            <Select label="Период" value={form.period_type} onChange={(e) => setForm({ ...form, period_type: e.target.value })}>
              <option value="weekly">{periodTypeLabels.weekly}</option>
              <option value="monthly">{periodTypeLabels.monthly}</option>
              <option value="yearly">{periodTypeLabels.yearly}</option>
            </Select>
            <div className="modal-actions">
              <Button variant="ghost" type="button" onClick={() => setShowModal(false)}>Отмена</Button>
              <Button type="submit" loading={saving} disabled={expenseCategories.length === 0}>Создать</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
