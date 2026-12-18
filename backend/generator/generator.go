package generator

import (
	"context"
	"math/rand"
	"time"

	"restaurant-stock/model"
	"restaurant-stock/service"
	"restaurant-stock/ws"
)

type Generator struct {
	Svc *service.Service
	Hub *ws.Hub
	Rnd *rand.Rand
}

func New(svc *service.Service, hub *ws.Hub) *Generator {
	return &Generator{Svc: svc, Hub: hub, Rnd: rand.New(rand.NewSource(time.Now().UnixNano()))}
}

func (g *Generator) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(60 * time.Second); defer t.Stop()
		g.supplyOnce(ctx)
		for {
			select {
			case <-ctx.Done(): return
			case <-t.C: g.supplyOnce(ctx)
			}
		}
	}()
	go func() {
		t := time.NewTicker(8 * time.Second); defer t.Stop()
		for {
			select {
			case <-ctx.Done(): return
			case <-t.C: g.orderOnce(ctx)
			}
		}
	}()
	go func() {
		t := time.NewTicker(15 * time.Second); defer t.Stop()
		for {
			select {
			case <-ctx.Done(): return
			case <-t.C:
				exp, err := g.Svc.CleanupExpired(ctx)
				if err == nil && len(exp) > 0 {
					g.Hub.Broadcast(map[string]interface{}{"event": "expired", "expired": exp, "ts": time.Now()})
				}
			}
		}
	}()
}

func (g *Generator) supplyOnce(ctx context.Context) {
	prods, err := g.Svc.ListProducts(ctx)
	if err != nil || len(prods) == 0 { return }
	n := 1 + g.Rnd.Intn(3)
	lines := make([]model.SupplyLine, 0, n)
	for i := 0; i < n; i++ {
		p := prods[g.Rnd.Intn(len(prods))]
		lines = append(lines, model.SupplyLine{
			ProductID: p.ID, Quantity: float64(5 + g.Rnd.Intn(30)),
		})
	}
	sup, err := g.Svc.ReceiveSupply(ctx, "ООО Поставщик", lines)
	if err != nil { return }
	g.Hub.Broadcast(map[string]interface{}{"event": "supply", "supply": sup, "ts": time.Now()})
}

func (g *Generator) orderOnce(ctx context.Context) {
	dishes, err := g.Svc.ListDishes(ctx)
	if err != nil || len(dishes) == 0 { return }
	n := 1 + g.Rnd.Intn(3)
	items := make([]model.OrderItem, 0, n)
	for i := 0; i < n; i++ {
		d := dishes[g.Rnd.Intn(len(dishes))]
		items = append(items, model.OrderItem{DishID: d.ID, Quantity: 1 + g.Rnd.Intn(2)})
	}
	o, ok, err := g.Svc.PlaceOrder(ctx, items)
	if err != nil { return }
	g.Hub.Broadcast(map[string]interface{}{"event": "order", "order": o, "ok": ok, "ts": time.Now()})
}