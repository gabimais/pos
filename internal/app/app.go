package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gabimais/pos/internal/auth"
	"github.com/gabimais/pos/internal/database"
)

type Server struct {
	db     *sql.DB
	static fs.FS
	mux    *http.ServeMux
}

type User struct {
	ID       int64
	Name     string
	Username string
	Role     string
	RoleID   int64
}

func New(dbPath string, webFS embed.FS) (*Server, error) {
	db, err := database.Open(dbPath)
	if err != nil {
		return nil, err
	}
	s := &Server{db: db, mux: http.NewServeMux()}
	s.static, err = fs.Sub(webFS, "web")
	if err != nil {
		db.Close()
		return nil, err
	}
	s.routes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) requireRole(roles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			u := userFromContext(r)
			allowed := false
			for _, role := range roles {
				if u != nil && u.Role == role {
					allowed = true
				}
			}
			if !allowed {
				writeError(w, 403, "forbidden", "Você não tem permissão para esta operação.")
				return
			}
			next(w, r)
		}
	}
}

func (s *Server) routes() {
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(s.static))))
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /login", s.loginPage)
	s.mux.HandleFunc("POST /login", s.login)
	s.mux.HandleFunc("GET /configuracao-inicial", s.initialSetupPage)
	s.mux.HandleFunc("POST /configuracao-inicial", s.initialSetup)
	s.mux.HandleFunc("POST /logout", s.requireAuth(s.logout))
	s.mux.HandleFunc("GET /", s.requireAuth(s.dashboard))
	s.mux.HandleFunc("GET /frente-de-caixa", s.requireAuth(s.checkout))
	s.mux.HandleFunc("GET /produtos", s.requireAuth(s.products))
	s.mux.HandleFunc("GET /estoque", s.requireAuth(s.inventory))
	s.mux.HandleFunc("GET /vendas", s.requireAuth(s.sales))
	s.mux.HandleFunc("GET /caixa", s.requireAuth(s.registerPage))
	s.mux.HandleFunc("GET /relatorios", s.requireAuth(s.reports))

	s.mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.apiMe))
	s.mux.HandleFunc("GET /api/v1/products", s.requireAuth(s.apiProducts))
	s.mux.HandleFunc("POST /api/v1/products", s.requireAuth(s.requireRole("admin", "manager")(s.apiCreateProduct)))
	s.mux.HandleFunc("GET /api/v1/sales", s.requireAuth(s.apiSales))
	s.mux.HandleFunc("POST /api/v1/sales", s.requireAuth(s.apiCreateSale))
	s.mux.HandleFunc("POST /api/v1/sales/{id}/hold", s.requireAuth(s.apiHoldSale))
	s.mux.HandleFunc("POST /api/v1/sales/{id}/resume", s.requireAuth(s.apiResumeSale))
	s.mux.HandleFunc("POST /api/v1/sales/{id}/complete", s.requireAuth(s.apiCompleteSale))
	s.mux.HandleFunc("POST /api/v1/sales/{id}/cancel", s.requireAuth(s.requireRole("admin", "manager")(s.apiCancelSale)))
	s.mux.HandleFunc("GET /api/v1/inventory/movements", s.requireAuth(s.apiStockMovements))
	s.mux.HandleFunc("POST /api/v1/inventory/adjustments", s.requireAuth(s.requireRole("admin", "manager")(s.apiAdjustStock)))
	s.mux.HandleFunc("POST /api/v1/auth/login", s.apiLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.requireAuth(s.apiLogout))
	s.mux.HandleFunc("GET /api/v1/registers/current", s.requireAuth(s.apiCurrentRegister))
	s.mux.HandleFunc("POST /api/v1/registers/open", s.requireAuth(s.apiOpenRegister))
	s.mux.HandleFunc("POST /api/v1/registers/close", s.requireAuth(s.apiCloseRegister))
	s.mux.HandleFunc("GET /api/v1/exports/products.csv", s.requireAuth(s.exportProductsCSV))
	s.mux.HandleFunc("GET /api/v1/exports/sales.csv", s.requireAuth(s.exportSalesCSV))
	s.mux.HandleFunc("GET /api/v1/exports/backup.db", s.requireAuth(s.requireRole("admin")(s.backupDatabase)))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := database.Health(s.db); err != nil {
		http.Error(w, "Banco de dados indisponível", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"status":"ok"}`)
}

func page(w http.ResponseWriter, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s — MERIDIAN POS</title><link rel="stylesheet" href="/static/styles.css"></head><body>%s<script type="module" src="/static/app.js"></script></body></html>`, title, body)
}

