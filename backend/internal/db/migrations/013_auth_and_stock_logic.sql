-- Migration 013
--   1. Password change / reset support.
--   2. Signed stock adjustments — an "adjustment" used to subtract exactly
--      like damage, so a stock-take that found MORE boxes could not be
--      recorded at all.
--   3. Scope the stock ledger by org as well as product, so a movement
--      written against another shop's product can never move their stock.
--   4. Lower-case user emails and enforce that at the index level: login
--      lower-cases what you type, so anyone whose row was saved with a
--      capital letter could not sign in.

-- ── 1. Password resets ────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS password_resets (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS password_resets_user_idx ON password_resets(user_id);

-- ── 2. Lower-case emails ──────────────────────────────────────────────────
-- Where two accounts differ only in case, the oldest keeps the address and
-- the others are parked on a suffixed one. Deleting them instead would fail
-- against created_by on movements and orders, and would take a real person's
-- history with it.
UPDATE users u SET email = lower(trim(u.email)) || '.dup-' || left(u.id::text, 8)
WHERE EXISTS (
    SELECT 1 FROM users o
    WHERE o.id <> u.id
      AND lower(trim(o.email)) = lower(trim(u.email))
      AND (o.created_at < u.created_at
           OR (o.created_at = u.created_at AND o.ctid < u.ctid))
);

UPDATE users SET email = lower(trim(email)) WHERE email <> lower(trim(email));

CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_key ON users (lower(email));

-- ── 3. Signed adjustments ─────────────────────────────────────────────────
-- 'in' adds, 'out'/'damage' subtract, 'adjustment' carries its own sign so a
-- stock-take can correct in either direction.
ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_boxes_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_boxes_check
  CHECK (
    (movement_type = 'adjustment' AND boxes <> 0)
    OR (movement_type <> 'adjustment' AND boxes > 0)
  );

-- ── 4. Rebuild the derived views ──────────────────────────────────────────
DROP VIEW IF EXISTS reorder_suggestions;
DROP VIEW IF EXISTS current_stock CASCADE;

CREATE VIEW current_stock AS
SELECT
    p.id AS product_id,
    p.org_id,
    p.brand,
    p.series_name,
    p.size,
    p.finish,
    p.reorder_level,
    p.price_per_box,
    p.cost_price,
    COALESCE(SUM(
        CASE
            WHEN m.movement_type = 'in'         THEN m.boxes
            WHEN m.movement_type = 'adjustment' THEN m.boxes
            ELSE -m.boxes
        END
    ), 0) AS boxes_in_stock,
    COALESCE(SUM(
        CASE
            WHEN m.movement_type = 'in'         THEN m.boxes
            WHEN m.movement_type = 'adjustment' THEN m.boxes
            ELSE -m.boxes
        END
    ), 0) * p.price_per_box AS stock_value,
    COALESCE(SUM(
        CASE
            WHEN m.movement_type = 'in'         THEN m.boxes
            WHEN m.movement_type = 'adjustment' THEN m.boxes
            ELSE -m.boxes
        END
    ), 0) * p.cost_price AS stock_cost
FROM products p
-- org_id on both sides: a movement row carries the org of whoever wrote it,
-- and must not count towards another shop's stock.
LEFT JOIN stock_movements m ON m.product_id = p.id AND m.org_id = p.org_id
GROUP BY p.id;

CREATE VIEW reorder_suggestions AS
WITH velocity AS (
    SELECT
        product_id,
        org_id,
        SUM(CASE WHEN movement_type = 'out' THEN boxes ELSE 0 END) /
            GREATEST(
                EXTRACT(EPOCH FROM (now() - MIN(created_at))) / 604800.0,
                1
            ) AS boxes_per_week
    FROM stock_movements
    GROUP BY product_id, org_id
)
SELECT
    cs.product_id,
    cs.org_id,
    cs.brand,
    cs.series_name,
    cs.size,
    cs.finish,
    cs.boxes_in_stock,
    cs.reorder_level,
    cs.price_per_box,
    COALESCE(v.boxes_per_week, 0) AS boxes_per_week,
    CASE
        WHEN COALESCE(v.boxes_per_week, 0) > 0
        THEN CEIL(cs.boxes_in_stock / v.boxes_per_week)
        ELSE NULL
    END AS weeks_of_stock,
    CEIL(COALESCE(v.boxes_per_week, 0) * 4) AS suggested_reorder_qty
FROM current_stock cs
LEFT JOIN velocity v ON v.product_id = cs.product_id AND v.org_id = cs.org_id
WHERE cs.boxes_in_stock <= cs.reorder_level;

-- ── 5. Challan numbers ────────────────────────────────────────────────────
-- orders already has UNIQUE (org_id, challan_number); this index makes the
-- "highest number so far" lookup used when allocating the next one cheap.
CREATE INDEX IF NOT EXISTS orders_org_created_idx ON orders (org_id, created_at DESC);
