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

INSERT INTO categories (id, parent_id, name, sort_order)
VALUES
  (1, 0, '智能手机', 1),
  (2, 0, '笔记本', 2),
  (3, 0, '穿戴数码', 3),
  (4, 0, '智能平板', 4),
  (9, 0, '智能家居', 5),
  (10, 0, '配件外设', 6),
  (5, 1, '5G 手机', 1),
  (6, 1, '折叠屏', 2),
  (7, 2, '轻薄本', 1),
  (8, 2, '游戏本', 2)
ON CONFLICT (id) DO UPDATE SET parent_id = EXCLUDED.parent_id, name = EXCLUDED.name, sort_order = EXCLUDED.sort_order;

INSERT INTO spus (id, category_id, name, subtitle, description, main_image, images, detail_html, status)
VALUES
  (1, 1, 'Claude Phone 1', '懂你的思考伙伴，掌上轻量体验', 'Claude Phone 1 采用极简设计与温暖配色。搭载端侧小模型，无论是日常事务处理还是深度人机对话，都是您最得力的助手。', 'https://images.unsplash.com/photo-1511707171634-5f897ff02aa9?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1511707171634-5f897ff02aa9"]', '<p>Claude Phone 1 详细介绍内容...</p>', 1),
  (2, 2, 'Anthropic Book Pro', '极致性能，为灵感创作而生', '搭载专为大模型应用优化的新一代芯片，Anthropic Book Pro 拥有超凡的运算能力与极长续航。', 'https://images.unsplash.com/photo-1517694712202-14dd9538aa97?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1517694712202-14dd9538aa97"]', '<p>Anthropic Book Pro 详细介绍内容...</p>', 1),
  (3, 3, 'Artifacts Earbuds', '纯净原音，静享心流时刻', '智能主动降噪耳机 Artifacts Earbuds，拥有高达 45dB 的宽频深度降噪，配合专研声学单元，为您还原音乐细节。', 'https://images.unsplash.com/photo-1505740420928-5e560c06d30e?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1505740420928-5e560c06d30e"]', '<p>Artifacts Earbuds 详细介绍内容...</p>', 1),
  (4, 4, 'Spike Pad Air', '轻薄随行，创意触手可及', 'Spike Pad Air 只有 6.1 毫米的厚度，极佳的手写笔体验与灵敏的触控反馈，不管是画草图、记笔记还是浏览网页都能轻松胜任。', 'https://images.unsplash.com/photo-1544244015-0df4b3ffc6b0?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1544244015-0df4b3ffc6b0"]', '<p>Spike Pad Air 详细介绍内容...</p>', 1),
  (5, 1, 'Claude Phone Lite', '轻巧全能，日常刚刚好', '轻量机身搭配长续航，适合日常沟通、拍照与移动办公。', 'https://images.unsplash.com/photo-1598327105666-5b89351aff97?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1598327105666-5b89351aff97"]', '<p>Claude Phone Lite 详细介绍内容...</p>', 1),
  (6, 6, 'Claude Phone Fold', '折叠大屏，效率展开', '展开即平板体验，多任务、阅读和移动创作更从容。', 'https://images.unsplash.com/photo-1616410011236-7a42121dd981?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1616410011236-7a42121dd981"]', '<p>Claude Phone Fold 详细介绍内容...</p>', 1),
  (7, 7, 'Anthropic Book Air', '轻薄长续航，随行办公', '高分屏与安静键盘，兼顾通勤、会议与轻创作。', 'https://images.unsplash.com/photo-1496181133206-80ce9b88a853?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1496181133206-80ce9b88a853"]', '<p>Anthropic Book Air 详细介绍内容...</p>', 1),
  (8, 8, 'Anthropic Book Studio', '性能释放，游戏创作两不误', '高性能显卡与大容量内存，为游戏和视频创作准备。', 'https://images.unsplash.com/photo-1603302576837-37561b2e2302?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1603302576837-37561b2e2302"]', '<p>Anthropic Book Studio 详细介绍内容...</p>', 1),
  (9, 3, 'Artifacts Watch', '腕上健康与通知中心', '全天候健康监测，消息、运动和支付抬腕即达。', 'https://images.unsplash.com/photo-1523275335684-37898b6baf30?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1523275335684-37898b6baf30"]', '<p>Artifacts Watch 详细介绍内容...</p>', 1),
  (10, 3, 'Artifacts Band', '轻量运动手环', '轻便佩戴，记录运动、睡眠和日常健康趋势。', 'https://images.unsplash.com/photo-1575311373937-040b8e1fd5b6?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1575311373937-040b8e1fd5b6"]', '<p>Artifacts Band 详细介绍内容...</p>', 1),
  (11, 4, 'Spike Pad Mini', '小尺寸，大灵感', '便携小平板，阅读、手写和轻办公都很顺手。', 'https://images.unsplash.com/photo-1561154464-82e9adf32764?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1561154464-82e9adf32764"]', '<p>Spike Pad Mini 详细介绍内容...</p>', 1),
  (12, 4, 'Spike Pad Pro', '专业大屏创作板', '大屏高刷与手写笔适配，面向设计、笔记和演示。', 'https://images.unsplash.com/photo-1542751110-97427bbecf20?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1542751110-97427bbecf20"]', '<p>Spike Pad Pro 详细介绍内容...</p>', 1),
  (13, 9, 'HomeHub Mini', '小巧智能家居中枢', '语音控制灯光、空调和场景联动，适合卧室与书房。', 'https://images.unsplash.com/photo-1558002038-1055907df827?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1558002038-1055907df827"]', '<p>HomeHub Mini 详细介绍内容...</p>', 1),
  (14, 9, 'HomeHub Max', '大屏家庭控制中心', '大屏中控与家庭影音入口，客厅场景一步到位。', 'https://images.unsplash.com/photo-1558089687-f282ffcbc126?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1558089687-f282ffcbc126"]', '<p>HomeHub Max 详细介绍内容...</p>', 1),
  (15, 10, 'Artifacts Keyboard', '安静机械手感', '低噪键轴、稳定连接，适合长时间写作和编码。', 'https://images.unsplash.com/photo-1587829741301-dc798b83add3?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1587829741301-dc798b83add3"]', '<p>Artifacts Keyboard 详细介绍内容...</p>', 1),
  (16, 10, 'Artifacts Pencil', '低延迟手写笔', '精准压感与低延迟，适配笔记、绘图和批注。', 'https://images.unsplash.com/photo-1583485088034-697b5bc54ccd?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1583485088034-697b5bc54ccd"]', '<p>Artifacts Pencil 详细介绍内容...</p>', 1),
  (17, 10, 'Artifacts Charger', '多口快充桌面站', '多设备同时快充，手机、平板和电脑一站搞定。', 'https://images.unsplash.com/photo-1583863788434-e58a36330cf0?auto=format&fit=crop&w=800&q=80', '["https://images.unsplash.com/photo-1583863788434-e58a36330cf0"]', '<p>Artifacts Charger 详细介绍内容...</p>', 1)