func (s *Server) initialSetupPage(w http.ResponseWriter, r *http.Request) {
	var count int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	if count > 0 {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	page(w, "Configuração inicial", `<main class="auth-shell"><section class="auth-card"><div class="brand">MERIDIAN</div><h1>Configuração inicial</h1><p>Crie o primeiro administrador. Não existem credenciais padrão.</p><form method="post" class="form-grid"><label>Nome<input name="name" required autocomplete="name"></label><label>Usuário<input name="username" required autocomplete="username"></label><label>Senha<input type="password" name="password" required minlength="12" autocomplete="new-password"></label><button class="button primary" type="submit">Criar administrador</button></form></section></main>`)
}

func (s *Server) initialSetup(w http.ResponseWriter, r *http.Request) {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count > 0 {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		writeError(w, 400, "invalid_request", "Dados inválidos.")
		return
	}
	name, username, password := strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("username")), r.FormValue("password")
	if name == "" || username == "" || len(password) < 12 {
		page(w, "Configuração inicial", `<main class="auth-shell"><section class="auth-card"><h1>Dados incompletos</h1><p>Informe nome, usuário e uma senha com pelo menos 12 caracteres.</p><a class="button" href="/configuracao-inicial">Voltar</a></section></main>`)
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível criar o administrador.")
		return
	}
	if _, err := s.db.Exec(`INSERT INTO users(name,username,password_hash,role_id) VALUES(?,?,?,1)`, name, username, hash); err != nil {
		writeError(w, 400, "invalid_request", "Não foi possível criar o usuário.")
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	var count int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	if count == 0 {
		http.Redirect(w, r, "/configuracao-inicial", http.StatusSeeOther)
		return
	}
	page(w, "Entrar", `<main class="auth-shell"><section class="auth-card"><div class="brand">MERIDIAN</div><h1>Entrar no sistema</h1><form method="post" class="form-grid"><label>Usuário<input name="username" required autocomplete="username"></label><label>Senha<input type="password" name="password" required autocomplete="current-password"></label><button class="button primary" type="submit">Entrar</button></form></section></main>`)
}

func (s *Server) createSession(w http.ResponseWriter, u *User) error {
	token, err := randomToken(32)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO sessions(id,user_id,expires_at) VALUES(?,?,datetime('now', '+12 hours'))`, token, u.ID)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: "meridian_session", Value: token, Path: "/", HttpOnly: true, Secure: rSecure(), SameSite: http.SameSiteLaxMode, MaxAge: 12 * 60 * 60})
	return nil
}

func rSecure() bool { return false }

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeError(w, 400, "invalid_request", "Dados inválidos.")
		return
	}
	u, err := s.authenticate(r.FormValue("username"), r.FormValue("password"))
	if err != nil {
		page(w, "Entrar", `<main class="auth-shell"><section class="auth-card"><h1>Não foi possível entrar</h1><p>Usuário ou senha inválidos.</p><a class="button" href="/login">Tentar novamente</a></section></main>`)
		return
	}
	if err := s.createSession(w, u); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível iniciar a sessão.")
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) authenticate(username, password string) (*User, error) {
	var u User
	var hash string
	err := s.db.QueryRow(`SELECT u.id,u.name,u.username,u.password_hash,r.name,u.role_id FROM users u JOIN roles r ON r.id=u.role_id WHERE u.username=? AND u.active=1`, strings.TrimSpace(username)).
		Scan(&u.ID, &u.Name, &u.Username, &hash, &u.Role, &u.RoleID)
	if err != nil {
		return nil, err
	}
	ok, err := auth.VerifyPassword(password, hash)
	if err != nil || !ok {
		return nil, fmt.Errorf("invalid credentials")
	}
	return &u, nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	cookie, _ := r.Cookie("meridian_session")
	if cookie != nil {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE id=?`, cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "meridian_session", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func layout(u *User, active, title, body string) string {
	return fmt.Sprintf(`<header class="topbar"><a class="brand" href="/">MERIDIAN</a><span class="user-context">%s · %s</span><form method="post" action="/logout"><button class="link-button" type="submit">Sair</button></form></header><nav class="nav"><a class="%s" href="/">Painel</a><a href="/frente-de-caixa">Frente de Caixa</a><a href="/produtos">Produtos</a><a href="/estoque">Estoque</a><a href="/vendas">Vendas</a><a href="/caixa">Caixa</a><a href="/relatorios">Relatórios</a></nav><main class="main"><div class="page-header"><h1>%s</h1></div>%s</main>`,
		u.Name, portugueseRole(u.Role), active, title, body)
}

func portugueseRole(role string) string {
	switch role {
	case "admin":
		return "Administrador"
	case "manager":
		return "Gerente"
	default:
		return "Operador"
	}
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	var salesCount int
	var salesCents int64
	_ = s.db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(total_cents),0) FROM sales WHERE status='completed' AND date(completed_at)>=date('now')`).Scan(&salesCount, &salesCents)
	var average int64
	if salesCount > 0 {
		average = salesCents / int64(salesCount)
	}
	var lowCount int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM products WHERE active=1 AND stock_milli<=min_stock_milli`).Scan(&lowCount)
	rows, _ := s.db.Query(`SELECT sale_number,total_cents,COALESCE(completed_at,created_at) FROM sales WHERE status='completed' ORDER BY created_at DESC LIMIT 8`)
	var recent strings.Builder
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var number, created string
			var cents int64
			_ = rows.Scan(&number, &cents, &created)
			fmt.Fprintf(&recent, `<tr><td>%s</td><td class="money">%s</td><td>%s</td></tr>`, number, currency(cents), created[:10])
		}
	}
	body := fmt.Sprintf(`<section class="metric-grid"><article class="metric"><span>Vendas hoje</span><strong class="money">%s</strong></article><article class="metric"><span>Transações</span><strong>%d</strong></article><article class="metric"><span>Ticket médio</span><strong class="money">%s</strong></article><article class="metric"><span>Estoque baixo</span><strong>%d</strong></article></section><section class="panel"><h2>Vendas recentes</h2><table><thead><tr><th>Venda</th><th>Total</th><th>Data</th></tr></thead><tbody>%s</tbody></table></section>`, currency(salesCents), salesCount, currency(average), lowCount, recent.String())
	page(w, "Painel", layout(u, "active", "Painel", body))
}

func currency(cents int64) string {
	negative := cents < 0
	if negative {
		cents = -cents
	}
	reais := cents / 100
	centavos := cents % 100
	value := strconv.FormatInt(reais, 10)
	for i := len(value) - 3; i > 0; i -= 3 {
		value = value[:i] + "." + value[i:]
	}
	prefix := "R$ "
	if negative {
		prefix += "-"
	}
	return fmt.Sprintf("%s%s,%02d", prefix, value, centavos)
}

