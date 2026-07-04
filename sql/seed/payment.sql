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
