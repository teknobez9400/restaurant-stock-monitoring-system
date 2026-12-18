package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"strings"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"restaurant-stock/model"
)

type Repo struct{ Pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repo { return &Repo{Pool: pool} }

// справочники
func (r *Repo) ListProducts(ctx context.Context) ([]model.Product, error) {
	rows, err := r.Pool.Query(ctx, `SELECT id, name, shelf_life_hours FROM products ORDER BY name`)
	if err != nil { return nil, err }
	defer rows.Close()
	res := []model.Product{}
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.Name, &p.ShelfLifeHours); err != nil { return nil, err }
		res = append(res, p)
	}
	return res, rows.Err()
}

func (r *Repo) ListDishes(ctx context.Context) ([]model.Dish, error) {
	rows, err := r.Pool.Query(ctx, `SELECT id, name FROM dishes ORDER BY name`)
	if err != nil { return nil, err }
	defer rows.Close()
	list := []model.Dish{}
	for rows.Next() {
		var d model.Dish
		if err := rows.Scan(&d.ID, &d.Name); err != nil { return nil, err }
		list = append(list, d)
	}
	if err := rows.Err(); err != nil { return nil, err }
	for i := range list {
		items, err := r.DishItems(ctx, list[i].ID)
		if err != nil { return nil, err }
		list[i].Items = items
	}
	return list, nil
}

func (r *Repo) DishItems(ctx context.Context, dishID string) ([]model.RecipeItem, error) {
	rows, err := r.Pool.Query(ctx,
		`SELECT product_id, quantity FROM dish_items WHERE dish_id=$1`, dishID)
	if err != nil { return nil, err }
	defer rows.Close()
	res := []model.RecipeItem{}
	for rows.Next() {
		var it model.RecipeItem
		if err := rows.Scan(&it.ProductID, &it.Quantity); err != nil { return nil, err }
		res = append(res, it)
	}
	return res, rows.Err()
}

// поставка
func (r *Repo) CreateSupply(ctx context.Context, supplier string, lines []model.SupplyLine) (model.Supply, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil { return model.Supply{}, err }
	defer tx.Rollback(ctx)

	now := time.Now().UTC()
	linesJSON, _ := json.Marshal(lines)

	var supID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO supplies(supplier, received_at, lines_json)
		 VALUES($1,$2,$3) RETURNING id`,
		supplier, now, linesJSON).Scan(&supID); err != nil {
		return model.Supply{}, err
	}

	for _, l := range lines {
		var slh int
		if err := tx.QueryRow(ctx,
			`SELECT shelf_life_hours FROM products WHERE id=$1`, l.ProductID).Scan(&slh); err != nil {
			return model.Supply{}, fmt.Errorf("product %s: %w", l.ProductID, err)
		}
		if slh <= 0 { slh = 72 }
		exp := now.Add(time.Duration(slh) * time.Hour)
		if _, err := tx.Exec(ctx,
			`INSERT INTO batches(product_id, quantity, received_at, expires_at, supplier)
			 VALUES($1,$2,$3,$4,$5)`,
			l.ProductID, l.Quantity, now, exp, supplier); err != nil {
			return model.Supply{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil { return model.Supply{}, err }
	return model.Supply{ID: supID, Supplier: supplier, Received: now, Lines: lines}, nil
}

// заказ
func (r *Repo) TxOrder(ctx context.Context, items []model.OrderItem, writeOff bool) (model.Order, bool, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil { return model.Order{}, false, err }
	defer tx.Rollback(ctx)

	now := time.Now().UTC()
	need := map[string]float64{}

	for _, it := range items {
		var dName string
		err := tx.QueryRow(ctx, `SELECT name FROM dishes WHERE id=$1`, it.DishID).Scan(&dName)
		if err == pgx.ErrNoRows {
			o, _ := r.saveOrder(ctx, tx, "rejected",
				fmt.Sprintf("dish %s not found", it.DishID), items, now)
			tx.Commit(ctx)
			return o, false, nil
		}
		if err != nil { return model.Order{}, false, err }

		rows, err := tx.Query(ctx,
			`SELECT product_id, quantity FROM dish_items WHERE dish_id=$1`, it.DishID)
		if err != nil { return model.Order{}, false, err }
		for rows.Next() {
			var pid string
			var q float64
			if err := rows.Scan(&pid, &q); err != nil { rows.Close(); return model.Order{}, false, err }
			need[pid] += q * float64(it.Quantity)
		}
		rows.Close()
	}

	for pid, qty := range need {
		avail, err := availQty(ctx, tx, pid, now)
		if err != nil { return model.Order{}, false, err }
		if avail+1e-9 < qty {
			o, _ := r.saveOrder(ctx, tx, "rejected",
				fmt.Sprintf("insufficient %s: need %.2f have %.2f", pid, qty, avail), items, now)
			tx.Commit(ctx)
			return o, false, nil
		}
	}

	if writeOff {
		for pid, qty := range need {
			if err := writeOffFEFO(ctx, tx, pid, qty, now); err != nil {
				return model.Order{}, false, err
			}
		}
	}

	o, err := r.saveOrder(ctx, tx, "accepted", "", items, now)
	if err != nil { return model.Order{}, false, err }

	if writeOff {
		for pid, qty := range need {
			if _, err := tx.Exec(ctx,
				`INSERT INTO writeoffs(product_id, quantity, reason, order_id, created_at)
				 VALUES($1,$2,'order',$3,$4)`, pid, qty, o.ID, now); err != nil {
				return model.Order{}, false, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil { return model.Order{}, false, err }
	return o, true, nil
}

func (r *Repo) saveOrder(ctx context.Context, tx pgx.Tx, status, reason string, items []model.OrderItem, ts time.Time) (model.Order, error) {
	ij, _ := json.Marshal(items)
	var id int64
	err := tx.QueryRow(ctx,
		`INSERT INTO orders(created_at, status, reason, items_json)
		 VALUES($1,$2,$3,$4) RETURNING id`,
		ts, status, reason, ij).Scan(&id)
	if err != nil { return model.Order{}, err }
	return model.Order{ID: id, CreatedAt: ts, Status: status, Reason: reason, Items: items}, nil
}

func (r *Repo) ListOrders(ctx context.Context, limit, offset int) ([]model.Order, error) {
	rows, err := r.Pool.Query(ctx,
		`SELECT id, created_at, status, reason, items_json
		 FROM orders ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil { return nil, err }
	defer rows.Close()
	res := []model.Order{}
	for rows.Next() {
		var o model.Order
		var ij []byte
		if err := rows.Scan(&o.ID, &o.CreatedAt, &o.Status, &o.Reason, &ij); err != nil { return nil, err }
		_ = json.Unmarshal(ij, &o.Items)
		res = append(res, o)
	}
	return res, rows.Err()
}

