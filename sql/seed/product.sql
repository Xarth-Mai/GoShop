INSERT INTO roles (id, name, description)
VALUES
  (1, 'user', '普通用户'),
  (2, 'admin', '管理员'),
  (3, 'operator', '运营人员')
ON CONFLICT (id) DO NOTHING;

INSERT INTO permissions (id, code, name, description)
VALUES
  (1, 'products:write', '商品管理', '创建和维护商品')
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
VALUES (2, 1), (3, 1)
ON CONFLICT DO NOTHING;

INSERT INTO categories (id, parent_id, name, sort_order)
VALUES
  (1, 0, '智能手机', 1),
  (2, 0, '笔记本', 2)
ON CONFLICT (id) DO NOTHING;

INSERT INTO spus (id, category_id, name, subtitle, description, main_image, images, detail_html, status)
VALUES
  (1, 1, 'Claude Phone 1', '懂你的思考伙伴', 'GoShop smoke 商品', 'https://images.unsplash.com/photo-1511707171634-5f897ff02aa9?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1511707171634-5f897ff02aa9"]', '<p>Claude Phone 1</p>', 1),
  (2, 2, 'Anthropic Book Pro', '轻薄高性能', 'GoShop smoke 商品', 'https://images.unsplash.com/photo-1517694712202-14dd9538aa97?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1517694712202-14dd9538aa97"]', '<p>Anthropic Book Pro</p>', 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO skus (id, spu_id, title, specs, price, stock, sales_volume)
VALUES
  (1, 1, 'Haiku (128GB)', '{"规格": "128GB"}', 39900, 87, 0),
  (2, 2, 'Haiku Core (16G+512G)', '{"规格": "16GB / 512GB SSD"}', 899900, 15, 0)
ON CONFLICT (id) DO NOTHING;
