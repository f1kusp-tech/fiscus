package domain

func BalanceDelta(accountType AccountType, txType TransactionType, amount int64, isTransferOut bool) int64 {
	if txType == TransactionTransfer {
		if isTransferOut {
			return BalanceDelta(accountType, TransactionExpense, amount, false)
		}
		return BalanceDelta(accountType, TransactionIncome, amount, false)
	}

	if accountType == AccountCredit {
		switch txType {
		case TransactionIncome:
			return -amount
		case TransactionExpense:
			return amount
		default:
			return 0
		}
	}

	switch txType {
	case TransactionIncome:
		return amount
	case TransactionExpense:
		return -amount
	default:
		return 0
	}
}