func availQty(ctx context.Context, tx pgx.Tx, productID string, now time.Time) (float64, error) {
	var total float64
	err := tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(quantity),0) FROM batches
		 WHERE product_id=$1 AND quantity > 0 AND expires_at > $2`,
		productID, now).Scan(&total)
	return total, err
}

func writeOffFEFO(ctx context.Context, tx pgx.Tx, productID string, qty float64, now time.Time) error {
	rows, err := tx.Query(ctx,
		`SELECT id, quantity FROM batches
		 WHERE product_id=$1 AND quantity > 0 AND expires_at > $2
		 ORDER BY expires_at ASC FOR UPDATE`,
		productID, now)
	if err != nil { return err }
	type b struct { id int64; q float64 }
	var list []b
	for rows.Next() {
		var x b
		if err := rows.Scan(&x.id, &x.q); err != nil { rows.Close(); return err }
		list = append(list, x)
	}
	rows.Close()

	remaining := qty
	for _, x := range list {
		if remaining <= 1e-9 { break }
		take := x.q
		if take > remaining { take = remaining }
		if _, err := tx.Exec(ctx,
			`UPDATE batches SET quantity = quantity - $1 WHERE id=$2`,
			take, x.id); err != nil {
			return err
		}
		remaining -= take
	}
	if remaining > 1e-4 {
		return fmt.Errorf("cannot write off %s: short by %.2f", productID, remaining)
	}
	return nil
}

// склад
func (r *Repo) SnapshotStock(ctx context.Context) ([]model.StockView, error) {
	now := time.Now().UTC()
	rows, err := r.Pool.Query(ctx,
		`SELECT b.id, b.product_id, p.name, b.quantity, b.received_at, b.expires_at, b.supplier
		 FROM batches b JOIN products p ON p.id = b.product_id
		 WHERE b.quantity > 0 AND b.expires_at > $1
		 ORDER BY b.product_id, b.expires_at ASC`, now)
	if err != nil { return nil, err }
	defer rows.Close()

	byProduct := map[string]*model.StockView{}
	var order []string
	for rows.Next() {
		var b model.Batch
		var name string
		if err := rows.Scan(&b.ID, &b.ProductID, &name, &b.Quantity, &b.ReceivedAt, &b.ExpiresAt, &b.Supplier); err != nil {
			return nil, err
		}
		sv, ok := byProduct[b.ProductID]
		if !ok {
			sv = &model.StockView{ProductID: b.ProductID, Name: name}
			byProduct[b.ProductID] = sv
			order = append(order, b.ProductID)
		}
		sv.Batches = append(sv.Batches, b)
		sv.TotalQty += b.Quantity
		if b.RemainingHours(now) <= 24 { sv.ExpiringSoon = true }
		t := b.ExpiresAt
		if sv.EarliestExp == nil || t.Before(*sv.EarliestExp) { sv.EarliestExp = &t }
	}
	if err := rows.Err(); err != nil { return nil, err }
	res := make([]model.StockView, 0, len(order))
	for _, pid := range order { res = append(res, *byProduct[pid]) }
	return res, nil
}

// просрочка
func (r *Repo) CleanupExpired(ctx context.Context) (map[string]float64, error) {
	now := time.Now().UTC()
	tx, err := r.Pool.Begin(ctx)
	if err != nil { return nil, err }
	defer tx.Rollback(ctx)

	sel, err := tx.Query(ctx,
		`SELECT id, product_id, quantity FROM batches
		 WHERE quantity > 0 AND expires_at <= $1 FOR UPDATE`, now)
	if err != nil { return nil, err }
	type rw struct { id int64; pid string; q float64 }
	var list []rw
	for sel.Next() {
		var x rw
		if err := sel.Scan(&x.id, &x.pid, &x.q); err != nil { sel.Close(); return nil, err }
		list = append(list, x)
	}
	sel.Close()

	expired := map[string]float64{}
	for _, x := range list {
		if _, err := tx.Exec(ctx, `UPDATE batches SET quantity = 0 WHERE id=$1`, x.id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO writeoffs(product_id, quantity, reason, created_at)
			 VALUES($1,$2,'expired',$3)`, x.pid, x.q, now); err != nil {
			return nil, err
		}
		expired[x.pid] += x.q
	}
	if err := tx.Commit(ctx); err != nil { return nil, err }
	return expired, nil
}

