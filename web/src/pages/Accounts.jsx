import { useEffect, useState } from 'react'
import { api } from '../api/client'
import { DEFAULT_CURRENCY } from '../config'
import { Button, Card, Empty, Input, Modal, Select, Spinner } from '../components/ui'
import { formatMoney, parseMoneyToMinor } from '../utils/format'
import { accountTypeLabels } from '../utils/labels'

function parseBalance(value) {
  if (!value || !String(value).trim()) {
    return 0
  }
  const minor = parseMoneyToMinor(value)
  return Number.isNaN(minor) ? null : minor
}

const emptyForm = () => ({ name: '', type: 'checking', currency: DEFAULT_CURRENCY, initial_balance: '' })

export function Accounts() {
  const [accounts, setAccounts] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [showModal, setShowModal] = useState(false)
  const [form, setForm] = useState(emptyForm())
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')

  const load = () => {
    setLoading(true)
    setError('')
    api.getAccounts()
      .then((res) => setAccounts(res.items || []))
      .catch((err) => setError(err.message || 'Не удалось загрузить счета'))
      .finally(() => setLoading(false))
  }

  useEffect(load, [])

  const handleSubmit = async (e) => {
    e.preventDefault()
    setFormError('')

    if (!form.name.trim()) {
      setFormError('Укажите название счёта')
      return
    }

    if (!form.currency.trim() || form.currency.trim().length !== 3) {
      setFormError('Валюта должна быть трёхбуквенным кодом (например, RUB)')
      return
    }

    const initialBalance = parseBalance(form.initial_balance)
    if (initialBalance === null) {
      setFormError('Укажите корректный начальный баланс')
      return
    }

    setSaving(true)
    try {
      await api.createAccount({
        ...form,
        initial_balance: initialBalance,
      })
      setShowModal(false)
      setForm(emptyForm())
      load()
    } catch (err) {
      setFormError(err.message)
    } finally {
      setSaving(false)
    }
  }

  if (loading) return <Spinner />

  return (
    <div className="fade-in">
      <header className="page-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
        <div>
          <h1 className="page-title">Счета</h1>
          <p className="page-subtitle">Управление счетами и балансами</p>
        </div>
        <Button onClick={() => { setFormError(''); setShowModal(true) }}>Добавить счёт</Button>
      </header>

      {error && <div className="auth-error" style={{ marginBottom: '1rem' }}>{error}</div>}

      <div className="stats-grid" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(260px, 1fr))' }}>
        {accounts.length === 0 ? (
          <Card><Empty title="Нет счетов" description="Создайте первый счёт" /></Card>
        ) : (
          accounts.map((acc) => (
            <div key={acc.id} className="stat-card">
              <div className="stat-label">{accountTypeLabels[acc.type] || acc.type}</div>
              <div style={{ fontWeight: 600, marginBottom: '0.5rem' }}>{acc.name}</div>
              <div className="stat-value" style={{ fontSize: '1.25rem' }}>
                {formatMoney(acc.current_balance, acc.currency)}
              </div>
            </div>
          ))
        )}
      </div>

      {showModal && (
        <Modal title="Новый счёт" onClose={() => setShowModal(false)}>
          {formError && <div className="auth-error">{formError}</div>}
          <form className="form-grid" onSubmit={handleSubmit} noValidate>
            <Input label="Название" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            <Select label="Тип" value={form.type} onChange={(e) => setForm({ ...form, type: e.target.value })}>
              <option value="checking">{accountTypeLabels.checking}</option>
              <option value="savings">{accountTypeLabels.savings}</option>
              <option value="credit">{accountTypeLabels.credit}</option>
              <option value="cash">{accountTypeLabels.cash}</option>
              <option value="investment">{accountTypeLabels.investment}</option>
            </Select>
            <Input label="Валюта" value={form.currency} onChange={(e) => setForm({ ...form, currency: e.target.value.toUpperCase() })} maxLength={3} />
            <Input label="Начальный баланс" type="number" step="0.01" value={form.initial_balance} onChange={(e) => setForm({ ...form, initial_balance: e.target.value })} placeholder="0,00" />
            <div className="modal-actions">
              <Button variant="ghost" type="button" onClick={() => setShowModal(false)}>Отмена</Button>
              <Button type="submit" loading={saving}>Создать</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
