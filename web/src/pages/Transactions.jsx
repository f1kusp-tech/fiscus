import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api/client'
import { Badge, Button, Card, Empty, Input, Modal, Select, Spinner } from '../components/ui'
import { formatDate, formatMoney, parseMoneyToMinor, todayISO } from '../utils/format'
import { transactionTypeLabels } from '../utils/labels'
import { buildTransactionRows, transferDestinations } from '../utils/transactions'
import { firstId, validateAmount, validateSelect } from '../utils/validate'

function emptyForm(accounts, categories, type = 'expense') {
  const expense = categories.filter((c) => c.type === 'expense')
  const income = categories.filter((c) => c.type === 'income')
  const filtered = type === 'income' ? income : expense
  return {
    account_id: firstId(accounts),
    category_id: firstId(filtered),
    type,
    amount: '',
    description: '',
    transaction_date: todayISO(),
  }
}

function emptyTransferForm(accounts) {
  const fromId = firstId(accounts)
  const destinations = transferDestinations(accounts, fromId)
  return {
    from_account_id: fromId,
    to_account_id: firstId(destinations),
    amount: '',
    description: '',
    transaction_date: todayISO(),
  }
}

export function Transactions() {
  const [transactions, setTransactions] = useState([])
  const [accounts, setAccounts] = useState([])
  const [categories, setCategories] = useState([])
  const [loading, setLoading] = useState(true)
  const [showModal, setShowModal] = useState(false)
  const [showTransferModal, setShowTransferModal] = useState(false)
  const [form, setForm] = useState(emptyForm([], []))
  const [transferForm, setTransferForm] = useState(emptyTransferForm([]))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [transferError, setTransferError] = useState('')
  const [loadError, setLoadError] = useState('')

  const load = () => {
    setLoading(true)
    setLoadError('')
    Promise.all([
      api.getTransactions({ limit: 50 }),
      api.getAccounts(),
      api.getCategories(),
    ])
      .then(([txns, acc, cats]) => {
        setTransactions(txns.items || [])
        setAccounts(acc.items || [])
        setCategories(cats.items || [])
      })
      .catch((err) => setLoadError(err.message || 'Не удалось загрузить операции'))
      .finally(() => setLoading(false))
  }

  useEffect(load, [])

  const activeAccounts = accounts.filter((a) => !a.is_archived)
  const expenseCategories = categories.filter((c) => c.type === 'expense')
  const incomeCategories = categories.filter((c) => c.type === 'income')
  const filteredCategories = form.type === 'income' ? incomeCategories : expenseCategories
  const displayRows = buildTransactionRows(transactions, activeAccounts)
  const transferTargets = transferDestinations(activeAccounts, transferForm.from_account_id)

  const openModal = () => {
    setForm(emptyForm(activeAccounts, categories))
    setError('')
    setShowModal(true)
  }

  const openTransferModal = () => {
    setTransferForm(emptyTransferForm(activeAccounts))
    setTransferError('')
    setShowTransferModal(true)
  }

  const handleTypeChange = (type) => {
    const filtered = type === 'income' ? incomeCategories : expenseCategories
    setForm((prev) => ({
      ...prev,
      type,
      category_id: filtered.some((c) => c.id === prev.category_id)
        ? prev.category_id
        : firstId(filtered),
    }))
  }

  const handleFromAccountChange = (fromAccountId) => {
    const destinations = transferDestinations(activeAccounts, fromAccountId)
    setTransferForm((prev) => ({
      ...prev,
      from_account_id: fromAccountId,
      to_account_id: destinations.some((a) => a.id === prev.to_account_id)
        ? prev.to_account_id
        : firstId(destinations),
    }))
  }

  const handleSubmit = async (e) => {
    e.preventDefault()
    setError('')

    const accountError = validateSelect(form.account_id, 'Выберите счёт')
    if (accountError) {
      setError(accountError)
      return
    }

    const categoryError = validateSelect(form.category_id, 'Выберите категорию')
    if (categoryError) {
      setError(categoryError)
      return
    }

    const amountError = validateAmount(form.amount)
    if (amountError) {
      setError(amountError)
      return
    }

    if (!form.transaction_date) {
      setError('Укажите дату операции')
      return
    }

    setSaving(true)
    try {
      await api.createTransaction({
        ...form,
        amount: parseMoneyToMinor(form.amount),
      })
      setShowModal(false)
      load()
    } catch (err) {
      setError(err.message)
    } finally {
      setSaving(false)
    }
  }

  const handleTransferSubmit = async (e) => {
    e.preventDefault()
    setTransferError('')

    const fromError = validateSelect(transferForm.from_account_id, 'Выберите счёт списания')
    if (fromError) {
      setTransferError(fromError)
      return
    }

    const toError = validateSelect(transferForm.to_account_id, 'Выберите счёт зачисления')
    if (toError) {
      setTransferError(toError)
      return
    }

    if (transferForm.from_account_id === transferForm.to_account_id) {
      setTransferError('Счета списания и зачисления должны отличаться')
      return
    }

    const amountError = validateAmount(transferForm.amount)
    if (amountError) {
      setTransferError(amountError)
      return
    }

    if (!transferForm.transaction_date) {
      setTransferError('Укажите дату перевода')
      return
    }

    setSaving(true)
    try {
      await api.createTransfer({
        from_account_id: transferForm.from_account_id,
        to_account_id: transferForm.to_account_id,
        amount: parseMoneyToMinor(transferForm.amount),
        description: transferForm.description || undefined,
        transaction_date: transferForm.transaction_date,
      })
      setShowTransferModal(false)
      load()
    } catch (err) {
      setTransferError(err.message)
    } finally {
      setSaving(false)
    }
  }

  const canSubmit = activeAccounts.length > 0 && filteredCategories.length > 0
  const canTransfer = activeAccounts.length >= 2 && transferTargets.length > 0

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
          <h1 className="page-title">Операции</h1>
          <p className="page-subtitle">Доходы, расходы и переводы между счетами</p>
        </div>
        <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          <Button variant="ghost" onClick={openTransferModal} disabled={activeAccounts.length < 2}>
            Перевод
          </Button>
          <Button onClick={openModal}>Добавить операцию</Button>
        </div>
      </header>

      <Card>
        {displayRows.length === 0 ? (
          <Empty title="Операций пока нет" description="Добавьте транзакцию или перевод между счетами" />
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Дата</th>
                <th>Описание</th>
                <th>Категория / Счета</th>
                <th>Тип</th>
                <th style={{ textAlign: 'right' }}>Сумма</th>
              </tr>
            </thead>
            <tbody>
              {displayRows.map((row) => {
                if (row.type === 'transfer') {
                  return (
                    <tr key={row.id}>
                      <td style={{ color: 'var(--text-muted)' }}>{formatDate(row.transaction_date)}</td>
                      <td>{row.description || transactionTypeLabels.transfer}</td>
                      <td style={{ color: 'var(--text-secondary)' }}>{row.accountsLabel}</td>
                      <td><Badge variant="transfer">{transactionTypeLabels.transfer}</Badge></td>
                      <td style={{ textAlign: 'right', color: 'var(--text-secondary)' }}>
                        {formatMoney(row.amount, row.currency)}
                      </td>
                    </tr>
                  )
                }

                const cat = categories.find((c) => c.id === row.category_id)
                return (
                  <tr key={row.id}>
                    <td style={{ color: 'var(--text-muted)' }}>{formatDate(row.transaction_date)}</td>
                    <td>{row.description || '—'}</td>
                    <td>{cat?.name || '—'}</td>
                    <td><Badge variant={row.type === 'income' ? 'income' : 'expense'}>{transactionTypeLabels[row.type] || row.type}</Badge></td>
                    <td style={{ textAlign: 'right' }} className={row.type === 'income' ? 'amount-income' : 'amount-expense'}>
                      {row.type === 'income' ? '+' : '-'}{formatMoney(row.amount, row.currency)}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        )}
      </Card>

      {showModal && (
        <Modal title="Новая операция" onClose={() => setShowModal(false)}>
          {error && <div className="auth-error">{error}</div>}
          {activeAccounts.length === 0 && (
            <p className="form-hint">
              Нет счетов. <Link to="/accounts">Создайте счёт</Link>, затем добавьте операцию.
            </p>
          )}
          {activeAccounts.length > 0 && filteredCategories.length === 0 && (
            <p className="form-hint">
              Нет категорий для типа «{transactionTypeLabels[form.type]}».{' '}
              <Link to="/categories">Откройте категории</Link> или выберите другой тип.
            </p>
          )}
          <form className="form-grid" onSubmit={handleSubmit} noValidate>
            <Select
              label="Счёт"
              value={form.account_id}
              onChange={(e) => setForm({ ...form, account_id: e.target.value })}
              disabled={activeAccounts.length === 0}
            >
              {activeAccounts.length === 0 ? (
                <option value="">Нет доступных счетов</option>
              ) : (
                activeAccounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)
              )}
            </Select>
            <Select label="Тип" value={form.type} onChange={(e) => handleTypeChange(e.target.value)}>
              <option value="expense">{transactionTypeLabels.expense}</option>
              <option value="income">{transactionTypeLabels.income}</option>
            </Select>
            <Select
              label="Категория"
              value={form.category_id}
              onChange={(e) => setForm({ ...form, category_id: e.target.value })}
              disabled={filteredCategories.length === 0}
            >
              {filteredCategories.length === 0 ? (
                <option value="">Нет категорий</option>
              ) : (
                filteredCategories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)
              )}
            </Select>
            <Input label="Сумма" type="number" step="0.01" min="0.01" value={form.amount} onChange={(e) => setForm({ ...form, amount: e.target.value })} placeholder="0,00" />
            <Input label="Описание" value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
            <Input label="Дата" type="date" value={form.transaction_date} onChange={(e) => setForm({ ...form, transaction_date: e.target.value })} />
            <div className="modal-actions">
              <Button variant="ghost" type="button" onClick={() => setShowModal(false)}>Отмена</Button>
              <Button type="submit" loading={saving} disabled={!canSubmit}>Сохранить</Button>
            </div>
          </form>
        </Modal>
      )}

      {showTransferModal && (
        <Modal title="Перевод между счетами" onClose={() => setShowTransferModal(false)}>
          {transferError && <div className="auth-error">{transferError}</div>}
          {activeAccounts.length < 2 && (
            <p className="form-hint">
              Нужно минимум два счета. <Link to="/accounts">Создайте ещё один счёт</Link>.
            </p>
          )}
          {activeAccounts.length >= 2 && transferTargets.length === 0 && (
            <p className="form-hint">
              Нет счетов в той же валюте для перевода. Переводы возможны только между счетами с одинаковой валютой.
            </p>
          )}
          <form className="form-grid" onSubmit={handleTransferSubmit} noValidate>
            <Select
              label="Со счёта"
              value={transferForm.from_account_id}
              onChange={(e) => handleFromAccountChange(e.target.value)}
              disabled={activeAccounts.length < 2}
            >
              {activeAccounts.map((a) => (
                <option key={a.id} value={a.id}>{a.name} ({a.currency})</option>
              ))}
            </Select>
            <Select
              label="На счёт"
              value={transferForm.to_account_id}
              onChange={(e) => setTransferForm({ ...transferForm, to_account_id: e.target.value })}
              disabled={!canTransfer}
            >
              {transferTargets.length === 0 ? (
                <option value="">Нет подходящих счетов</option>
              ) : (
                transferTargets.map((a) => (
                  <option key={a.id} value={a.id}>{a.name} ({a.currency})</option>
                ))
              )}
            </Select>
            <Input label="Сумма" type="number" step="0.01" min="0.01" value={transferForm.amount} onChange={(e) => setTransferForm({ ...transferForm, amount: e.target.value })} placeholder="0,00" />
            <Input label="Описание (необязательно)" value={transferForm.description} onChange={(e) => setTransferForm({ ...transferForm, description: e.target.value })} placeholder="Например: на накопления" />
            <Input label="Дата" type="date" value={transferForm.transaction_date} onChange={(e) => setTransferForm({ ...transferForm, transaction_date: e.target.value })} />
            <div className="modal-actions">
              <Button variant="ghost" type="button" onClick={() => setShowTransferModal(false)}>Отмена</Button>
              <Button type="submit" loading={saving} disabled={!canTransfer}>Перевести</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