func (s *Server) checkout(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	body := `<section class="checkout-grid"><div class="checkout-main"><form id="barcode-form" class="search-row"><label class="sr-only" for="product-query">Pesquisar produto ou código de barras</label><input id="product-query" autocomplete="off" placeholder="Nome, SKU ou código de barras (F2)"><button class="button primary" type="submit">Adicionar</button></form><div id="product-results" class="product-results"></div><div class="panel cart-panel"><table><thead><tr><th>Produto</th><th>Quantidade</th><th>Preço unitário</th><th>Total</th><th></th></tr></thead><tbody id="cart-body"><tr><td colspan="5" class="empty">Nenhum produto na venda.</td></tr></tbody></table></div></div><aside class="totals-panel"><h2>Venda em andamento</h2><div class="total-row"><span>Subtotal</span><strong id="subtotal">R$ 0,00</strong></div><div class="total-row"><span>Descontos</span><strong id="discount">R$ 0,00</strong></div><div class="total-row grand"><span>Total</span><strong id="grand-total">R$ 0,00</strong></div><button id="payment-button" class="button primary wide" type="button" disabled>Aguardando itens</button><button id="hold-button" class="button wide" type="button" disabled>Suspender venda (F8)</button></aside></section><dialog id="payment-dialog"><form method="dialog" id="payment-form"><h2>Pagamento</h2><label>Forma de pagamento<select id="payment-method"><option value="cash">Dinheiro</option><option value="debit">Cartão de débito</option><option value="credit">Cartão de crédito</option><option value="pix">PIX</option><option value="other">Outro</option></select></label><label id="received-label">Valor recebido<input id="received" type="text" inputmode="decimal"></label><label id="reference-label" hidden>Referência<input id="payment-reference"></label><div class="payment-total">Total: <strong id="payment-total">R$ 0,00</strong></div><div id="change">Troco: R$ 0,00</div><menu><button value="cancel" class="button">Cancelar</button><button id="complete-payment" value="default" class="button primary">Concluir venda</button></menu></form></dialog>`
	page(w, "Frente de Caixa", layout(u, "", "Frente de Caixa", body))
}

func (s *Server) products(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := s.db.Query(`SELECT id,sku,COALESCE(barcode,''),name,unit,price_cents,stock_milli,active FROM products WHERE (?='' OR name LIKE '%'||?||'%' OR sku LIKE '%'||?||'%' OR COALESCE(barcode,'') LIKE '%'||?||'%') ORDER BY name LIMIT 200`, query, query, query, query)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível consultar os produtos.")
		return
	}
	defer rows.Close()
	var out strings.Builder
	for rows.Next() {
		var id int64
		var sku, barcode, name, unit string
		var price, stock int64
		var active int
		if err := rows.Scan(&id, &sku, &barcode, &name, &unit, &price, &stock, &active); err != nil {
			continue
		}
		status := "Ativo"
		if active == 0 {
			status = "Arquivado"
		}
		fmt.Fprintf(&out, `<tr><td>%s</td><td><code>%s</code></td><td>%s</td><td>%s</td><td class="money">%s</td><td>%d</td><td>%s</td></tr>`, name, sku, barcode, unit, currency(price), stock/1000, status)
	}
	body := fmt.Sprintf(`<section class="toolbar"><form method="get" class="search-row"><input name="q" value="%s" placeholder="Pesquisar produtos"><button class="button">Pesquisar</button></form><button class="button primary" type="button" onclick="document.getElementById('product-dialog').showModal()">Novo produto</button></section><section class="panel"><table><thead><tr><th>Produto</th><th>SKU</th><th>Código de barras</th><th>Unidade</th><th>Preço</th><th>Estoque</th><th>Status</th></tr></thead><tbody>%s</tbody></table></section><dialog id="product-dialog"><form id="product-form"><h2>Novo produto</h2><div class="form-grid"><label>Nome<input name="name" required></label><label>SKU<input name="sku" required></label><label>Código de barras<input name="barcode"></label><label>Unidade<select name="unit"><option>UN</option><option>KG</option><option>G</option><option>L</option><option>ML</option><option>PACK</option><option>BOX</option></select></label><label>Preço (R$)<input name="price" required inputmode="decimal"></label><label>Estoque inicial<input name="stock" value="0" inputmode="decimal"></label></div><menu><button value="cancel" class="button" type="button" onclick="this.closest('dialog').close()">Cancelar</button><button class="button primary" type="submit">Salvar</button></menu></form></dialog>`, htmlEscape(query), out.String())
	page(w, "Produtos", layout(u, "", "Produtos", body))
}

func htmlEscape(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return replacer.Replace(value)
}

func (s *Server) inventory(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	rows, _ := s.db.Query(`SELECT m.id,p.name,m.quantity_milli,m.movement_type,m.reason,m.created_at FROM stock_movements m JOIN products p ON p.id=m.product_id ORDER BY m.created_at DESC,m.id DESC LIMIT 200`)
	var out strings.Builder
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name, kind, reason, created string
			var quantity int64
			_ = rows.Scan(&id, &name, &quantity, &kind, &reason, &created)
			fmt.Fprintf(&out, `<tr><td>%d</td><td>%s</td><td>%d</td><td>%s</td><td>%s</td><td>%s</td></tr>`, id, name, quantity/1000, kind, htmlEscape(reason), created)
		}
	}
	body := fmt.Sprintf(`<section class="panel"><h2>Movimentações de estoque</h2><table><thead><tr><th>Nº</th><th>Produto</th><th>Quantidade</th><th>Tipo</th><th>Motivo</th><th>Data</th></tr></thead><tbody>%s</tbody></table></section>`, out.String())
	page(w, "Estoque", layout(u, "", "Estoque", body))
}

