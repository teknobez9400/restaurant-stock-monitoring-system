package service

import (
	"context"
	"sort"
	"time"
	"restaurant-stock/model"
)

func (s *Service) ForecastStopList(ctx context.Context) ([]model.ForecastItem, error) {
	stock, err := s.Repo.SnapshotStock(ctx)
	if err != nil { return nil, err }
	now := time.Now().UTC()
	avail := map[string]float64{}
	for _, sv := range stock { avail[sv.ProductID] = sv.TotalQty }

	dishes, err := s.Repo.ListDishes(ctx)
	if err != nil { return nil, err }

	out := []model.ForecastItem{} 
	for _, d := range dishes {
		possible := true
		worst := 24 * time.Hour
		var missing []string
		for _, ri := range d.Items {
			if avail[ri.ProductID]+1e-9 < ri.Quantity { possible = false; break }
			hours := avail[ri.ProductID] / (1.0 * ri.Quantity)
			if hours < worst.Hours() {
				worst = time.Duration(hours * float64(time.Hour))
				missing = []string{ri.ProductID}
			}
		}
		if !possible { continue }
		if worst <= 24*time.Hour {
			out = append(out, model.ForecastItem{
				DishID: d.ID, Name: d.Name,
				PredictAt: now.Add(worst), Missing: missing,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PredictAt.Before(out[j].PredictAt) })
	return out, nil
}