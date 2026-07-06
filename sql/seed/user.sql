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
ON CONFLICT (id) DO UPDATE SET
  code = EXCLUDED.code,
  name = EXCLUDED.name,
  description = EXCLUDED.description;

INSERT INTO roles (id, name, description)
VALUES
  (1, 'admin', '系统管理员，拥有所有权限'),
  (2, 'operator', '业务运营人员'),
  (3, 'user', '普通商城注册用户')
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description;

INSERT INTO role_permissions (role_id, permission_id)
VALUES
  (1, 1), (1, 2), (1, 3), (1, 4), (1, 5), (1, 6),
  (2, 1), (2, 2), (2, 3)
ON CONFLICT DO NOTHING;

INSERT INTO users (id, username, password_hash, email, role, phone, nickname, status)
VALUES
  (1, 'test_user', '$2a$10$jsyjKfwWcrG/7lnKRYA75.sgLsRQPMc.qtLE0NW.VgLuoYNGTOA7u', 'test@example.com', 'user', '13800138000', '测试用户', 1),
  (2, 'admin_user', '$2a$10$jsyjKfwWcrG/7lnKRYA75.sgLsRQPMc.qtLE0NW.VgLuoYNGTOA7u', 'admin@example.com', 'admin', '13900139000', '管理员', 1),
  (3, 'operator_user', '$2a$10$jsyjKfwWcrG/7lnKRYA75.sgLsRQPMc.qtLE0NW.VgLuoYNGTOA7u', 'operator@example.com', 'operator', '13700137000', '运营人员', 1)
ON CONFLICT (id) DO UPDATE SET
  username = EXCLUDED.username,
  password_hash = EXCLUDED.password_hash,
  email = EXCLUDED.email,
  role = EXCLUDED.role,
  phone = EXCLUDED.phone,
  nickname = EXCLUDED.nickname,
  status = EXCLUDED.status;

INSERT INTO addresses (id, user_id, receiver_name, receiver_phone, province, city, district, detail_address, is_default)
VALUES
  (1, 1, '张小华', '13800138000', '北京市', '北京市', '朝阳区', '科创大厦 10 层 1001 室', true),
  (2, 1, '李大明', '13911112222', '上海市', '上海市', '浦东新区', '世纪大道 88 号金茂大厦', false)
ON CONFLICT (id) DO UPDATE SET
  user_id = EXCLUDED.user_id,
  receiver_name = EXCLUDED.receiver_name,
  receiver_phone = EXCLUDED.receiver_phone,
  province = EXCLUDED.province,
  city = EXCLUDED.city,
  district = EXCLUDED.district,
  detail_address = EXCLUDED.detail_address,
  is_default = EXCLUDED.is_default;

SELECT setval(pg_get_serial_sequence('users', 'id'), COALESCE((SELECT MAX(id) FROM users), 1), true);
SELECT setval(pg_get_serial_sequence('addresses', 'id'), COALESCE((SELECT MAX(id) FROM addresses), 1), true);