func (s *Server) sales(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	rows, _ := s.db.Query(`SELECT id,sale_number,status,total_cents,created_at FROM sales ORDER BY created_at DESC LIMIT 200`)
	var out strings.Builder
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var number, status, created string
			var cents int64
			_ = rows.Scan(&id, &number, &status, &cents, &created)
			fmt.Fprintf(&out, `<tr><td>%s</td><td>%s</td><td class="money">%s</td><td>%s</td></tr>`, number, status, currency(cents), created)
		}
	}
	body := fmt.Sprintf(`<section class="panel"><table><thead><tr><th>Venda</th><th>Status</th><th>Total</th><th>Data</th></tr></thead><tbody>%s</tbody></table></section><p><a class="button" href="/api/v1/exports/sales.csv">Exportar vendas em CSV</a></p>`, out.String())
	page(w, "Vendas", layout(u, "", "Vendas", body))
}

func (s *Server) registerPage(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	var status, opened, registerName string
	var sessionID, opening int64
	err := s.db.QueryRow(`SELECT rs.id,r.name,rs.opening_cents,rs.opened_at,rs.status FROM register_sessions rs JOIN registers r ON r.id=rs.register_id WHERE rs.status='open' AND rs.cashier_id=? ORDER BY rs.id DESC LIMIT 1`, u.ID).Scan(&sessionID, &registerName, &opening, &opened, &status)
	body := `<section class="panel"><h2>Abertura de caixa</h2><form id="register-open-form" class="form-grid"><label>Caixa<input name="name" value="Caixa 1"></label><label>Saldo inicial (R$)<input name="opening" value="0,00"></label><button class="button primary" type="submit">Abrir caixa</button></form></section>`
	if err == nil {
		body = fmt.Sprintf(`<section class="panel"><h2>%s</h2><dl class="details"><dt>Status</dt><dd>Aberto</dd><dt>Saldo inicial</dt><dd class="money">%s</dd><dt>Abertura</dt><dd>%s</dd></dl><button id="register-close" class="button" data-session="%d">Fechar caixa</button></section>`, htmlEscape(registerName), currency(opening), opened, sessionID)
	}
	page(w, "Caixa", layout(u, "", "Caixa", body))
}

func (s *Server) reports(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	var completed, cents int64
	_ = s.db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(total_cents),0) FROM sales WHERE status='completed'`).Scan(&completed, &cents)
	body := fmt.Sprintf(`<section class="metric-grid"><article class="metric"><span>Vendas finalizadas</span><strong>%d</strong></article><article class="metric"><span>Total vendido</span><strong class="money">%s</strong></article></section><section class="panel"><h2>Exportações</h2><p><a class="button" href="/api/v1/exports/sales.csv">Exportar vendas em CSV</a> <a class="button" href="/api/v1/exports/products.csv">Exportar produtos em CSV</a></p></section>`, completed, currency(cents))
	page(w, "Relatórios", layout(u, "", "Relatórios", body))
}

func (s *Server) apiMe(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	writeJSON(w, 200, map[string]any{"id": u.ID, "name": u.Name, "username": u.Username, "role": u.Role})
}

func (s *Server) apiLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, "invalid_request", "Corpo da requisição inválido.")
		return
	}
	u, err := s.authenticate(body.Username, body.Password)
	if err != nil {
		writeError(w, 401, "unauthenticated", "Usuário ou senha inválidos.")
		return
	}
	if err := s.createSession(w, u); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível iniciar a sessão.")
		return
	}
	writeJSON(w, 200, map[string]any{"id": u.ID, "name": u.Name, "role": u.Role})
}

func (s *Server) apiLogout(w http.ResponseWriter, r *http.Request) {
	cookie, _ := r.Cookie("meridian_session")
	if cookie != nil {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE id=?`, cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "meridian_session", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func parseCommaDecimal(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if strings.Contains(value, ",") {
		value = strings.ReplaceAll(value, ".", "")
		value = strings.ReplaceAll(value, ",", ".")
	}
	var whole, fraction int64
	parts := strings.SplitN(value, ".", 2)
	if parts[0] == "" {
		parts[0] = "0"
	}
	n, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, err
	}
	whole = n
	if len(parts) == 2 {
		fractionText := parts[1]
		if len(fractionText) > 2 {
			fractionText = fractionText[:2]
		}
		for len(fractionText) < 2 {
			fractionText += "0"
		}
		f, err := strconv.ParseInt(fractionText, 10, 64)
		if err != nil {
			return 0, err
		}
		fraction = f
	}
	if whole < 0 {
		return 0, fmt.Errorf("valor negativo")
	}
	return whole*100 + fraction, nil
}

func (s *Server) apiProducts(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := s.db.Query(`SELECT id,sku,COALESCE(barcode,''),name,unit,price_cents,stock_milli,active FROM products WHERE active=1 AND (?='' OR name LIKE '%'||?||'%' OR sku LIKE '%'||?||'%' OR barcode LIKE '%'||?||'%') ORDER BY name LIMIT 100`, query, query, query, query)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível consultar os produtos.")
		return
	}
	defer rows.Close()
	type item struct {
		ID         int64  `json:"id"`
		SKU        string `json:"sku"`
		Barcode    string `json:"barcode"`
		Name       string `json:"name"`
		Unit       string `json:"unit"`
		PriceCents int64  `json:"price_cents"`
		StockMilli int64  `json:"stock_milli"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var v item
		var active int
		if err := rows.Scan(&v.ID, &v.SKU, &v.Barcode, &v.Name, &v.Unit, &v.PriceCents, &v.StockMilli, &active); err == nil {
			items = append(items, v)
		}
	}
	writeJSON(w, 200, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) apiCreateProduct(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SKU     string `json:"sku"`
		Barcode string `json:"barcode"`
		Name    string `json:"name"`
		Unit    string `json:"unit"`
		Price   string `json:"price"`
		Stock   string `json:"stock"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, "invalid_request", "Dados do produto inválidos.")
		return
	}
	body.SKU = strings.TrimSpace(body.SKU)
	body.Name = strings.TrimSpace(body.Name)
	if body.SKU == "" || body.Name == "" {
		writeError(w, 422, "validation_error", "SKU e nome são obrigatórios.")
		return
	}
	if body.Unit == "" {
		body.Unit = "UN"
	}
	price, err := parseCommaDecimal(body.Price)
	if err != nil || price < 0 {
		writeError(w, 422, "validation_error", "Preço inválido.")
		return
	}
	stock, err := parseCommaDecimal(body.Stock)
	if err != nil {
		stock = 0
	}
	stockMilli := stock * 10
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível salvar.")
		return
	}
	res, err := tx.Exec(`INSERT INTO products(sku,barcode,name,unit,price_cents,stock_milli) VALUES(?,?,?,?,?,?)`, body.SKU, nullString(body.Barcode), body.Name, body.Unit, price, stockMilli)
	if err != nil {
		tx.Rollback()
		writeError(w, 422, "validation_error", "SKU ou código de barras já existente.")
		return
	}
	id, _ := res.LastInsertId()
	u := userFromContext(r)
	if stockMilli != 0 {
		_, _ = tx.Exec(`INSERT INTO stock_movements(product_id,quantity_milli,movement_type,reference,reason,created_by) VALUES(?,?,?,?,?,?)`, id, stockMilli, "entry", "Cadastro", "Estoque inicial", u.ID)
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir o cadastro.")
		return
	}
	writeJSON(w, 201, map[string]any{"id": id, "sku": body.SKU, "name": body.Name})
}