// аналитика
func (r *Repo) Analytics(ctx context.Context) (model.Analytics, error) {
	a := model.Analytics{
		ProductNames:        map[string]string{},
		WrittenOffByProduct: map[string]float64{},
		ExpiredByProduct:    map[string]float64{},
		DeficitByProduct:    map[string]int{},
	}
	prods, err := r.ListProducts(ctx)
	if err == nil {
		for _, p := range prods {
			a.ProductNames[p.ID] = p.Name
		}
	}
	rows, err := r.Pool.Query(ctx,
		`SELECT product_id, reason, SUM(quantity) FROM writeoffs GROUP BY product_id, reason`)
	if err != nil { return a, err }
	defer rows.Close()
	for rows.Next() {
		var pid, reason string
		var sum float64
		if err := rows.Scan(&pid, &reason, &sum); err != nil { return a, err }
		switch reason {
		case "order":
			a.WrittenOffByProduct[pid] += sum
		case "expired":
			a.ExpiredByProduct[pid] += sum
		}
	}
	if err := rows.Err(); err != nil { return a, err }

	drows, err := r.Pool.Query(ctx,
		`SELECT reason FROM orders WHERE status='rejected' AND reason LIKE 'insufficient %'`)
	if err != nil { return a, err }
	defer drows.Close()
	for drows.Next() {
		var reason string
		if err := drows.Scan(&reason); err != nil { return a, err }
		// reason = "insufficient <pid>: need X have Y"
		rest, ok := strings.CutPrefix(reason, "insufficient ")
		if !ok { continue }
		pid, _, ok := strings.Cut(rest, ":")
		if !ok { continue }
		pid = strings.TrimSpace(pid)
		if pid != "" { a.DeficitByProduct[pid]++ }
	}
	return a, drows.Err()
}

// аудит
func (r *Repo) InsertAudit(ctx context.Context, username, role, action string, detail interface{}) error {
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = r.Pool.Exec(ctx,
		`INSERT INTO audit_log(username, role, action, detail)
		 VALUES($1,$2,$3,$4)`,
		username, role, action, b)
	return err
}

func (r *Repo) ListAudit(ctx context.Context, limit int) ([]model.AuditRecord, error) {
	rows, err := r.Pool.Query(ctx,
		`SELECT id, ts, username, role, action, detail
		 FROM audit_log ORDER BY ts DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []model.AuditRecord{}
	for rows.Next() {
		var a model.AuditRecord
		var detail []byte
		if err := rows.Scan(&a.ID, &a.TS, &a.Username, &a.Role, &a.Action, &detail); err != nil {
			return nil, err
		}
		a.Detail = json.RawMessage(detail)
		res = append(res, a)
	}
	return res, rows.Err()
}

// пользователи
func (r *Repo) FindUser(ctx context.Context, username string) (hash, role string, err error) {
	err = r.Pool.QueryRow(ctx,
		`SELECT password_hash, role FROM users WHERE username=$1`, username).
		Scan(&hash, &role)
	return
}