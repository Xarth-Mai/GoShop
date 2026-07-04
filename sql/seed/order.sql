DELETE FROM role_permissions WHERE role_id IN (1, 2, 3) OR permission_id IN (1, 2, 3, 4, 5, 6);
DELETE FROM roles WHERE id IN (1, 2, 3) OR name IN ('admin', 'operator', 'user');
DELETE FROM permissions WHERE id IN (1, 2, 3, 4, 5, 6) OR code IN ('products:write', 'orders:write', 'reviews:moderate', 'finance:read', 'users:read', 'users:write');

INSERT INTO permissions (id, code, name, description)
VALUES
  (1, 'products:write', '商品管理写入', '创建、编辑商品及规格，切换上下架状态'),
  (2, 'orders:write', '订单管理写入', '订单发货'),
  (3, 'reviews:moderate', '评价管理', '审核与删除商品评价'),
  (4, 'finance:read', '财务对账读取', '查看资金对账流水'),
  (5, 'users:read', '用户管理读取', '查看用户列表'),
  (6, 'users:write', '用户管理写入', '冻结与解冻用户')
ON CONFLICT (id) DO UPDATE SET code = EXCLUDED.code, name = EXCLUDED.name, description = EXCLUDED.description;

INSERT INTO roles (id, name, description)
VALUES
  (1, 'admin', '系统管理员，拥有所有权限'),
  (2, 'operator', '业务运营人员'),
  (3, 'user', '普通商城注册用户')
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description;

INSERT INTO role_permissions (role_id, permission_id)
VALUES
  (1, 1), (1, 2), (1, 3), (1, 4), (1, 5), (1, 6),
  (2, 1), (2, 2), (2, 3)
ON CONFLICT DO NOTHING;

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