func nullString(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}

func (s *Server) apiHoldSale(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "invalid_request", "Identificador inválido.")
		return
	}
	res, err := s.db.Exec(`UPDATE sales SET status='held',updated_at=datetime('now') WHERE id=? AND status='draft'`, id)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível suspender.")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, 409, "invalid_state", "Venda não pode ser suspensa.")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) apiResumeSale(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "invalid_request", "Identificador inválido.")
		return
	}
	res, err := s.db.Exec(`UPDATE sales SET status='draft',updated_at=datetime('now') WHERE id=? AND status='held'`, id)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível retomar.")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, 409, "invalid_state", "Venda não pode ser retomada.")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) apiSales(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT id,sale_number,status,total_cents,created_at FROM sales ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível consultar as vendas.")
		return
	}
	defer rows.Close()
	type sale struct {
		ID         int64  `json:"id"`
		Number     string `json:"sale_number"`
		Status     string `json:"status"`
		TotalCents int64  `json:"total_cents"`
		CreatedAt  string `json:"created_at"`
	}
	items := make([]sale, 0)
	for rows.Next() {
		var v sale
		if err := rows.Scan(&v.ID, &v.Number, &v.Status, &v.TotalCents, &v.CreatedAt); err == nil {
			items = append(items, v)
		}
	}
	writeJSON(w, 200, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) apiCreateSale(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []struct {
			ProductID     int64 `json:"product_id"`
			QuantityMilli int64 `json:"quantity_milli"`
			DiscountCents int64 `json:"discount_cents"`
		} `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, "invalid_request", "Dados da venda inválidos.")
		return
	}
	if len(body.Items) == 0 {
		writeError(w, 422, "validation_error", "A venda deve possuir pelo menos um produto.")
		return
	}
	u := userFromContext(r)
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível iniciar a venda.")
		return
	}
	var registerSessionID sql.NullInt64
	_ = tx.QueryRow(`SELECT id FROM register_sessions WHERE cashier_id=? AND status='open' ORDER BY id DESC LIMIT 1`, u.ID).Scan(&registerSessionID)
	suffix, _ := randomToken(4)
	number := "V-" + time.Now().Format("20060102-150405") + "-" + suffix[:6]
	res, err := tx.Exec(`INSERT INTO sales(sale_number,register_session_id,cashier_id,status) VALUES(?,?,?, 'draft')`, number, registerSessionID, u.ID)
	if err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível criar a venda.")
		return
	}
	saleID, _ := res.LastInsertId()
	var subtotal int64
	for _, input := range body.Items {
		if input.QuantityMilli <= 0 {
			tx.Rollback()
			writeError(w, 422, "validation_error", "Quantidade inválida.")
			return
		}
		var name, sku string
		var price int64
		err := tx.QueryRow(`SELECT name,sku,price_cents FROM products WHERE id=? AND active=1`, input.ProductID).Scan(&name, &sku, &price)
		if err != nil {
			tx.Rollback()
			writeError(w, 422, "invalid_product", "Produto inválido.")
			return
		}
		lineBefore := price * input.QuantityMilli / 1000
		lineTotal := lineBefore - input.DiscountCents
		if lineTotal < 0 {
			lineTotal = 0
		}
		if _, err := tx.Exec(`INSERT INTO sale_items(sale_id,product_id,product_name,sku,quantity_milli,unit_price_cents,discount_cents,line_total_cents) VALUES(?,?,?,?,?,?,?,?)`,
			saleID, input.ProductID, name, sku, input.QuantityMilli, price, input.DiscountCents, lineTotal); err != nil {
			tx.Rollback()
			writeError(w, 500, "internal_error", "Não foi possível adicionar o item.")
			return
		}
		subtotal += lineBefore
	}
	totalDiscount := int64(0)
	_ = tx.QueryRow(`SELECT COALESCE(SUM(discount_cents),0) FROM sale_items WHERE sale_id=?`, saleID).Scan(&totalDiscount)
	total := subtotal - totalDiscount
	if total < 0 {
		total = 0
	}
	if _, err := tx.Exec(`UPDATE sales SET subtotal_cents=?,discount_cents=?,total_cents=?,updated_at=datetime('now') WHERE id=?`, subtotal, totalDiscount, total, saleID); err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível calcular a venda.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir a venda.")
		return
	}
	writeJSON(w, 201, map[string]any{"id": saleID, "sale_number": number, "status": "draft", "subtotal_cents": subtotal, "discount_cents": totalDiscount, "total_cents": total})
}

func (s *Server) apiCompleteSale(w http.ResponseWriter, r *http.Request) {
	saleID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "invalid_request", "Identificador de venda inválido.")
		return
	}
	var body struct {
		Method      string `json:"method"`
		AmountCents int64  `json:"amount_cents"`
		Reference   string `json:"reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, "invalid_request", "Dados de pagamento inválidos.")
		return
	}
	validMethod := body.Method == "cash" || body.Method == "debit" || body.Method == "credit" || body.Method == "pix" || body.Method == "other"
	if !validMethod {
		writeError(w, 422, "validation_error", "Forma de pagamento inválida.")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível processar o pagamento.")
		return
	}
	var status string
	var total, cashierID int64
	err = tx.QueryRow(`SELECT status,total_cents,cashier_id FROM sales WHERE id=?`, saleID).Scan(&status, &total, &cashierID)
	if err == sql.ErrNoRows {
		tx.Rollback()
		writeError(w, 404, "not_found", "Venda não encontrada.")
		return
	}
	if status == "completed" {
		tx.Rollback()
		writeJSON(w, 200, map[string]any{"ok": true, "already_completed": true, "id": saleID})
		return
	}
	if status != "draft" {
		tx.Rollback()
		writeError(w, 409, "invalid_state", "A venda não pode ser finalizada neste estado.")
		return
	}
	if body.AmountCents < total {
		tx.Rollback()
		writeError(w, 422, "insufficient_payment", "O valor pago é inferior ao total.")
		return
	}
	change := int64(0)
	if body.Method == "cash" {
		change = body.AmountCents - total
	}
	if _, err := tx.Exec(`INSERT INTO payments(sale_id,method,amount_cents,reference) VALUES(?,?,?,?)`, saleID, body.Method, body.AmountCents, body.Reference); err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível registrar o pagamento.")
		return
	}
	rows, err := tx.Query(`SELECT product_id,quantity_milli FROM sale_items WHERE sale_id=?`, saleID)
	if err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível consultar os itens.")
		return
	}
	type stockItem struct{ productID, quantity int64 }
	items := make([]stockItem, 0)
	for rows.Next() {
		var v stockItem
		_ = rows.Scan(&v.productID, &v.quantity)
		items = append(items, v)
	}
	rows.Close()
	u := userFromContext(r)
	for _, item := range items {
		var stock int64
		if err := tx.QueryRow(`SELECT stock_milli FROM products WHERE id=?`, item.productID).Scan(&stock); err != nil {
			tx.Rollback()
			writeError(w, 500, "internal_error", "Não foi possível consultar o estoque.")
			return
		}
		if stock < item.quantity {
			tx.Rollback()
			writeError(w, 422, "insufficient_stock", "Estoque insuficiente para concluir a venda.")
			return
		}
		if _, err := tx.Exec(`UPDATE products SET stock_milli=stock_milli-?,updated_at=datetime('now') WHERE id=?`, item.quantity, item.productID); err != nil {
			tx.Rollback()
			writeError(w, 500, "internal_error", "Não foi possível atualizar o estoque.")
			return
		}
		if _, err := tx.Exec(`INSERT INTO stock_movements(product_id,quantity_milli,movement_type,reference,reason,created_by) VALUES(?,?,?,?,?,?)`, item.productID, -item.quantity, "sale", fmt.Sprintf("Venda %d", saleID), "Venda concluída", u.ID); err != nil {
			tx.Rollback()
			writeError(w, 500, "internal_error", "Não foi possível registrar a movimentação.")
			return
		}
	}
	if _, err := tx.Exec(`UPDATE sales SET status='completed',amount_received_cents=?,change_cents=?,completed_at=datetime('now'),updated_at=datetime('now') WHERE id=?`, body.AmountCents, change, saleID); err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível finalizar a venda.")
		return
	}
	_, _ = tx.Exec(`INSERT INTO audit_logs(user_id,action,entity_type,entity_id,details,ip_address) VALUES(?,?,?,?,?,?)`, u.ID, "sale.completed", "sale", strconv.FormatInt(saleID, 10), "Venda concluída", r.RemoteAddr)
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir a venda.")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "id": saleID, "status": "completed", "change_cents": change})
}

