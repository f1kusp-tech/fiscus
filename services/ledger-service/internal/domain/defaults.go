package domain

type DefaultCategory struct {
	Name  string
	Type  CategoryType
	Icon  string
	Color string
}

var DefaultCategories = []DefaultCategory{
	{Name: "Еда", Type: CategoryExpense, Icon: "utensils", Color: "#FF5733"},
	{Name: "Транспорт", Type: CategoryExpense, Icon: "car", Color: "#3498DB"},
	{Name: "Покупки", Type: CategoryExpense, Icon: "bag", Color: "#9B59B6"},
	{Name: "Развлечения", Type: CategoryExpense, Icon: "film", Color: "#E67E22"},
	{Name: "Здоровье", Type: CategoryExpense, Icon: "heart", Color: "#E74C3C"},
	{Name: "Счета и коммуналка", Type: CategoryExpense, Icon: "file-text", Color: "#95A5A6"},
	{Name: "Зарплата", Type: CategoryIncome, Icon: "briefcase", Color: "#2ECC71"},
	{Name: "Фриланс", Type: CategoryIncome, Icon: "laptop", Color: "#1ABC9C"},
	{Name: "Инвестиции", Type: CategoryIncome, Icon: "trending-up", Color: "#27AE60"},
}
