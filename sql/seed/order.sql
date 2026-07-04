INSERT INTO roles (id, name, description)
VALUES
  (1, 'user', '普通用户'),
  (2, 'admin', '管理员'),
  (3, 'operator', '运营人员')
ON CONFLICT (id) DO NOTHING;

INSERT INTO permissions (id, code, name, description)
VALUES
  (2, 'orders:write', '订单管理', '处理订单')
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
VALUES (2, 2)
ON CONFLICT DO NOTHING;

INSERT INTO shipping_templates (id, name, free_threshold, base_weight_g, base_price, extra_weight_g, extra_price)
VALUES (1, '默认运费模板', 9900, 1000, 1000, 1000, 500)
ON CONFLICT (id) DO NOTHING;

INSERT INTO shipping_template_regions (id, template_id, province, extra_fee)
VALUES
  (1, 1, '新疆', 1500),
  (2, 1, '西藏', 1500)
ON CONFLICT (id) DO NOTHING;