func (s *Server) apiCancelSale(w http.ResponseWriter, r *http.Request) {
	saleID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "invalid_request", "Identificador inválido.")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if strings.TrimSpace(body.Reason) == "" {
		writeError(w, 422, "validation_error", "Informe o motivo do cancelamento.")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível cancelar.")
		return
	}
	var status string
	if err := tx.QueryRow(`SELECT status FROM sales WHERE id=?`, saleID).Scan(&status); err != nil {
		tx.Rollback()
		writeError(w, 404, "not_found", "Venda não encontrada.")
		return
	}
	if status == "cancelled" {
		tx.Rollback()
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if status != "completed" && status != "draft" {
		tx.Rollback()
		writeError(w, 409, "invalid_state", "Venda não pode ser cancelada.")
		return
	}
	u := userFromContext(r)
	if status == "completed" {
		rows, _ := tx.Query(`SELECT product_id,quantity_milli FROM sale_items WHERE sale_id=?`, saleID)
		type item struct{ id, quantity int64 }
		items := make([]item, 0)
		if rows != nil {
			for rows.Next() {
				var v item
				_ = rows.Scan(&v.id, &v.quantity)
				items = append(items, v)
			}
			rows.Close()
		}
		for _, v := range items {
			_, _ = tx.Exec(`UPDATE products SET stock_milli=stock_milli+?,updated_at=datetime('now') WHERE id=?`, v.quantity, v.id)
			_, _ = tx.Exec(`INSERT INTO stock_movements(product_id,quantity_milli,movement_type,reference,reason,created_by) VALUES(?,?,?,?,?,?)`, v.id, v.quantity, "cancellation", fmt.Sprintf("Venda %d", saleID), body.Reason, u.ID)
		}
	}
	if _, err := tx.Exec(`UPDATE sales SET status='cancelled',cancellation_reason=?,cancelled_by=?,cancelled_at=datetime('now'),updated_at=datetime('now') WHERE id=?`, body.Reason, u.ID, saleID); err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível cancelar.")
		return
	}
	_, _ = tx.Exec(`INSERT INTO audit_logs(user_id,action,entity_type,entity_id,details,ip_address) VALUES(?,?,?,?,?,?)`, u.ID, "sale.cancelled", "sale", strconv.FormatInt(saleID, 10), body.Reason, r.RemoteAddr)
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir o cancelamento.")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) apiStockMovements(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT m.id,m.product_id,p.name,m.quantity_milli,m.movement_type,m.reference,m.reason,m.created_at FROM stock_movements m JOIN products p ON p.id=m.product_id ORDER BY m.created_at DESC,m.id DESC LIMIT 200`)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível consultar o estoque.")
		return
	}
	defer rows.Close()
	type movement struct {
		ID            int64  `json:"id"`
		ProductID     int64  `json:"product_id"`
		ProductName   string `json:"product_name"`
		QuantityMilli int64  `json:"quantity_milli"`
		Type          string `json:"type"`
		Reference     string `json:"reference"`
		Reason        string `json:"reason"`
		CreatedAt     string `json:"created_at"`
	}
	items := make([]movement, 0)
	for rows.Next() {
		var v movement
		if err := rows.Scan(&v.ID, &v.ProductID, &v.ProductName, &v.QuantityMilli, &v.Type, &v.Reference, &v.Reason, &v.CreatedAt); err == nil {
			items = append(items, v)
		}
	}
	writeJSON(w, 200, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) apiAdjustStock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProductID     int64  `json:"product_id"`
		QuantityMilli int64  `json:"quantity_milli"`
		Reason        string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ProductID <= 0 || body.QuantityMilli == 0 || strings.TrimSpace(body.Reason) == "" {
		writeError(w, 422, "validation_error", "Dados da ajuste inválidos.")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível ajustar.")
		return
	}
	var stock int64
	if err := tx.QueryRow(`SELECT stock_milli FROM products WHERE id=?`, body.ProductID).Scan(&stock); err != nil {
		tx.Rollback()
		writeError(w, 404, "not_found", "Produto não encontrado.")
		return
	}
	if stock+body.QuantityMilli < 0 {
		tx.Rollback()
		writeError(w, 422, "insufficient_stock", "Ajuste deixaria estoque negativo.")
		return
	}
	u := userFromContext(r)
	if _, err := tx.Exec(`UPDATE products SET stock_milli=stock_milli+?,updated_at=datetime('now') WHERE id=?`, body.QuantityMilli, body.ProductID); err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível ajustar.")
		return
	}
	if _, err := tx.Exec(`INSERT INTO stock_movements(product_id,quantity_milli,movement_type,reference,reason,created_by) VALUES(?,?,?,?,?,?)`, body.ProductID, body.QuantityMilli, "adjustment", "Ajuste manual", body.Reason, u.ID); err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível registrar.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir.")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) apiCurrentRegister(w http.ResponseWriter, r *http.Request) {
	u := userFromContext(r)
	var id, opening int64
	var name, opened string
	err := s.db.QueryRow(`SELECT rs.id,r.name,rs.opening_cents,rs.opened_at FROM register_sessions rs JOIN registers r ON r.id=rs.register_id WHERE rs.status='open' AND rs.cashier_id=? ORDER BY rs.id DESC LIMIT 1`, u.ID).Scan(&id, &name, &opening, &opened)
	if err == sql.ErrNoRows {
		writeJSON(w, 200, map[string]any{"open": false})
		return
	}
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível consultar o caixa.")
		return
	}
	writeJSON(w, 200, map[string]any{"open": true, "id": id, "name": name, "opening_cents": opening, "opened_at": opened})
}

