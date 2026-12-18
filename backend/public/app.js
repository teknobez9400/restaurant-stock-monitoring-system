const { useState, useEffect, useCallback, useRef, useMemo } = React;
const ORDERS_PAGE = 20;

/* api */
function getToken() { return localStorage.getItem('token') || ''; }
function setToken(t) { t ? localStorage.setItem('token', t) : localStorage.removeItem('token'); }

async function req(path, opts = {}) {
  const headers = { ...(opts.headers || {}) };
  const t = getToken();
  if (t) headers['Authorization'] = `Bearer ${t}`;
  if (opts.body && !headers['Content-Type']) headers['Content-Type'] = 'application/json';
  const r = await fetch(path, { ...opts, headers });

  if (r.status === 401) {
    const already = sessionStorage.getItem('authReload');
    localStorage.removeItem('session');
    setToken('');
    if (already) {
      throw new Error('unauthorized');
    }
    sessionStorage.setItem('authReload', '1');
    location.reload();
    throw new Error('unauthorized');
  }

  if (!r.ok) {
    let msg = `${path}: ${r.status}`;
    try { const j = await r.json(); msg = j.error || msg; } catch {}
    throw new Error(msg);
  }
  return r.json();
}

const api = {
  login:     (username, password) => req('/api/login', { method: 'POST', body: JSON.stringify({ username, password }) }),
  stock:     () => req('/api/stock'),
  stoplist:  () => req('/api/stoplist'),
  hot:       () => req('/api/hot'),
  forecast:  () => req('/api/forecast'),
  analytics: () => req('/api/analytics'),
  audit: () => req('/api/audit?limit=100'),
  orders:    (limit = 50, offset = 0) => req(`/api/orders?limit=${limit}&offset=${offset}`),
  products:  () => req('/api/products'),
  dishes:    () => req('/api/dishes'),
  placeOrder: (items) => req('/api/order', { method: 'POST', body: JSON.stringify({ items }) }),
  addSupply:  (supplier, lines) => req('/api/supply', { method: 'POST', body: JSON.stringify({ supplier, lines }) }),
};

/* WebSocket */
function useWebSocket(onMessage, onStatus) {
  const msgRef = useRef(onMessage);
  const statusRef = useRef(onStatus);
  msgRef.current = onMessage;
  statusRef.current = onStatus;

  useEffect(() => {
    const token = getToken();
    if (!token) {
      statusRef.current?.(false);
      return;
    }
    let ws, closed = false, reconnectTimer = null;

    const connect = () => {
      if (closed) return;
      const proto = location.protocol === 'https:' ? 'wss' : 'ws';
      try {
        ws = new WebSocket(`${proto}://${location.host}/ws?token=${encodeURIComponent(token)}`);
      } catch (e) {
        statusRef.current?.(false);
        reconnectTimer = setTimeout(connect, 2000);
        return;
      }
      ws.onopen = () => statusRef.current?.(true);
      ws.onmessage = (ev) => {
        try { msgRef.current(JSON.parse(ev.data)); } catch (e) { console.error(e); }
      };
      ws.onerror = () => { /* onclose вызовется следом */ };
      ws.onclose = () => {
        statusRef.current?.(false);
        if (!closed) reconnectTimer = setTimeout(connect, 2000);
      };
    };

    connect();
    return () => {
      closed = true;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      try { ws?.close(); } catch {}
    };
  }, []); // токен берём при монтировании; при logout компонент размонтируется
}

/* Компоненты */
function Login({ onLogin }) {
  const [username, setU] = useState('');
  const [password, setP] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    setErr(''); setBusy(true);
    try {
      const res = await api.login(username, password);
      onLogin(res);
    } catch (e) { setErr(e.message || 'Ошибка входа'); }
    finally { setBusy(false); }
  };

  return (
    <div className="login-wrap">
      <form className="login" onSubmit={submit}>
        <h2>Вход</h2>
        <input placeholder="Логин" value={username} onChange={e => setU(e.target.value)} autoFocus />
        <input type="password" placeholder="Пароль" value={password} onChange={e => setP(e.target.value)} />
        {err && <div className="error">{err}</div>}
        <button type="submit" disabled={busy}>{busy ? 'Вход…' : 'Войти'}</button>
        <small>Демо-пользователи: waiter/waiter123, keeper/keeper123, admin/admin123, manager/manager123</small>
      </form>
    </div>
  );
}

