INSERT INTO products (sku, name, price, is_active, created_at) VALUES
    ('BRS-PND-5KG', 'Beras Pandan Wangi 5 kg',            78500, TRUE,  now() - interval '30 days'),
    ('MNY-GRG-2L',  'Minyak Goreng Sawit 2 L',            36900, TRUE,  now() - interval '30 days'),
    ('GUL-PSR-1KG', 'Gula Pasir Kristal 1 kg',            17500, TRUE,  now() - interval '30 days'),
    ('TPG-TRG-1KG', 'Tepung Terigu Protein Sedang 1 kg',  13200, TRUE,  now() - interval '28 days'),
    ('KOP-RBS-200', 'Kopi Bubuk Robusta 200 g',           28750, TRUE,  now() - interval '28 days'),
    ('TEH-MLT-25',  'Teh Celup Melati isi 25',             9800, TRUE,  now() - interval '25 days'),
    ('MIE-GRG-40',  'Mi Instan Goreng (dus isi 40)',     115000, TRUE,  now() - interval '25 days'),
    ('SUS-UHT-1L',  'Susu UHT Full Cream 1 L',            19900, TRUE,  now() - interval '21 days'),
    ('KCP-MNS-600', 'Kecap Manis 600 ml',                 24500, TRUE,  now() - interval '21 days'),
    ('SBN-PRG-800', 'Sabun Cuci Piring Cair 800 ml',      15750, TRUE,  now() - interval '20 days'),
    ('DTR-BBK-1KG', 'Deterjen Bubuk 1 kg',                21900, TRUE,  now() - interval '18 days'),
    ('AIR-MNR-24',  'Air Mineral 600 ml (dus isi 24)',    47000, TRUE,  now() - interval '15 days'),
    ('SRD-TMT-155', 'Sarden Saus Tomat 155 g',            11500, FALSE, now() - interval '15 days'),
    ('ROT-GND-250', 'Roti Tawar Gandum 250 g',            16500, TRUE,  now() - interval '1 day');

INSERT INTO stock_movements (product_id, type, qty, note, created_at)
SELECT p.id, 'in', v.qty, 'initial stock', now() - interval '14 days'
FROM (VALUES
    ('BRS-PND-5KG', 120),
    ('MNY-GRG-2L',   80),
    ('GUL-PSR-1KG',  60),
    ('TPG-TRG-1KG',  45),
    ('KOP-RBS-200',  14),
    ('TEH-MLT-25',  100),
    ('MIE-GRG-40',   30),
    ('SUS-UHT-1L',    6),
    ('KCP-MNS-600',  40),
    ('SBN-PRG-800',   3),
    ('DTR-BBK-1KG',  55),
    ('AIR-MNR-24',   25),
    ('SRD-TMT-155',  18)
) AS v(sku, qty)
JOIN products p ON p.sku = v.sku;

INSERT INTO stock_movements (product_id, type, qty, note, created_at)
SELECT p.id, v.type, v.qty, v.note, now() - v.age
FROM (VALUES
    ('TPG-TRG-1KG', 'in',  20, 'restock from PT Bogasari', interval '3 days'),
    ('TPG-TRG-1KG', 'out',  2, 'damaged bags',             interval '2 days'),
    ('AIR-MNR-24',  'out',  1, 'stock opname correction',  interval '6 hours')
) AS v(sku, type, qty, note, age)
JOIN products p ON p.sku = v.sku;

WITH o AS (
    INSERT INTO sales_orders (customer, total, created_at)
    VALUES ('Toko Sinar Jaya', 0, now() - interval '2 days')
    RETURNING id, created_at
), i AS (
    INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
    SELECT o.id, v.sku, v.qty, p.price
    FROM o, (VALUES ('BRS-PND-5KG', 10), ('MNY-GRG-2L', 6), ('GUL-PSR-1KG', 8)) AS v(sku, qty)
    JOIN products p ON p.sku = v.sku
    RETURNING order_id, sku, qty
)
INSERT INTO stock_movements (product_id, type, qty, note, order_id, created_at)
SELECT p.id, 'out', i.qty, 'order #' || i.order_id, i.order_id, o.created_at
FROM i JOIN products p ON p.sku = i.sku, o;

WITH o AS (
    INSERT INTO sales_orders (customer, total, created_at)
    VALUES ('CV Berkah Abadi', 0, now() - interval '5 hours')
    RETURNING id, created_at
), i AS (
    INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
    SELECT o.id, v.sku, v.qty, p.price
    FROM o, (VALUES ('KOP-RBS-200', 4), ('TEH-MLT-25', 12)) AS v(sku, qty)
    JOIN products p ON p.sku = v.sku
    RETURNING order_id, sku, qty
)
INSERT INTO stock_movements (product_id, type, qty, note, order_id, created_at)
SELECT p.id, 'out', i.qty, 'order #' || i.order_id, i.order_id, o.created_at
FROM i JOIN products p ON p.sku = i.sku, o;

WITH o AS (
    INSERT INTO sales_orders (customer, status, total, created_at, cancelled_at)
    VALUES ('Warung Bu Sri', 'CANCELLED', 0, now() - interval '1 day', now() - interval '20 hours')
    RETURNING id, created_at, cancelled_at
), i AS (
    INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
    SELECT o.id, v.sku, v.qty, p.price
    FROM o, (VALUES ('MIE-GRG-40', 20)) AS v(sku, qty)
    JOIN products p ON p.sku = v.sku
    RETURNING order_id, sku, qty
)
INSERT INTO stock_movements (product_id, type, qty, note, order_id, created_at)
SELECT p.id, m.type, i.qty, m.prefix || i.order_id, i.order_id, m.at
FROM i
JOIN products p ON p.sku = i.sku
CROSS JOIN o
CROSS JOIN LATERAL (VALUES
    ('out', 'order #',        o.created_at),
    ('in',  'cancel order #', o.cancelled_at)
) AS m(type, prefix, at);

UPDATE sales_orders o
SET total = (SELECT sum(qty * unit_price) FROM sales_order_items WHERE order_id = o.id);

UPDATE products p
SET stock = COALESCE((
    SELECT sum(CASE m.type WHEN 'in' THEN m.qty ELSE -m.qty END)
    FROM stock_movements m
    WHERE m.product_id = p.id
), 0);