func (s *Server) apiOpenRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name         string `json:"name"`
		OpeningCents int64  `json:"opening_cents"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" || body.OpeningCents < 0 {
		writeError(w, 422, "validation_error", "Dados de abertura inválidos.")
		return
	}
	u := userFromContext(r)
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível abrir o caixa.")
		return
	}
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM register_sessions WHERE cashier_id=? AND status='open'`, u.ID).Scan(&count); err == nil && count > 0 {
		tx.Rollback()
		writeError(w, 409, "register_open", "Já existe um caixa aberto para este operador.")
		return
	}
	res, err := tx.Exec(`INSERT OR IGNORE INTO registers(name,active) VALUES(?,1)`, strings.TrimSpace(body.Name))
	if err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível cadastrar o caixa.")
		return
	}
	registerID, _ := res.LastInsertId()
	if registerID == 0 {
		_ = tx.QueryRow(`SELECT id FROM registers WHERE name=?`, strings.TrimSpace(body.Name)).Scan(&registerID)
	}
	sessionRes, err := tx.Exec(`INSERT INTO register_sessions(register_id,cashier_id,opening_cents,status) VALUES(?,?,?, 'open')`, registerID, u.ID, body.OpeningCents)
	if err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível abrir o caixa.")
		return
	}
	sessionID, _ := sessionRes.LastInsertId()
	_, _ = tx.Exec(`INSERT INTO cash_movements(register_session_id,type,amount_cents,reference,created_by) VALUES(?,?,?,?,?)`, sessionID, "opening", body.OpeningCents, "Abertura de caixa", u.ID)
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir a abertura.")
		return
	}
	writeJSON(w, 201, map[string]any{"id": sessionID, "open": true})
}

