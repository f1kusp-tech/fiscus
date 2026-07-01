import { useEffect, useState } from 'react'
import { api } from '../api/client'
import { Button, Card, Empty, Input, Modal, Select, Spinner } from '../components/ui'
import { transactionTypeLabels } from '../utils/labels'

function CategoryGroup({ title, items, onEdit, onDelete }) {
  if (items.length === 0) {
    return null
  }

  return (
    <Card title={title}>
      <div className="category-list">
        {items.map((cat) => (
          <div key={cat.id} className="category-row">
            <div className="category-info">
              <span
                className="category-dot"
                style={{ background: cat.color || 'var(--accent)' }}
              />
              <div>
                <div className="category-name">{cat.name}</div>
                {cat.is_system && (
                  <div className="category-meta">Стандартная</div>
                )}
              </div>
            </div>
            <div className="category-actions">
              <Button variant="ghost" size="sm" onClick={() => onEdit(cat)}>Изменить</Button>
              {!cat.is_system && (
                <Button variant="ghost" size="sm" onClick={() => onDelete(cat)}>Удалить</Button>
              )}
            </div>
          </div>
        ))}
      </div>
    </Card>
  )
}

export function Categories() {
  const [categories, setCategories] = useState([])
  const [loading, setLoading] = useState(true)
  const [showModal, setShowModal] = useState(false)
  const [editing, setEditing] = useState(null)
  const [form, setForm] = useState({ name: '', type: 'expense', color: '#6366f1' })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loadError, setLoadError] = useState('')

  const load = () => {
    setLoading(true)
    setLoadError('')
    api.getCategories()
      .then((res) => setCategories(res.items || []))
      .catch((err) => setLoadError(err.message || 'Не удалось загрузить категории'))
      .finally(() => setLoading(false))
  }

  useEffect(load, [])

  const expense = categories.filter((c) => c.type === 'expense')
  const income = categories.filter((c) => c.type === 'income')

  const openCreate = () => {
    setEditing(null)
    setForm({ name: '', type: 'expense', color: '#6366f1' })
    setError('')
    setShowModal(true)
  }

  const openEdit = (cat) => {
    setEditing(cat)
    setForm({
      name: cat.name,
      type: cat.type,
      color: cat.color || '#6366f1',
    })
    setError('')
    setShowModal(true)
  }

  const handleSubmit = async (e) => {
    e.preventDefault()
    setError('')

    if (!form.name.trim()) {
      setError('Укажите название категории')
      return
    }

    setSaving(true)
    try {
      if (editing) {
        await api.updateCategory(editing.id, {
          name: form.name,
          color: form.color,
        })
      } else {
        await api.createCategory({
          name: form.name,
          type: form.type,
          color: form.color,
        })
      }
      setShowModal(false)
      load()
    } catch (err) {
      setError(err.message)
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async (cat) => {
    if (!window.confirm(`Удалить категорию «${cat.name}»?`)) {
      return
    }
    try {
      await api.deleteCategory(cat.id)
      load()
    } catch (err) {
      setError(err.message)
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
          <h1 className="page-title">Категории</h1>
          <p className="page-subtitle">Расходы и доходы по категориям</p>
        </div>
        <Button onClick={openCreate}>Добавить категорию</Button>
      </header>

      {error && <div className="auth-error" style={{ marginBottom: '1rem' }}>{error}</div>}

      {categories.length === 0 ? (
        <Card>
          <Empty
            title="Категорий нет"
            description="Стандартный набор появится автоматически при обновлении страницы"
          />
          <div style={{ marginTop: '1rem', textAlign: 'center' }}>
            <Button onClick={load}>Обновить</Button>
          </div>
        </Card>
      ) : (
        <div className="grid-2">
          <CategoryGroup
            title={`Расходы (${expense.length})`}
            items={expense}
            onEdit={openEdit}
            onDelete={handleDelete}
          />
          <CategoryGroup
            title={`Доходы (${income.length})`}
            items={income}
            onEdit={openEdit}
            onDelete={handleDelete}
          />
        </div>
      )}

      {showModal && (
        <Modal title={editing ? 'Редактировать категорию' : 'Новая категория'} onClose={() => setShowModal(false)}>
          {error && <div className="auth-error">{error}</div>}
          <form className="form-grid" onSubmit={handleSubmit} noValidate>
            <Input
              label="Название"
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
            />
            {!editing && (
              <Select
                label="Тип"
                value={form.type}
                onChange={(e) => setForm({ ...form, type: e.target.value })}
              >
                <option value="expense">{transactionTypeLabels.expense}</option>
                <option value="income">{transactionTypeLabels.income}</option>
              </Select>
            )}
            <Input
              label="Цвет"
              type="color"
              value={form.color}
              onChange={(e) => setForm({ ...form, color: e.target.value })}
            />
            <div className="modal-actions">
              <Button variant="ghost" type="button" onClick={() => setShowModal(false)}>Отмена</Button>
              <Button type="submit" loading={saving}>{editing ? 'Сохранить' : 'Создать'}</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
