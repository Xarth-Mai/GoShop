INSERT INTO sku_inventories (sku_id, available, reserved, sold, version)
VALUES
  (1, 87, 0, 0, 0),
  (2, 15, 0, 0, 0)
ON CONFLICT (sku_id) DO NOTHING;
