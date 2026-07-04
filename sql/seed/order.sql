INSERT INTO shipping_templates (id, name, free_threshold, base_weight_g, base_price, extra_weight_g, extra_price)
VALUES (1, '默认运费模板', 9900, 1000, 1000, 1000, 500)
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  free_threshold = EXCLUDED.free_threshold,
  base_weight_g = EXCLUDED.base_weight_g,
  base_price = EXCLUDED.base_price,
  extra_weight_g = EXCLUDED.extra_weight_g,
  extra_price = EXCLUDED.extra_price;

INSERT INTO shipping_template_regions (id, template_id, province, extra_fee)
VALUES
  (1, 1, '新疆', 1500),
  (2, 1, '西藏', 1500)
ON CONFLICT (id) DO UPDATE SET
  template_id = EXCLUDED.template_id,
  province = EXCLUDED.province,
  extra_fee = EXCLUDED.extra_fee;