function StockTable({ stock }) {
  const list = stock || [];
  const hoursLeft = (exp) => (new Date(exp) - Date.now()) / 3600000;
  const expiring = list.filter(s => s.expiring_soon).length;
  if (!list.length) return <em>Нет остатков</em>;
  return (
    <>
      {expiring > 0 && (
        <div className="warn-banner">
          Внимание: {expiring} продуктов истекают в ближайшие 24 часа
        </div>
      )}
      <table>
        <thead>
          <tr><th>Продукт</th><th>Остаток</th><th>Партии (FEFO)</th><th>Ближайший срок</th></tr>
        </thead>
        <tbody>
          {list.map(sv => (
            <tr key={sv.product_id}>
              <td>{sv.name}</td>
              <td className="qty">{sv.total_qty.toFixed(2)}</td>
              <td>
                {sv.batches.map(b => {
                  const h = hoursLeft(b.expires_at);
                  const cls = h <= 0 ? 'expired' : (h <= 24 ? 'soon' : '');
                  return (
                    <span key={b.id} className={`batch ${cls}`}>
                      {b.quantity.toFixed(2)} ({h.toFixed(1)}ч)
                    </span>
                  );
                })}
              </td>
              <td>{sv.earliest_exp ? new Date(sv.earliest_exp).toLocaleString('ru-RU') : '—'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

function StopList({ items }) {
  const list = items || [];
  if (!list.length) return <em>Стоп-лист пуст</em>;
  return (
    <ul className="stoplist">
      {list.map(i => <li key={i.dish_id}><strong>{i.name}</strong> — {i.reason}</li>)}
    </ul>
  );
}

function HotOffers({ items }) {
  const list = items || [];
  if (!list.length) return <em>Нет рекомендаций</em>;
  return (
    <ul className="hot">
      {list.map(i => (
        <li key={i.dish_id}>
          <strong>{i.name}</strong> — score {i.score.toFixed(2)}
          <br /><small>{i.reason}</small>
        </li>
      ))}
    </ul>
  );
}

function Forecast({ items }) {
  const list = items || [];
  if (!list.length) return <em>Прогнозов нет</em>;
  return (
    <ul>
      {list.map(i => (
        <li key={i.dish_id}>
          {i.name} → стоп-лист ~ {new Date(i.predict_at).toLocaleTimeString('ru-RU')}
          {i.missing?.length ? ` (${i.missing.join(', ')})` : ''}
        </li>
      ))}
    </ul>
  );
}

function Analytics({ data }) {
   if (!data) return <em>Загрузка…</em>;
  const names = data.product_names || {};
  const nameOf = (id) => names[id] || id;
  const rows = [];
  Object.entries(data.written_off_by_product || {}).forEach(([k, v]) =>
    rows.push(<div key={`w-${k}`} className="analytics-row"><span>Списано по заказам: {nameOf(k)}</span><strong>{v.toFixed(2)}</strong></div>));
  Object.entries(data.expired_by_product || {}).forEach(([k, v]) =>
    rows.push(<div key={`e-${k}`} className="analytics-row"><span>Просрочено: {nameOf(k)}</span><strong>{v.toFixed(2)}</strong></div>));
  Object.entries(data.deficit_by_product || {}).forEach(([k, v]) =>
    rows.push(<div key={`d-${k}`} className="analytics-row"><span>Отказы из-за нехватки: {nameOf(k)}</span><strong>{v}</strong></div>));
  if (!rows.length) return <em>Пока нет данных</em>;
  return <div>{rows}</div>;
}

function Audit({ items }) {
  const list = items || [];
  if (!list.length) return <em>Нет записей</em>;
  return (
    <table>
      <thead>
        <tr><th>Время</th><th>Пользователь</th><th>Действие</th><th>Детали</th></tr>
      </thead>
      <tbody>
        {list.map(a => (
          <tr key={a.id}>
            <td>{new Date(a.ts).toLocaleString('ru-RU')}</td>
            <td>{a.username} ({a.role})</td>
            <td>{a.action}</td>
            <td><code>{JSON.stringify(a.detail)}</code></td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function Orders({ refreshKey }) {
  const [list, setList] = useState([]);
  const [page, setPage] = useState(0);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState('');
  const [dishes, setDishes] = useState([]);
  const [products, setProducts] = useState([]);

  // справочники — один раз при монтировании
  useEffect(() => {
    api.dishes().then(d => setDishes(d || [])).catch(() => {});
    api.products().then(p => setProducts(p || [])).catch(() => {});
  }, []);

  const dishName = useMemo(() => {
    const m = {};
    dishes.forEach(d => { m[d.id] = d.name; });
    return m;
  }, [dishes]);

  const productName = useMemo(() => {
    const m = {};
    products.forEach(p => { m[p.id] = p.name; });
    return m;
  }, [products]);

  const translateReason = (reason) => {
    if (!reason) return '';
    let m = reason.match(/^insufficient (\S+):\s*need\s+([\d.]+)\s+have\s+([\d.]+)$/);
    if (m) {
      const [, pid, need, have] = m;
      return `нехватка ${productName[pid] || pid}: нужно ${need}, есть ${have}`;
    }
    m = reason.match(/^dish (\S+) not found$/);
    if (m) {
      return `блюдо ${dishName[m[1]] || m[1]} не найдено`;
    }
    return reason;
  };

  const renderItems = (items) => {
    if (!items || !items.length) return '';
    return items
      .map(it => `${dishName[it.dish_id] || it.dish_id} × ${it.quantity}`)
      .join(', ');
  };

  const load = useCallback(async (p) => {
    setLoading(true); setErr('');
    try {
      const res = await api.orders(ORDERS_PAGE, p * ORDERS_PAGE);
      setList(res || []);
      setPage(p);
    } catch (e) {
      setErr(e.message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { load(0); }, [load, refreshKey]);

  if (err) return <div className="error">Ошибка: {err}</div>;
  if (!list.length && !loading) return <em>Заказов пока нет</em>;

  const hasPrev = page > 0;
  const hasNext = list.length === ORDERS_PAGE;

  return (
    <>
      <ul>
        {list.map(o => {
          const itemsText = renderItems(o.items);
          const reasonText = translateReason(o.reason);
          const statusLabel = o.status === 'accepted' ? 'принят' : 'отклонён';
          return (
            <li key={o.id} className={o.status === 'accepted' ? 'order-accepted' : 'order-rejected'}>
              {new Date(o.created_at).toLocaleTimeString('ru-RU')} — #{o.id} — <strong>{statusLabel}</strong>
              {itemsText && <> — <em>{itemsText}</em></>}
              {reasonText && <> ({reasonText})</>}
            </li>
          );
        })}
      </ul>
      <div className="pager">
        <button disabled={!hasPrev || loading} onClick={() => load(page - 1)}>← Назад</button>
        <span>стр. {page + 1}{loading ? ' …' : ''}</span>
        <button disabled={!hasNext || loading} onClick={() => load(page + 1)}>Вперёд →</button>
      </div>
    </>
  );
}

function OrderForm({ onDone, onError }) {
  const [dishes, setDishes] = useState([]);
  const [items, setItems] = useState([]);
  const [result, setResult] = useState(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => { api.dishes().then(setDishes).catch(e => onError?.(e.message)); }, []);

  const addDish = (id) => {
    setItems(prev => {
      const ex = prev.find(i => i.dish_id === id);
      if (ex) return prev.map(i => i.dish_id === id ? { ...i, quantity: i.quantity + 1 } : i);
      return [...prev, { dish_id: id, quantity: 1 }];
    });
  };
  const clear = () => { setItems([]); setResult(null); };

  const submit = async () => {
    if (!items.length || busy) return;
    setBusy(true);
    try {
      const res = await api.placeOrder(items);
      setResult(res);
      onDone?.();
    } catch (e) { onError?.(e.message); }
    finally { setBusy(false); }
  };

  return (
    <div className="order-form">
      <div className="dishes">
        {dishes.map(d => (
          <button key={d.id} className="dish-btn" onClick={() => addDish(d.id)}>+ {d.name}</button>
        ))}
      </div>
      {items.length > 0 && (
        <div className="cart">
          {items.map(i => (
            <span key={i.dish_id} className="cart-item">
              {dishes.find(d => d.id === i.dish_id)?.name} × {i.quantity}
            </span>
          ))}
          <button className="primary" onClick={submit} disabled={busy}>{busy ? '…' : 'Оформить'}</button>
          <button onClick={clear}>Очистить</button>
        </div>
      )}
      {result && (
        <div className={`result ${result.ok ? 'ok' : 'err'}`}>
          {result.ok ? `Заказ #${result.order.id} принят` : `Отказ: ${result.order.reason}`}
        </div>
      )}
    </div>
  );
}

function SupplyForm({ onDone, onError }) {
  const [products, setProducts] = useState([]);
  const [supplier, setSupplier] = useState('');
  const [lines, setLines] = useState([{ product_id: '', quantity: 0 }]);
  const [msg, setMsg] = useState('');

  useEffect(() => { api.products().then(setProducts).catch(e => onError?.(e.message)); }, []);

  const update = (idx, patch) => setLines(prev => prev.map((l, i) => i === idx ? { ...l, ...patch } : l));

  const submit = async () => {
    const clean = lines.filter(l => l.product_id && l.quantity > 0);
    if (!supplier || !clean.length) { setMsg('Заполните поставщика и хотя бы одну строку'); return; }
    try {
      await api.addSupply(supplier, clean);
      setMsg('Поставка принята');
      setLines([{ product_id: '', quantity: 0 }]);
      setSupplier('');
      onDone?.();
    } catch (e) { setMsg('Ошибка: ' + e.message); onError?.(e.message); }
  };

  return (
    <div className="supply-form">
      <input placeholder="Поставщик" value={supplier} onChange={e => setSupplier(e.target.value)} />
      {lines.map((l, i) => (
        <div key={i} className="line">
          <select value={l.product_id} onChange={e => update(i, { product_id: e.target.value })}>
            <option value="">— продукт —</option>
            {products.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
          <input type="number" min="0" step="0.01" value={l.quantity}
                 onChange={e => update(i, { quantity: parseFloat(e.target.value) || 0 })} />
          <button onClick={() => setLines(prev => prev.filter((_, j) => j !== i))}>×</button>
        </div>
      ))}
      <button onClick={() => setLines(prev => [...prev, { product_id: '', quantity: 0 }])}>+ строка</button>
      <button className="primary" onClick={submit}>Принять</button>
      {msg && <div className="result">{msg}</div>}
    </div>
  );
}

function Toast({ message, kind = 'info', onClose }) {
  useEffect(() => { const t = setTimeout(onClose, 4000); return () => clearTimeout(t); }, []);
  return <div className={`toast toast--${kind}`}>{message}</div>;
}

/* Dashboard */
function Dashboard({ session, onLogout }) {
  const [stock, setStock] = useState([]);
  const [stoplist, setStoplist] = useState([]);
  const [hot, setHot] = useState([]);
  const [forecast, setForecast] = useState([]);
  const [analytics, setAnalytics] = useState(null);
  const [audit, setAudit] = useState([]);
  const [ordersRefresh, setOrdersRefresh] = useState(0);
  const [online, setOnline] = useState(false);
  const [loading, setLoading] = useState(true);
  const [toast, setToast] = useState(null);

  const showToast = (message, kind = 'info') => setToast({ message, kind });

  const reloadAll = useCallback(async () => {
    try {
      const [s, st, h, f, a] = await Promise.all([
        api.stock(), api.stoplist(), api.hot(),
        api.forecast(), api.analytics(),
      ]);
      setStock(s); setStoplist(st); setHot(h);
      setForecast(f); setAnalytics(a);

      if (session.role === 'admin') {
        api.audit().then(res => setAudit(res || [])).catch(() => {});
      }
    } catch (e) { console.error(e); }
    finally { setLoading(false); }
  }, [session.role]);

  useEffect(() => { reloadAll(); }, [reloadAll]);

  useWebSocket(
    (msg) => {
      if (msg.stock) setStock(msg.stock);
      if (msg.stoplist) setStoplist(msg.stoplist);
      if (msg.hot) setHot(msg.hot);
      if (msg.analytics) setAnalytics(msg.analytics);
      if (msg.event === 'order' || msg.event === 'supply' || msg.event === 'expired') {
        setOrdersRefresh(x => x + 1);
        if (session.role === 'admin') {
          api.audit().then(res => setAudit(res || [])).catch(() => {});
        }
      }
    },
    (isOnline) => setOnline(isOnline)
  );

  useEffect(() => {
    const t = setInterval(reloadAll, 15000);
    return () => clearInterval(t);
  }, [reloadAll]);

  if (loading) return <div className="skeleton">Загрузка…</div>;

  return (
    <div className="app">
      <header className="topbar">
        <h1>Мониторинг склада ресторана</h1>
        <div>
          <span className="user">{session.username} ({session.role})</span>
          <span className={`badge ${online ? 'badge--on' : 'badge--off'}`}>
            {online ? 'online' : 'offline'}
          </span>
          <button onClick={onLogout}>Выйти</button>
        </div>
      </header>

      <main className="grid">
        <section className="panel panel--wide">
          <h2>Остатки по продуктам</h2>
          <StockTable stock={stock} />
        </section>

        {(session.role === 'waiter' || session.role === 'admin' || session.role === 'manager') && (
          <section className="panel">
            <h2>Новый заказ</h2>
            <OrderForm onDone={() => {
              showToast('Заказ обработан', 'ok');
              setOrdersRefresh(x => x + 1);
              reloadAll();
            }}
            onError={(m) => showToast(m, 'err')}
          />
          </section>
        )}

        {(session.role === 'storekeeper' || session.role === 'admin' || session.role === 'manager') && (
          <section className="panel">
            <h2>Новая поставка</h2>
            <SupplyForm onDone={() => {
              showToast('Поставка принята', 'ok');
              reloadAll();
            }}
            onError={(m) => showToast(m, 'err')}
          />
          </section>
        )}

        <section className="panel">
          <h2>Стоп-лист</h2>
          <StopList items={stoplist} />
        </section>
        <section className="panel">
          <h2>Горячие предложения</h2>
          <HotOffers items={hot} />
        </section>
        <section className="panel">
          <h2>Прогноз стоп-листа</h2>
          <Forecast items={forecast} />
        </section>
        <section className="panel panel--wide">
          <h2>Аналитика списаний</h2>
          <Analytics data={analytics} />
        </section>
        <section className="panel panel--wide">
          <h2>Последние заказы</h2>
          <Orders refreshKey={ordersRefresh} />
        </section>
      </main>

      {session.role === 'admin' && (
        <section className="panel panel--wide">
          <h2>Аудит</h2>
          <Audit items={audit} />
        </section>
      )}

      {toast && <Toast message={toast.message} kind={toast.kind} onClose={() => setToast(null)} />}
    </div>
  );
}

/* App */
function App() {
  const [session, setSession] = useState(() => {
    const raw = localStorage.getItem('session');
    return raw ? JSON.parse(raw) : null;
  });

  const login = (s) => {
    setToken(s.token);
    localStorage.setItem('session', JSON.stringify(s));
    sessionStorage.removeItem('authReload');
    setSession(s);
  };

  const logout = () => {
    setToken('');
    localStorage.removeItem('session');
    setSession(null);
  };

  if (!session) return <Login onLogin={login} />;
  return <Dashboard session={session} onLogout={logout} />;
}

ReactDOM.createRoot(document.getElementById('root')).render(<App />);