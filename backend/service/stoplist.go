package service

import (
	"context"
	"fmt"
	"sort"
	"time"
	"restaurant-stock/model"
)

func (s *Service) productNames(ctx context.Context) (map[string]string, error) {
	prods, err := s.Repo.ListProducts(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]string, len(prods))
	for _, p := range prods {
		m[p.ID] = p.Name
	}
	return m, nil
}

func (s *Service) StopList(ctx context.Context) ([]model.StopListItem, error) {
	stock, err := s.Repo.SnapshotStock(ctx)
	if err != nil { return nil, err }
	avail := map[string]float64{}
	for _, sv := range stock { avail[sv.ProductID] = sv.TotalQty }

	names, err := s.productNames(ctx)
	if err != nil { return nil, err }

	dishes, err := s.Repo.ListDishes(ctx)
	if err != nil { return nil, err }
	out := []model.StopListItem{}  
	for _, d := range dishes {
		var missing []string
		for _, ri := range d.Items {
			if avail[ri.ProductID]+1e-9 < ri.Quantity {
				name := names[ri.ProductID]
				if name == "" { name = ri.ProductID }
				missing = append(missing, fmt.Sprintf("%s (нужно %.2f, есть %.2f)",
					name, ri.Quantity, avail[ri.ProductID]))
			}
		}
		if len(missing) > 0 {
			out = append(out, model.StopListItem{
				DishID: d.ID, Name: d.Name,
				Reason: "нехватка: " + joinComma(missing),
			})
		}
	}
	return out, nil
}

func joinComma(ss []string) string {
	r := ""
	for i, s := range ss {
		if i > 0 { r += ", " }
		r += s
	}
	return r
}

func (s *Service) HotOffers(ctx context.Context) ([]model.HotOffer, error) {
	stock, err := s.Repo.SnapshotStock(ctx)
	if err != nil { return nil, err }
	now := time.Now().UTC()

	minExp := map[string]float64{}
	avail := map[string]float64{}
	for _, sv := range stock {
		for _, b := range sv.Batches {
			if b.Quantity <= 0 { continue }
			h := b.ExpiresAt.Sub(now).Hours()
			if h <= 0 { continue }
			if cur, ok := minExp[sv.ProductID]; !ok || h < cur {
				minExp[sv.ProductID] = h
			}
			avail[sv.ProductID] += b.Quantity
		}
	}

	names, err := s.productNames(ctx)
	if err != nil { return nil, err }

	dishes, err := s.Repo.ListDishes(ctx)
	if err != nil { return nil, err }

	usage := map[string]int{}
	for _, d := range dishes {
		for _, ri := range d.Items { usage[ri.ProductID]++ }
	}

	offers := []model.HotOffer{} 
	for _, d := range dishes {
		ok := true
		for _, ri := range d.Items {
			if avail[ri.ProductID]+1e-9 < ri.Quantity { ok = false; break }
		}
		if !ok { continue }

		score := 0.0
		bestH := 1e9
		bestP := ""
		for _, ri := range d.Items {
			h, has := minExp[ri.ProductID]
			if !has { continue }
			if h > 72 { h = 72 }
			w := ri.Quantity * (72.0 / (h + 1))
			if usage[ri.ProductID] == 1 { w *= 1.5 }
			score += w
			if h < bestH { bestH = h; bestP = ri.ProductID }
		}
		if score <= 0 { continue }
		name := names[bestP]
		if name == "" { name = bestP }
		offers = append(offers, model.HotOffer{
			DishID: d.ID, Name: d.Name, Score: score,
			Reason: fmt.Sprintf("ингредиент %s истекает через %.0f ч", name, bestH),
		})
	}
	sort.Slice(offers, func(i, j int) bool { return offers[i].Score > offers[j].Score })
	if len(offers) > 10 { offers = offers[:10] }
	return offers, nil
}