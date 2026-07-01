package domain

type AccountType string

const (
	AccountCredit AccountType = "credit"
)

func BalanceDelta(accountType, txType string, amount int64, isTransferOut bool) int64 {
	if txType == "transfer" {
		if isTransferOut {
			return BalanceDelta(accountType, "expense", amount, false)
		}
		return BalanceDelta(accountType, "income", amount, false)
	}

	if accountType == string(AccountCredit) {
		switch txType {
		case "income":
			return -amount
		case "expense":
			return amount
		}
		return 0
	}

	switch txType {
	case "income":
		return amount
	case "expense":
		return -amount
	default:
		return 0
	}
}
