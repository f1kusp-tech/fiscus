import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api/client'
import { useAuth } from '../context/AuthContext'
import { DEFAULT_CURRENCY } from '../config'
import { Button, Card, Empty, Input, Modal, Select, Spinner } from '../components/ui'
import { formatDate, formatMoney, localDateISO, parseMoneyToMinor } from '../utils/format'
import { firstId, validateAmount, validateRequired, validateSelect } from '../utils/validate'

function GoalCard({ goal, accounts }) {
  const [current, setCurrent] = useState(null)
  const [loadError, setLoadError] = useState('')
  const account = accounts.find((a) => a.id === goal.account_id)

  useEffect(() => {
    let cancelled = false
    setLoadError('')
    api.getGoalCurrent(goal.id)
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
  }, [goal.id])

  if (loadError) {
    return (
      <div className="stat-card">
        <div style={{ fontWeight: 600, marginBottom: '0.35rem' }}>{goal.name}</div>
        <div style={{ fontSize: '0.85rem', color: 'var(--expense)' }}>{loadError}</div>
      </div>
    )
  }

  if (!current) {
    return <div className="stat-card skeleton" style={{ height: 130 }} />
  }

  const saved = current.goal.saved_amount
  const target = current.goal.target_amount
  const pct = current.percent
  const completed = current.goal.is_completed
  const fillClass = completed ? 'income' : pct >= goal.alert_threshold_percent ? 'warning' : ''

  return (
    <div className="stat-card">
      <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '0.35rem' }}>
        <span style={{ fontWeight: 600 }}>{goal.name}</span>
        <span style={{ fontSize: '0.8rem', color: 'var(--text-muted)' }}>{account?.name || 'Счёт'}</span>
      </div>
      <div style={{ fontSize: '0.85rem', color: 'var(--text-secondary)', marginBottom: '0.5rem' }}>
        {formatMoney(saved, goal.currency)} из {formatMoney(target, goal.currency)}
      </div>
      <div className="progress-bar">
        <div className={`progress-fill ${fillClass}`} style={{ width: `${pct}%` }} />
      </div>
      <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginTop: '0.4rem' }}>
        {completed
          ? 'Цель достигнута'
          : `Осталось ${formatMoney(current.remaining, goal.currency)}${goal.deadline ? ` · до ${formatDate(goal.deadline)}` : ''}`}
      </div>
    </div>
  )
}

function emptyGoalForm(accounts, defaultCurrency = DEFAULT_CURRENCY) {
  const first = accounts[0]
  return {
    account_id: firstId(accounts),
    name: '',
    target_amount: '',
    initial_saved_amount: '',
    currency: first?.currency || defaultCurrency,
    deadline: '',
  }
}

export function Goals() {
  const { user } = useAuth()
  const [goals, setGoals] = useState([])
  const [accounts, setAccounts] = useState([])
  const [loading, setLoading] = useState(true)
  const [showModal, setShowModal] = useState(false)
  const [form, setForm] = useState(emptyGoalForm([]))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loadError, setLoadError] = useState('')

  const load = () => {
    setLoading(true)
    setLoadError('')
    Promise.all([api.getGoals(), api.getAccounts()])
      .then(([g, a]) => {
        setGoals(g.items || [])
        setAccounts(a.items || [])
      })
      .catch((err) => setLoadError(err.message || 'Не удалось загрузить цели'))
      .finally(() => setLoading(false))
  }

  useEffect(load, [])

  const linkableAccounts = accounts.filter((a) => !a.is_archived)

  const openModal = () => {
    setForm(emptyGoalForm(linkableAccounts, user?.default_currency))
    setError('')
    setShowModal(true)
  }

  const handleSubmit = async (e) => {
    e.preventDefault()
    setError('')

    const nameError = validateRequired(form.name, 'Укажите название цели')
    if (nameError) {
      setError(nameError)
      return
    }

    const accountError = validateSelect(form.account_id, 'Выберите счёт')
    if (accountError) {
      setError(accountError)
      return
    }

    const amountError = validateAmount(form.target_amount)
    if (amountError) {
      setError(amountError)
      return
    }

    let initialSaved = 0
    if (form.initial_saved_amount !== '') {
      const initialError = validateAmount(form.initial_saved_amount)
      if (initialError) {
        setError(initialError)
        return
      }
      initialSaved = parseMoneyToMinor(form.initial_saved_amount)
    }

    const target = parseMoneyToMinor(form.target_amount)
    if (initialSaved > target) {
      setError('Уже накопленная сумма не может превышать цель')
      return
    }

    setSaving(true)
    try {
      await api.createGoal({
        account_id: form.account_id,
        name: form.name,
        target_amount: target,
        initial_saved_amount: initialSaved,
        currency: form.currency,
        start_date: localDateISO(),
        deadline: form.deadline || undefined,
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
          <h1 className="page-title">Цели</h1>
          <p className="page-subtitle">Накопления и финансовые цели</p>
        </div>
        <Button onClick={openModal}>Новая цель</Button>
      </header>

      {goals.length === 0 ? (
        <Card>
          <Empty
            title="Нет целей"
            description="Создайте цель накопления и привяжите её к счёту — прогресс обновится при доходах и переводах"
          />
        </Card>
      ) : (
        <div className="stats-grid" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))' }}>
          {goals.filter((g) => g.is_active).map((g) => (
            <GoalCard key={g.id} goal={g} accounts={accounts} />
          ))}
        </div>
      )}

      {showModal && (
        <Modal title="Новая цель" onClose={() => setShowModal(false)}>
          {error && <div className="auth-error">{error}</div>}
          {linkableAccounts.length === 0 && (
            <p className="form-hint">
              Нет счетов. <Link to="/accounts">Создайте счёт</Link> перед добавлением цели.
            </p>
          )}
          <form className="form-grid" onSubmit={handleSubmit} noValidate>
            <Input label="Название" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="Отпуск, подушка безопасности…" />
            <Select
              label="Счёт"
              value={form.account_id}
              onChange={(e) => {
                const account = linkableAccounts.find((a) => a.id === e.target.value)
                setForm({
                  ...form,
                  account_id: e.target.value,
                  currency: account?.currency || user?.default_currency || DEFAULT_CURRENCY,
                })
              }}
              disabled={linkableAccounts.length === 0}
            >
              {linkableAccounts.length === 0 ? (
                <option value="">Нет счетов</option>
              ) : (
                linkableAccounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)
              )}
            </Select>
            <Input label="Целевая сумма" type="number" step="0.01" min="0.01" value={form.target_amount} onChange={(e) => setForm({ ...form, target_amount: e.target.value })} placeholder="0,00" />
            <Input label="Уже накоплено (необязательно)" type="number" step="0.01" min="0" value={form.initial_saved_amount} onChange={(e) => setForm({ ...form, initial_saved_amount: e.target.value })} placeholder="0,00" />
            <Input label="Срок (необязательно)" type="date" value={form.deadline} onChange={(e) => setForm({ ...form, deadline: e.target.value })} />
            <div className="modal-actions">
              <Button variant="ghost" type="button" onClick={() => setShowModal(false)}>Отмена</Button>
              <Button type="submit" loading={saving} disabled={linkableAccounts.length === 0}>Создать</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
