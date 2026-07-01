export function buildTransactionRows(transactions, accounts) {
  const seenPairs = new Set()
  const rows = []

  for (const tx of transactions) {
    if (tx.type === 'transfer' && tx.transfer_pair_id) {
      if (seenPairs.has(tx.transfer_pair_id)) continue
      seenPairs.add(tx.transfer_pair_id)

      const pair = transactions.filter((t) => t.transfer_pair_id === tx.transfer_pair_id)
      const accountNames = pair
        .map((t) => accounts.find((a) => a.id === t.account_id)?.name)
        .filter(Boolean)

      rows.push({
        id: `transfer-${tx.transfer_pair_id}`,
        type: 'transfer',
        transaction_date: tx.transaction_date,
        description: tx.description,
        accountsLabel: accountNames.length === 2 ? `${accountNames[0]} ↔ ${accountNames[1]}` : accountNames.join(' ↔ '),
        amount: tx.amount,
        currency: tx.currency,
      })
      continue
    }

    if (tx.type === 'transfer') {
      rows.push({
        id: tx.id,
        type: 'transfer',
        transaction_date: tx.transaction_date,
        description: tx.description,
        accountsLabel: accounts.find((a) => a.id === tx.account_id)?.name || '—',
        amount: tx.amount,
        currency: tx.currency,
      })
      continue
    }

    rows.push({
      id: tx.id,
      type: tx.type,
      transaction_date: tx.transaction_date,
      description: tx.description,
      category_id: tx.category_id,
      amount: tx.amount,
      currency: tx.currency,
    })
  }

  return rows
}

export function transferDestinations(accounts, fromAccountId) {
  const from = accounts.find((a) => a.id === fromAccountId)
  if (!from) return []
  return accounts.filter((a) => a.id !== fromAccountId && a.currency === from.currency)
}
