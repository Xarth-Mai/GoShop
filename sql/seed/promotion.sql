INSERT INTO coupons (id, name, type, value, min_amount, total_stock, remain_stock, per_user_limit, start_time, end_time)
VALUES
  (1, '10元无门槛券', 3, 1000, 0, 100, 100, 1, now(), now() + interval '30 days'),
  (2, '满500减50优惠券', 1, 5000, 50000, 100, 100, 1, now(), now() + interval '30 days'),
  (3, '满1000打9折优惠券', 2, 90, 100000, 100, 100, 1, now(), now() + interval '30 days'),
  (4, '满150减15券', 1, 1500, 15000, 100, 100, 1, now(), now() + interval '30 days')
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  type = EXCLUDED.type,
  value = EXCLUDED.value,
  min_amount = EXCLUDED.min_amount,
  total_stock = EXCLUDED.total_stock,
  remain_stock = EXCLUDED.remain_stock,
  per_user_limit = EXCLUDED.per_user_limit,
  start_time = EXCLUDED.start_time,
  end_time = EXCLUDED.end_time;

INSERT INTO user_coupons (id, user_id, coupon_id, status)
VALUES
  (1, 1, 1, 0),
  (2, 1, 2, 0),
  (3, 1, 3, 0)
ON CONFLICT (id) DO UPDATE SET
  user_id = EXCLUDED.user_id,
  coupon_id = EXCLUDED.coupon_id,
  status = EXCLUDED.status;