func (s *Server) apiCloseRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ActualCents int64 `json:"actual_cents"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ActualCents < 0 {
		writeError(w, 422, "validation_error", "Valor contado inválido.")
		return
	}
	u := userFromContext(r)
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível fechar o caixa.")
		return
	}
	var id, opening int64
	err = tx.QueryRow(`SELECT id,opening_cents FROM register_sessions WHERE cashier_id=? AND status='open' ORDER BY id DESC LIMIT 1`, u.ID).Scan(&id, &opening)
	if err == sql.ErrNoRows {
		tx.Rollback()
		writeError(w, 409, "register_closed", "Não existe caixa aberto.")
		return
	}
	var salesCash int64
	_ = tx.QueryRow(`SELECT COALESCE(SUM(p.amount_cents),0) FROM payments p JOIN sales s ON s.id=p.sale_id WHERE s.register_session_id=? AND p.method='cash' AND s.status='completed'`, id).Scan(&salesCash)
	var movements int64
	_ = tx.QueryRow(`SELECT COALESCE(SUM(CASE WHEN type='sale' THEN amount_cents WHEN type='addition' THEN amount_cents WHEN type='withdrawal' THEN -amount_cents ELSE 0 END),0) FROM cash_movements WHERE register_session_id=?`, id).Scan(&movements)
	expected := opening + salesCash + movements
	discrepancy := body.ActualCents - expected
	if _, err := tx.Exec(`UPDATE register_sessions SET closing_cents=?,actual_cents=?,discrepancy_cents=?,status='closed',closed_at=datetime('now') WHERE id=?`, expected, body.ActualCents, discrepancy, id); err != nil {
		tx.Rollback()
		writeError(w, 500, "internal_error", "Não foi possível fechar o caixa.")
		return
	}
	_, _ = tx.Exec(`INSERT INTO cash_movements(register_session_id,type,amount_cents,reference,created_by) VALUES(?,?,?,?,?)`, id, "closing", body.ActualCents, "Fechamento de caixa", u.ID)
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir o fechamento.")
		return
	}
	writeJSON(w, 200, map[string]any{"expected_cents": expected, "actual_cents": body.ActualCents, "discrepancy_cents": discrepancy})
}

func (s *Server) backupDatabase(w http.ResponseWriter, r *http.Request) {
	dir := "data/backups"
	if err := os.MkdirAll(dir, 0750); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível preparar o backup.")
		return
	}
	name := "meridian-" + time.Now().UTC().Format("20060102-150405") + ".db"
	path, err := filepath.Abs(filepath.Join(dir, name))
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível localizar o destino.")
		return
	}
	if _, err := s.db.Exec(`VACUUM INTO ?`, path); err != nil {
		writeError(w, 500, "internal_error", "Não foi possível concluir o backup.")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeFile(w, r, path)
}

func (s *Server) exportProductsCSV(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT sku,COALESCE(barcode,''),name,unit,price_cents,stock_milli,active FROM products ORDER BY name`)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível exportar.")
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="produtos.csv"`)
	fmt.Fprint(w, "\uFEFFSKU;Código de barras;Nome;Unidade;Preço (R$);Estoque;Ativo\n")
	for rows.Next() {
		var sku, barcode, name, unit string
		var price, stock int64
		var active int
		if rows.Scan(&sku, &barcode, &name, &unit, &price, &stock, &active) == nil {
			fmt.Fprintf(w, "%s;%s;%s;%s;%s;%d;%s\n", csvEsc(sku), csvEsc(barcode), csvEsc(name), unit, csvMoney(price), stock/1000, boolText(active))
		}
	}
}

func (s *Server) exportSalesCSV(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT sale_number,status,total_cents,discount_cents,created_at,COALESCE(completed_at,'') FROM sales ORDER BY created_at DESC`)
	if err != nil {
		writeError(w, 500, "internal_error", "Não foi possível exportar.")
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="vendas.csv"`)
	fmt.Fprint(w, "\uFEFFNúmero da venda;Status;Total (R$);Desconto (R$);Criada em;Concluída em\n")
	for rows.Next() {
		var number, status, created, completed string
		var total, discount int64
		if rows.Scan(&number, &status, &total, &discount, &created, &completed) == nil {
			fmt.Fprintf(w, "%s;%s;%s;%s;%s;%s\n", csvEsc(number), status, csvMoney(total), csvMoney(discount), created, completed)
		}
	}
}

func csvEsc(value string) string {
	value = strings.ReplaceAll(value, `"`, `""`)
	return `"` + value + `"`
}

func csvMoney(cents int64) string {
	text := currency(cents)
	text = strings.TrimPrefix(text, "R$ ")
	text = strings.ReplaceAll(text, ".", "")
	text = strings.ReplaceAll(text, ",", ",")
	return text
}

func boolText(value int) string {
	if value == 1 {
		return "Sim"
	}
	return "Não"
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Server) sessionUser(r *http.Request) (*User, error) {
	cookie, err := r.Cookie("meridian_session")
	if err != nil {
		return nil, err
	}
	var u User
	err = s.db.QueryRow(`
SELECT u.id,u.name,u.username,r.name,u.role_id
FROM sessions s JOIN users u ON u.id=s.user_id JOIN roles r ON r.id=u.role_id
WHERE s.id=? AND s.expires_at>datetime('now') AND u.active=1`, cookie.Value).
		Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleID)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.sessionUser(r)
		if err != nil {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, 401, "unauthenticated", "É necessário entrar.")
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		ctxWithUser := contextWithUser(r, u)
		next(w, ctxWithUser)
	}
}

type ctxKey string

const userContextKey ctxKey = "user"

func contextWithUser(r *http.Request, u *User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), userContextKey, u))
}

func userFromContext(r *http.Request) *User {
	u, _ := r.Context().Value(userContextKey).(*User)
	return u
}
