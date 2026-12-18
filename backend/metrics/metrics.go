package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	StockGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "stock_total_qty", Help: "Остаток продукта",
	}, []string{"product"})

	ExpiredCounter = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "expired_written_off_total", Help: "Списано просрочки",
	}, []string{"product"})

	OrdersTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "orders_total", Help: "Заказы",
	}, []string{"status"})

	StopListGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "stoplist_size", Help: "Размер стоп-листа",
	})
)

func Register() {
	prometheus.MustRegister(StockGauge, ExpiredCounter, OrdersTotal, StopListGauge)
}