package service

import (
	"context"

	"restaurant-stock/db"
	"restaurant-stock/model"
)

type Service struct {
	Repo *db.Repo
}

func New(r *db.Repo) *Service { return &Service{Repo: r} }

func (s *Service) ListProducts(ctx context.Context) ([]model.Product, error) {
	return s.Repo.ListProducts(ctx)
}
func (s *Service) ListDishes(ctx context.Context) ([]model.Dish, error) {
	return s.Repo.ListDishes(ctx)
}
func (s *Service) ReceiveSupply(ctx context.Context, supplier string, lines []model.SupplyLine) (model.Supply, error) {
	return s.Repo.CreateSupply(ctx, supplier, lines)
}
func (s *Service) PlaceOrder(ctx context.Context, items []model.OrderItem) (model.Order, bool, error) {
	return s.Repo.TxOrder(ctx, items, true)
}
func (s *Service) Orders(ctx context.Context, limit, offset int) ([]model.Order, error) {
	return s.Repo.ListOrders(ctx, limit, offset)
}
func (s *Service) Stock(ctx context.Context) ([]model.StockView, error) {
	return s.Repo.SnapshotStock(ctx)
}
func (s *Service) CleanupExpired(ctx context.Context) (map[string]float64, error) {
	return s.Repo.CleanupExpired(ctx)
}
func (s *Service) Analytics(ctx context.Context) (model.Analytics, error) {
	return s.Repo.Analytics(ctx)
}
func (s *Service) ListAudit(ctx context.Context, limit int) ([]model.AuditRecord, error) {
	return s.Repo.ListAudit(ctx, limit)
}