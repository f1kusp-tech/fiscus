import { useEffect, useState } from 'react'
import { api } from '../api/client'
import { useAuth } from '../context/AuthContext'
import { DEFAULT_CURRENCY, LOCALE } from '../config'
import { Card, Empty, Spinner } from '../components/ui'
import { formatDate, formatMoney, monthStartISO, todayISO } from '../utils/format'
import { transactionTypeLabels } from '../utils/labels'
import { buildTransactionRows } from '../utils/transactions'

export function Dashboard() {
  const { user } = useAuth()
  const [dashboard, setDashboard] = useState(null)
  const [transactions, setTransactions] = useState([])
  const [cashflow, setCashflow] = useState([])
  const [categorySpending, setCategorySpending] = useState([])
  const [categories, setCategories] = useState([])
  const [accounts, setAccounts] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const currency = user?.default_currency || DEFAULT_CURRENCY

  useEffect(() => {
    const from = monthStartISO()
    const to = todayISO()
    let cancelled = false
    setLoading(true)
    setError('')
    Promise.all([
      api.getDashboard(currency),
      api.getTransactions({ limit: 8, page: 1 }),
      api.getCashflow({ from, to, granularity: 'day', currency }),
      api.getCategorySpending({ from, to, currency }),
      api.getCategories(),
      api.getAccounts(),
    ])
      .then(([dash, txns, flow, spending, cats, acc]) => {
        if (cancelled) return
        setDashboard(dash)
        setTransactions(txns.items || [])
        setCashflow(flow.items || [])
        setCategorySpending(spending.items || [])
        setCategories(cats.items || [])
        setAccounts(acc.items || [])
      })
      .catch((err) => {
        if (!cancelled) setError(err.message || 'Не удалось загрузить обзор')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => { cancelled = true }
  }, [currency])

  if (loading) return <Spinner />

  if (error) {
    return (
      <div className="fade-in">
        <Card>
          <Empty title="Ошибка загрузки" description={error} />
        </Card>
      </div>
    )
  }

  if (!dashboard) {
    return (
      <div className="fade-in">
        <Card>
          <Empty title="Нет данных" description="Не удалось получить сводку" />
        </Card>
      </div>
    )
  }

  const displayCurrency = dashboard?.currency || currency
  const maxExpense = Math.max(...cashflow.map((d) => d.expense), 1)
  const maxCategorySpend = Math.max(...categorySpending.map((d) => d.amount), 1)

  const categoryName = (id) => categories.find((c) => c.id === id)?.name || 'Без категории'
  const activeAccounts = accounts.filter((a) => !a.is_archived)
  const recentRows = buildTransactionRows(transactions, activeAccounts)

  return (
    <div className="fade-in">
      <header className="page-header">
        <h1 className="page-title">Обзор</h1>
        <p className="page-subtitle">
          {new Date(dashboard.year, dashboard.month - 1).toLocaleString(LOCALE, { month: 'long', year: 'numeric' })}
        </p>
      </header>

      <div className="stats-grid">
        <div className="stat-card">
          <div className="stat-label">Доходы</div>
          <div className="stat-value income">{formatMoney(dashboard.total_income, displayCurrency)}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">Расходы</div>
          <div className="stat-value expense">{formatMoney(dashboard.total_expense, displayCurrency)}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">Итого</div>
          <div className={`stat-value ${dashboard.net >= 0 ? 'income' : 'expense'}`}>
            {formatMoney(dashboard.net, displayCurrency)}
          </div>
        </div>
      </div>

      <div className="grid-2">
        <Card title="Динамика расходов">
          {cashflow.length === 0 ? (
            <Empty title="Пока нет данных" description="Добавьте операции, чтобы увидеть график расходов" />
          ) : (
            <div style={{ display: 'flex', alignItems: 'flex-end', gap: '4px', height: 120, paddingTop: 16 }}>
              {cashflow.map((point) => (
                <div
                  key={point.date}
                  title={`${formatDate(point.date)}: ${formatMoney(point.expense, displayCurrency)}`}
                  style={{
                    flex: 1,
                    height: `${Math.max((point.expense / maxExpense) * 100, 4)}%`,
                    background: 'linear-gradient(180deg, #0d9488, #6366f1)',
                    borderRadius: '5px 5px 0 0',
                    transition: 'height 0.3s ease',
                  }}
                />
              ))}
            </div>
          )}
        </Card>

        <Card title="Последние операции">
          {recentRows.length === 0 ? (
            <Empty title="Нет операций" description="Здесь появятся последние транзакции" />
          ) : (
            <table className="table">
              <tbody>
                {recentRows.map((row) => (
                  <tr key={row.id}>
                    <td style={{ color: 'var(--text-muted)', fontSize: '0.8rem' }}>{formatDate(row.transaction_date)}</td>
                    <td>
                      {row.type === 'transfer'
                        ? (row.description || `${transactionTypeLabels.transfer}: ${row.accountsLabel}`)
                        : (row.description || transactionTypeLabels[row.type] || row.type)}
                    </td>
                    <td style={{ textAlign: 'right' }} className={row.type === 'income' ? 'amount-income' : row.type === 'expense' ? 'amount-expense' : ''}>
                      {row.type === 'transfer'
                        ? formatMoney(row.amount, row.currency)
                        : `${row.type === 'income' ? '+' : '-'}${formatMoney(row.amount, row.currency)}`}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>
      </div>

      <div style={{ marginTop: '1.25rem' }}>
        <Card title="Расходы по категориям">
          {categorySpending.length === 0 ? (
            <Empty title="Пока нет расходов" description="Добавьте операции с категориями" />
          ) : (
            <div className="category-spending-list">
              {[...categorySpending]
                .sort((a, b) => b.amount - a.amount)
                .map((item) => (
                  <div key={item.category_id} className="category-spending-row">
                    <div className="category-spending-label">{categoryName(item.category_id)}</div>
                    <div className="category-spending-bar-wrap">
                      <div
                        className="category-spending-bar"
                        style={{ width: `${Math.max((item.amount / maxCategorySpend) * 100, 4)}%` }}
                      />
                    </div>
                    <div className="category-spending-amount">
                      {formatMoney(item.amount, item.currency || displayCurrency)}
                    </div>
                  </div>
                ))}
            </div>
          )}
        </Card>
      </div>
    </div>
  )
}