ON CONFLICT (id) DO UPDATE SET
  category_id = EXCLUDED.category_id,
  name = EXCLUDED.name,
  subtitle = EXCLUDED.subtitle,
  description = EXCLUDED.description,
  main_image = EXCLUDED.main_image,
  images = EXCLUDED.images,
  detail_html = EXCLUDED.detail_html,
  status = EXCLUDED.status;

INSERT INTO skus (id, spu_id, title, specs, price, stock, sales_volume)
VALUES
  (1, 1, 'Haiku (128GB)', '{"规格": "128GB / 温暖沙丘"}', 39900, 87, 0),
  (2, 1, 'Sonnet (256GB)', '{"规格": "256GB / 珊瑚礁"}', 59900, 50, 0),
  (3, 1, 'Opus (512GB)', '{"规格": "512GB / 深邃星空"}', 89900, 20, 0),
  (4, 2, 'Haiku Core (16G+512G)', '{"规格": "16GB / 512GB SSD / 银色"}', 899900, 15, 0),
  (5, 2, 'Sonnet Core (32G+1T)', '{"规格": "32GB / 1TB SSD / 深空灰"}', 1299900, 10, 0),
  (6, 2, 'Opus Core (64G+2T)', '{"规格": "64GB / 2TB SSD / 珊瑚金"}', 1899900, 5, 0),
  (7, 3, 'Standard Edition', '{"规格": "标准版 / 象牙白"}', 99900, 100, 0),
  (8, 3, 'ANC Pro Edition', '{"规格": "降噪旗舰版 / 珊瑚红"}', 149900, 45, 0),
  (9, 4, 'WiFi (128GB)', '{"规格": "128GB / 经典灰"}', 459900, 30, 0),
  (10, 4, 'Cellular + WiFi (256GB)', '{"规格": "256GB / 蜂窝版 / 沙丘金"}', 559900, 12, 0),
  (21, 5, '128GB', '{"规格": "128GB / 雾白"}', 299900, 100, 0),
  (22, 5, '256GB', '{"规格": "256GB / 星灰"}', 349900, 100, 0),
  (23, 6, '12G+512G', '{"规格": "12GB / 512GB / 黑曜"}', 899900, 100, 0),
  (24, 6, '16G+1T', '{"规格": "16GB / 1TB / 金砂"}', 1099900, 100, 0),
  (25, 7, '16G+512G', '{"规格": "16GB / 512GB / 银色"}', 799900, 100, 0),
  (26, 7, '24G+1T', '{"规格": "24GB / 1TB / 午夜色"}', 999900, 100, 0),
  (27, 8, '32G+1T', '{"规格": "32GB / 1TB / RTX Studio"}', 1499900, 100, 0),
  (28, 8, '64G+2T', '{"规格": "64GB / 2TB / RTX Max"}', 1999900, 100, 0),
  (29, 9, '41mm', '{"规格": "41mm / 星光色"}', 249900, 100, 0),
  (30, 9, '45mm', '{"规格": "45mm / 深空黑"}', 289900, 100, 0),
  (31, 10, 'Standard', '{"规格": "标准版 / 云白"}', 39900, 100, 0),
  (32, 10, 'NFC', '{"规格": "NFC版 / 石墨黑"}', 49900, 100, 0),
  (33, 11, 'WiFi 64GB', '{"规格": "64GB / 薄荷绿"}', 259900, 100, 0),
  (34, 11, 'WiFi 256GB', '{"规格": "256GB / 星灰"}', 339900, 100, 0),
  (35, 12, '11英寸 256GB', '{"规格": "11英寸 / 256GB / 银色"}', 599900, 100, 0),
  (36, 12, '13英寸 512GB', '{"规格": "13英寸 / 512GB / 深空灰"}', 799900, 100, 0),
  (37, 13, 'Mini', '{"规格": "语音版 / 白色"}', 29900, 100, 0),
  (38, 13, 'Mini Pro', '{"规格": "红外版 / 黑色"}', 39900, 100, 0),
  (39, 14, '8英寸', '{"规格": "8英寸屏 / 白色"}', 99900, 100, 0),
  (40, 14, '10英寸', '{"规格": "10英寸屏 / 灰色"}', 129900, 100, 0),
  (41, 15, '87键', '{"规格": "87键 / 茶轴 / 白色"}', 79900, 100, 0),
  (42, 15, '108键', '{"规格": "108键 / 红轴 / 黑色"}', 89900, 100, 0),
  (43, 16, 'Standard', '{"规格": "标准版 / 白色"}', 69900, 100, 0),
  (44, 16, 'Pro', '{"规格": "专业版 / 磁吸充电"}', 89900, 100, 0),
  (45, 17, '65W', '{"规格": "65W / 双口"}', 19900, 100, 0),
  (46, 17, '140W', '{"规格": "140W / 三口"}', 39900, 100, 0)
ON CONFLICT (id) DO UPDATE SET
  spu_id = EXCLUDED.spu_id,
  title = EXCLUDED.title,
  specs = EXCLUDED.specs,
  price = EXCLUDED.price,
  stock = EXCLUDED.stock,
  sales_volume = EXCLUDED.sales_volume;
