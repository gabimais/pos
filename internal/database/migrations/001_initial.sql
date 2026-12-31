CREATE TABLE roles (
 id INTEGER PRIMARY KEY,
 name TEXT NOT NULL UNIQUE
);
INSERT INTO roles(id,name) VALUES (1,'admin'),(2,'manager'),(3,'cashier');

CREATE TABLE users (
 id INTEGER PRIMARY KEY,
 name TEXT NOT NULL,
 username TEXT NOT NULL UNIQUE COLLATE NOCASE,
 password_hash TEXT NOT NULL,
 role_id INTEGER NOT NULL REFERENCES roles(id),
 active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
 created_at TEXT NOT NULL DEFAULT (datetime('now')),
 updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE sessions (
 id TEXT PRIMARY KEY,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires_at TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT (datetime('now')),
 ip_address TEXT,
 user_agent TEXT
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expiry ON sessions(expires_at);

CREATE TABLE categories (
 id INTEGER PRIMARY KEY,
 name TEXT NOT NULL UNIQUE,
 active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1))
);

CREATE TABLE products (
 id INTEGER PRIMARY KEY,
 sku TEXT NOT NULL UNIQUE,
 barcode TEXT UNIQUE,
 name TEXT NOT NULL,
 description TEXT NOT NULL DEFAULT '',
 category_id INTEGER REFERENCES categories(id),
 unit TEXT NOT NULL CHECK(unit IN ('UN','KG','G','L','ML','PACK','BOX')),
 cost_cents INTEGER NOT NULL DEFAULT 0 CHECK(cost_cents >= 0),
 price_cents INTEGER NOT NULL CHECK(price_cents >= 0),
 stock_milli INTEGER NOT NULL DEFAULT 0,
 min_stock_milli INTEGER NOT NULL DEFAULT 0,
 active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
 created_at TEXT NOT NULL DEFAULT (datetime('now')),
 updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_products_name ON products(name);
CREATE INDEX idx_products_barcode ON products(barcode);

CREATE TABLE registers (
 id INTEGER PRIMARY KEY,
 name TEXT NOT NULL UNIQUE,
 active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1))
);

CREATE TABLE register_sessions (
 id INTEGER PRIMARY KEY,
 register_id INTEGER NOT NULL REFERENCES registers(id),
 cashier_id INTEGER NOT NULL REFERENCES users(id),
 opening_cents INTEGER NOT NULL CHECK(opening_cents >= 0),
 opened_at TEXT NOT NULL DEFAULT (datetime('now')),
 closing_cents INTEGER,
 actual_cents INTEGER,
 discrepancy_cents INTEGER,
 closed_at TEXT,
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','closed'))
);
CREATE INDEX idx_register_sessions_status ON register_sessions(status);

CREATE TABLE cash_movements (
 id INTEGER PRIMARY KEY,
 register_session_id INTEGER NOT NULL REFERENCES register_sessions(id),
 type TEXT NOT NULL CHECK(type IN ('sale','addition','withdrawal','opening','closing')),
 amount_cents INTEGER NOT NULL,
 reference TEXT NOT NULL DEFAULT '',
 created_by INTEGER NOT NULL REFERENCES users(id),
 created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE stock_movements (
 id INTEGER PRIMARY KEY,
 product_id INTEGER NOT NULL REFERENCES products(id),
 quantity_milli INTEGER NOT NULL,
 movement_type TEXT NOT NULL CHECK(movement_type IN ('entry','exit','adjustment','sale','cancellation')),
 reference TEXT NOT NULL DEFAULT '',
 reason TEXT NOT NULL DEFAULT '',
 created_by INTEGER NOT NULL REFERENCES users(id),
 created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_stock_movements_product ON stock_movements(product_id);

CREATE TABLE sales (
 id INTEGER PRIMARY KEY,
 sale_number TEXT NOT NULL UNIQUE,
 register_session_id INTEGER REFERENCES register_sessions(id),
 cashier_id INTEGER NOT NULL REFERENCES users(id),
 status TEXT NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','held','completed','cancelled')),
 subtotal_cents INTEGER NOT NULL DEFAULT 0,
 discount_cents INTEGER NOT NULL DEFAULT 0,
 total_cents INTEGER NOT NULL DEFAULT 0,
 amount_received_cents INTEGER NOT NULL DEFAULT 0,
 change_cents INTEGER NOT NULL DEFAULT 0,
 cancellation_reason TEXT,
 cancelled_by INTEGER REFERENCES users(id),
 cancelled_at TEXT,
 completed_at TEXT,
 created_at TEXT NOT NULL DEFAULT (datetime('now')),
 updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_sales_status ON sales(status);
CREATE INDEX idx_sales_created ON sales(created_at);

CREATE TABLE sale_items (
 id INTEGER PRIMARY KEY,
 sale_id INTEGER NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
 product_id INTEGER NOT NULL REFERENCES products(id),
 product_name TEXT NOT NULL,
 sku TEXT NOT NULL,
 quantity_milli INTEGER NOT NULL CHECK(quantity_milli > 0),
 unit_price_cents INTEGER NOT NULL CHECK(unit_price_cents >= 0),
 discount_cents INTEGER NOT NULL DEFAULT 0 CHECK(discount_cents >= 0),
 line_total_cents INTEGER NOT NULL CHECK(line_total_cents >= 0)
);

CREATE TABLE payments (
 id INTEGER PRIMARY KEY,
 sale_id INTEGER NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
 method TEXT NOT NULL CHECK(method IN ('cash','debit','credit','pix','other')),
 amount_cents INTEGER NOT NULL CHECK(amount_cents >= 0),
 reference TEXT NOT NULL DEFAULT '',
 received_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_payments_sale ON payments(sale_id);

CREATE TABLE audit_logs (
 id INTEGER PRIMARY KEY,
 user_id INTEGER REFERENCES users(id),
 action TEXT NOT NULL,
 entity_type TEXT NOT NULL,
 entity_id TEXT,
 details TEXT NOT NULL DEFAULT '',
 ip_address TEXT,
 created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_audit_created ON audit_logs(created_at);
