INSERT INTO roles (id, name, description)
VALUES
  (1, 'user', '普通用户'),
  (2, 'admin', '管理员'),
  (3, 'operator', '运营人员')
ON CONFLICT (id) DO NOTHING;

INSERT INTO permissions (id, code, name, description)
VALUES
  (1, 'products:write', '商品管理', '创建和维护商品'),
  (2, 'orders:write', '订单管理', '处理订单'),
  (3, 'coupons:write', '优惠券管理', '维护优惠券')
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
VALUES (2, 1), (2, 2), (2, 3), (3, 1), (3, 3)
ON CONFLICT DO NOTHING;

INSERT INTO users (id, username, password_hash, email, role, phone, nickname, status)
VALUES
  (1, 'test_user', '$2a$10$jsyjKfwWcrG/7lnKRYA75.sgLsRQPMc.qtLE0NW.VgLuoYNGTOA7u', 'test@example.com', 'user', '13800138000', '测试用户', 1),
  (2, 'admin_user', '$2a$10$jsyjKfwWcrG/7lnKRYA75.sgLsRQPMc.qtLE0NW.VgLuoYNGTOA7u', 'admin@example.com', 'admin', '13900139000', '管理员', 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO addresses (id, user_id, receiver_name, receiver_phone, province, city, district, detail_address, is_default)
VALUES
  (1, 1, '张小华', '13800138000', '北京市', '北京市', '朝阳区', '科创大厦 10 层 1001 室', true)
ON CONFLICT (id) DO NOTHING;
