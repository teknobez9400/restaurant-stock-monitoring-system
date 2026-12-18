package model

import (
	"encoding/json"
	"time" 
)

type Product struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ShelfLifeHours int    `json:"shelf_life_hours"`
}

type Dish struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	Items []RecipeItem `json:"items"`
}

type RecipeItem struct {
	ProductID string  `json:"product_id"`
	Quantity  float64 `json:"quantity"`
}

type Batch struct {
	ID         int64     `json:"id"`
	ProductID  string    `json:"product_id"`
	Quantity   float64   `json:"quantity"`
	ReceivedAt time.Time `json:"received_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Supplier   string    `json:"supplier"`
}

func (b Batch) RemainingHours(now time.Time) float64 {
	return b.ExpiresAt.Sub(now).Hours()
}

type SupplyLine struct {
	ProductID string  `json:"product_id"`
	Quantity  float64 `json:"quantity"`
}

type Supply struct {
	ID       int64        `json:"id"`
	Supplier string       `json:"supplier"`
	Received time.Time    `json:"received"`
	Lines    []SupplyLine `json:"lines"`
}

type OrderItem struct {
	DishID   string `json:"dish_id"`
	Quantity int    `json:"quantity"`
}

type Order struct {
	ID        int64       `json:"id"`
	CreatedAt time.Time   `json:"created_at"`
	Status    string      `json:"status"`
	Reason    string      `json:"reason,omitempty"`
	Items     []OrderItem `json:"items"`
}

type StockView struct {
	ProductID    string     `json:"product_id"`
	Name         string     `json:"name"`
	TotalQty     float64    `json:"total_qty"`
	Batches      []Batch    `json:"batches"`
	ExpiringSoon bool       `json:"expiring_soon"`
	EarliestExp  *time.Time `json:"earliest_exp,omitempty"`
}

type StopListItem struct {
	DishID string `json:"dish_id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type HotOffer struct {
	DishID string  `json:"dish_id"`
	Name   string  `json:"name"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

type Analytics struct {
	ProductNames        map[string]string  `json:"product_names"`
	WrittenOffByProduct map[string]float64 `json:"written_off_by_product"`
	ExpiredByProduct    map[string]float64 `json:"expired_by_product"`
	DeficitByProduct    map[string]int     `json:"deficit_by_product"`
}

type ForecastItem struct {
	DishID    string    `json:"dish_id"`
	Name      string    `json:"name"`
	PredictAt time.Time `json:"predict_at"`
	Missing   []string  `json:"missing"`
}

type AuditRecord struct {
	ID       int64           `json:"id"`
	TS       time.Time       `json:"ts"`
	Username string          `json:"username"`
	Role     string          `json:"role"`
	Action   string          `json:"action"`
	Detail   json.RawMessage `json:"detail"`
}