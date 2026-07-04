INSERT INTO coupons (id, name, type, value, min_amount, total_stock, remain_stock, per_user_limit, start_time, end_time)
VALUES
  (1, '10元无门槛券', 3, 1000, 0, 100, 100, 1, now(), now() + interval '30 days'),
  (2, '满500减50优惠券', 1, 5000, 50000, 100, 100, 1, now(), now() + interval '30 days')
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_coupons (id, user_id, coupon_id, status)
VALUES
  (1, 1, 1, 0),
  (2, 1, 2, 0)
ON CONFLICT (id) DO NOTHING;
