package testutil

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"GoShop/api/gen/aftersalepb"
	"GoShop/api/gen/cartpb"
	"GoShop/api/gen/inventorypb"
	"GoShop/api/gen/orderpb"
	"GoShop/api/gen/paymentpb"
	"GoShop/api/gen/productpb"
	"GoShop/api/gen/promotionpb"
	"GoShop/api/gen/userpb"
	"GoShop/core"
	"GoShop/models"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func startTestGRPCServices(t *testing.T, db *gorm.DB) {
	t.Helper()
	startGRPC(t, "GOSHOP_USER_GRPC_ADDR", func(s *grpc.Server) {
		userpb.RegisterAddressServiceServer(s, testUserServer{db: db})
	})
	startGRPC(t, "GOSHOP_PRODUCT_GRPC_ADDR", func(s *grpc.Server) {
		productpb.RegisterProductInternalServiceServer(s, testProductServer{db: db})
	})
	startGRPC(t, "GOSHOP_INVENTORY_GRPC_ADDR", func(s *grpc.Server) {
		inventorypb.RegisterInventoryInternalServiceServer(s, testInventoryServer{db: db})
	})
	startGRPC(t, "GOSHOP_PROMOTION_GRPC_ADDR", func(s *grpc.Server) {
		promotionpb.RegisterPromotionInternalServiceServer(s, testPromotionServer{db: db})
	})
	startGRPC(t, "GOSHOP_ORDER_GRPC_ADDR", func(s *grpc.Server) {
		orderpb.RegisterOrderInternalServiceServer(s, testOrderServer{db: db})
	})
	startGRPC(t, "GOSHOP_PAYMENT_GRPC_ADDR", func(s *grpc.Server) {
		paymentpb.RegisterPaymentInternalServiceServer(s, testPaymentServer{db: db})
	})
	startGRPC(t, "GOSHOP_AFTERSALE_GRPC_ADDR", func(s *grpc.Server) {
		aftersalepb.RegisterAfterSaleInternalServiceServer(s, testAfterSaleServer{db: db})
	})
	startGRPC(t, "GOSHOP_CART_GRPC_ADDR", func(s *grpc.Server) {
		cartpb.RegisterCartInternalServiceServer(s, testCartServer{db: db})
	})
}

func startGRPC(t *testing.T, envKey string, register func(*grpc.Server)) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("start grpc listener: %v", err)
	}
	srv := grpc.NewServer(grpc.UnaryInterceptor(core.InternalUnaryServerInterceptor()))
	register(srv)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	t.Setenv(envKey, lis.Addr().String())
}

type testUserServer struct {
	userpb.UnimplementedAddressServiceServer
	db *gorm.DB
}

func (s testUserServer) GetAddressSnapshot(ctx context.Context, req *userpb.GetAddressSnapshotRequest) (*userpb.AddressSnapshot, error) {
	var address models.Address
	query := s.db.WithContext(ctx).Where("id = ?", req.GetAddressId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	if err := query.First(&address).Error; err != nil {
		return nil, status.Error(codes.NotFound, "address not found")
	}
	return &userpb.AddressSnapshot{
		Id:            uint64(address.ID),
		UserId:        uint64(address.UserID),
		ReceiverName:  string(address.ReceiverName),
		ReceiverPhone: string(address.ReceiverPhone),
		Province:      address.Province,
		City:          address.City,
		District:      address.District,
		DetailAddress: string(address.DetailAddress),
		FullAddress:   fmt.Sprintf("%s%s%s%s", address.Province, address.City, address.District, address.DetailAddress),
	}, nil
}

type testProductServer struct {
	productpb.UnimplementedProductInternalServiceServer
	db *gorm.DB
}

func (s testProductServer) GetSku(ctx context.Context, req *productpb.GetSkuRequest) (*productpb.Sku, error) {
	var sku models.Sku
	if err := s.db.WithContext(ctx).Preload("Spu").First(&sku, "id = ?", req.GetSkuId()).Error; err != nil {
		return nil, status.Error(codes.NotFound, "sku not found")
	}
	return skuToProto(sku), nil
}

func (s testProductServer) GetCartSummary(ctx context.Context, req *productpb.GetCartSummaryRequest) (*productpb.ProductCartSummary, error) {
	var sku models.Sku
	if err := s.db.WithContext(ctx).First(&sku, "id = ?", req.GetSkuId()).Error; err != nil {
		return nil, status.Error(codes.NotFound, "sku not found")
	}
	var spu models.Spu
	if err := s.db.WithContext(ctx).First(&spu, "id = ?", sku.SpuID).Error; err != nil {
		return nil, status.Error(codes.NotFound, "spu not found")
	}
	var category models.Category
	_ = s.db.WithContext(ctx).Select("name").First(&category, "id = ?", spu.CategoryID).Error
	return &productpb.ProductCartSummary{
		SkuId:        uint64(sku.ID),
		SpuId:        uint64(sku.SpuID),
		SpuName:      spu.Name,
		SkuName:      sku.Title,
		CategoryName: category.Name,
		Price:        int64(sku.Price),
		Image:        spu.MainImage,
	}, nil
}

func (s testProductServer) ListReviewsByOrder(ctx context.Context, req *productpb.ListReviewsByOrderRequest) (*productpb.ListReviewsByOrderResponse, error) {
	var reviews []models.ProductReview
	query := s.db.WithContext(ctx).Where("order_id = ?", req.GetOrderId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	if err := query.Order("created_at desc").Find(&reviews).Error; err != nil {
		return nil, err
	}
	out := &productpb.ListReviewsByOrderResponse{Reviews: make([]*productpb.ProductReview, 0, len(reviews))}
	for _, review := range reviews {
		out.Reviews = append(out.Reviews, reviewToProto(review))
	}
	return out, nil
}

type testInventoryServer struct {
	inventorypb.UnimplementedInventoryInternalServiceServer
	db *gorm.DB
}

func (s testInventoryServer) GetSkuInventory(ctx context.Context, req *inventorypb.GetSkuInventoryRequest) (*inventorypb.SkuInventory, error) {
	var inv models.SkuInventory
	if err := s.db.WithContext(ctx).First(&inv, "sku_id = ?", req.GetSkuId()).Error; err != nil {
		return nil, status.Error(codes.NotFound, "sku inventory not found")
	}
	return &inventorypb.SkuInventory{Available: int32(inv.Available)}, nil
}

func (s testInventoryServer) ListReservations(ctx context.Context, req *inventorypb.ListReservationsRequest) (*inventorypb.ListReservationsResponse, error) {
	var reservations []models.InventoryReservation
	if err := s.db.WithContext(ctx).Where("order_id = ?", req.GetOrderId()).Order("created_at asc").Find(&reservations).Error; err != nil {
		return nil, err
	}
	out := &inventorypb.ListReservationsResponse{Reservations: make([]*inventorypb.InventoryReservation, 0, len(reservations))}
	for _, reservation := range reservations {
		out.Reservations = append(out.Reservations, reservationToProto(reservation))
	}
	return out, nil
}

func (s testInventoryServer) ReserveStock(ctx context.Context, req *inventorypb.ReserveStockRequest) (*inventorypb.InventoryStatusResponse, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, item := range req.GetItems() {
			var inv models.SkuInventory
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&inv, "sku_id = ?", item.GetSkuId()).Error; err != nil {
				return err
			}
			qty := int(item.GetQty())
			if inv.Available < qty {
				return fmt.Errorf("insufficient stock")
			}
			inv.Available -= qty
			inv.Reserved += qty
			if err := tx.Save(&inv).Error; err != nil {
				return err
			}
			reservation := models.InventoryReservation{
				ID:       fmt.Sprintf("RSV-%s-%d", req.GetOrderId(), item.GetSkuId()),
				OrderID:  req.GetOrderId(),
				UserID:   uint(req.GetUserId()),
				SkuID:    uint(item.GetSkuId()),
				Quantity: qty,
				Status:   models.ReservationStatusReserved,
				ExpireAt: time.Now().Add(30 * time.Minute),
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&reservation).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &inventorypb.InventoryStatusResponse{Status: "success"}, nil
}

func (s testInventoryServer) ReleaseStock(ctx context.Context, req *inventorypb.ReleaseStockRequest) (*inventorypb.InventoryStatusResponse, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var reservations []models.InventoryReservation
		if err := tx.Where("order_id = ? AND status = ?", req.GetOrderId(), models.ReservationStatusReserved).Find(&reservations).Error; err != nil {
			return err
		}
		for _, reservation := range reservations {
			var inv models.SkuInventory
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&inv, "sku_id = ?", reservation.SkuID).Error; err != nil {
				return err
			}
			inv.Available += reservation.Quantity
			inv.Reserved -= reservation.Quantity
			if inv.Reserved < 0 {
				inv.Reserved = 0
			}
			if err := tx.Save(&inv).Error; err != nil {
				return err
			}
			reservation.Status = models.ReservationStatusReleased
			if err := tx.Save(&reservation).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &inventorypb.InventoryStatusResponse{Status: "success"}, nil
}

func (s testInventoryServer) RestockStock(ctx context.Context, req *inventorypb.RestockStockRequest) (*inventorypb.InventoryStatusResponse, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, item := range req.GetItems() {
			var inv models.SkuInventory
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&inv, "sku_id = ?", item.GetSkuId()).Error; err != nil {
				return err
			}
			inv.Available += int(item.GetQuantity())
			if err := tx.Save(&inv).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &inventorypb.InventoryStatusResponse{Status: "success"}, nil
}

type testPromotionServer struct {
	promotionpb.UnimplementedPromotionInternalServiceServer
	db *gorm.DB
}

func (s testPromotionServer) ListCouponCandidates(ctx context.Context, req *promotionpb.ListCouponCandidatesRequest) (*promotionpb.ListCouponCandidatesResponse, error) {
	var userCoupons []models.UserCoupon
	if err := s.db.WithContext(ctx).Preload("Coupon").Where("user_id = ?", req.GetUserId()).Order("id asc").Find(&userCoupons).Error; err != nil {
		return nil, err
	}
	out := &promotionpb.ListCouponCandidatesResponse{Candidates: make([]*promotionpb.CouponCandidate, 0, len(userCoupons))}
	for _, uc := range userCoupons {
		discount, available, reason := couponCandidate(uc, int(req.GetSubtotal()))
		out.Candidates = append(out.Candidates, &promotionpb.CouponCandidate{
			UserCouponId:   uint64(uc.ID),
			Available:      available,
			Reason:         reason,
			DiscountAmount: int64(discount),
		})
	}
	return out, nil
}

func (s testPromotionServer) LockCoupon(ctx context.Context, req *promotionpb.LockCouponRequest) (*promotionpb.LockCouponResponse, error) {
	discount := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var uc models.UserCoupon
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Coupon").First(&uc, "id = ? AND user_id = ?", req.GetUserCouponId(), req.GetUserId()).Error; err != nil {
			return err
		}
		var available bool
		var reason string
		discount, available, reason = couponCandidate(uc, int(req.GetSubtotal()))
		if !available {
			return fmt.Errorf("%s", reason)
		}
		now := time.Now()
		return tx.Model(&models.UserCoupon{}).Where("id = ?", uc.ID).Updates(map[string]interface{}{
			"status":          models.UserCouponStatusLocked,
			"locked_order_id": req.GetOrderId(),
			"locked_at":       &now,
		}).Error
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &promotionpb.LockCouponResponse{DiscountAmount: int64(discount)}, nil
}

func (s testPromotionServer) ReleaseCoupon(ctx context.Context, req *promotionpb.ReleaseCouponRequest) (*promotionpb.PromotionStatusResponse, error) {
	err := s.db.WithContext(ctx).Model(&models.UserCoupon{}).
		Where("id = ? AND locked_order_id = ? AND status = ?", req.GetUserCouponId(), req.GetOrderId(), models.UserCouponStatusLocked).
		Updates(map[string]interface{}{"status": models.UserCouponStatusAvailable, "locked_order_id": "", "locked_at": nil}).Error
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &promotionpb.PromotionStatusResponse{Status: "success"}, nil
}

type testOrderServer struct {
	orderpb.UnimplementedOrderInternalServiceServer
	db *gorm.DB
}

func (s testOrderServer) GetPaymentSource(ctx context.Context, req *orderpb.GetPaymentSourceRequest) (*orderpb.OrderPaymentSource, error) {
	var order models.Order
	query := s.db.WithContext(ctx).Where("id = ?", req.GetOrderId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	if err := query.First(&order).Error; err != nil {
		return nil, status.Error(codes.NotFound, "order not found")
	}
	return &orderpb.OrderPaymentSource{
		OrderId:      order.ID,
		UserId:       uint64(order.UserID),
		TotalAmount:  int64(order.TotalAmount),
		Status:       int32(order.Status),
		PayStatus:    int32(order.PayStatus),
		UserCouponId: uint64(order.UserCouponID),
		PayExpireAt:  timePtr(order.PayExpireAt),
	}, nil
}

func (s testOrderServer) GetRefundSource(ctx context.Context, req *orderpb.GetRefundSourceRequest) (*orderpb.OrderRefundSource, error) {
	var order models.Order
	query := s.db.WithContext(ctx).Preload("Items").Where("id = ?", req.GetOrderId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	if err := query.First(&order).Error; err != nil {
		return nil, status.Error(codes.NotFound, "order not found")
	}
	items := make([]*orderpb.OrderRefundItem, 0, len(order.Items))
	for _, item := range order.Items {
		refundable := item.PayableAmount - item.RefundedAmount
		if refundable < 0 {
			refundable = 0
		}
		qty := 0
		if item.PayableAmount > 0 && refundable > 0 {
			qty = refundable * item.Quantity / item.PayableAmount
			if qty <= 0 {
				qty = 1
			}
		}
		items = append(items, &orderpb.OrderRefundItem{
			OrderItemId:        uint64(item.ID),
			SkuId:              uint64(item.SkuID),
			Quantity:           int32(item.Quantity),
			PayableAmount:      int64(item.PayableAmount),
			RefundedAmount:     int64(item.RefundedAmount),
			RefundableQuantity: int32(qty),
			RefundableAmount:   int64(refundable),
		})
	}
	return &orderpb.OrderRefundSource{
		OrderId:         order.ID,
		UserId:          uint64(order.UserID),
		TotalAmount:     int64(order.TotalAmount),
		Status:          int32(order.Status),
		PayStatus:       int32(order.PayStatus),
		AfterSaleStatus: int32(order.AfterSaleStatus),
		Items:           items,
	}, nil
}

func (s testOrderServer) GetReviewEligibility(ctx context.Context, req *orderpb.GetReviewEligibilityRequest) (*orderpb.ReviewEligibility, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&models.Order{}).
		Joins("JOIN order_items ON order_items.order_id = orders.id").
		Where("orders.id = ? AND orders.user_id = ? AND orders.status = ? AND order_items.sku_id = ?", req.GetOrderId(), req.GetUserId(), models.OrderStatusCompleted, req.GetSkuId()).
		Count(&count).Error
	if err != nil {
		return nil, err
	}
	return &orderpb.ReviewEligibility{Eligible: count > 0}, nil
}

func (s testOrderServer) CancelPendingOrder(ctx context.Context, req *orderpb.CancelPendingOrderRequest) (*orderpb.CancelPendingOrderResponse, error) {
	var order models.Order
	if err := s.db.WithContext(ctx).First(&order, "id = ?", req.GetOrderId()).Error; err != nil {
		return nil, status.Error(codes.NotFound, "order not found")
	}
	canceled := order.Status == models.OrderStatusPendingPayment
	if canceled {
		order.Status = models.OrderStatusCanceled
		if err := s.db.WithContext(ctx).Save(&order).Error; err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
	}
	return &orderpb.CancelPendingOrderResponse{OrderId: order.ID, Status: int32(order.Status), Canceled: canceled}, nil
}

func (s testOrderServer) ListExpiredPendingOrders(ctx context.Context, req *orderpb.ListExpiredPendingOrdersRequest) (*orderpb.ListExpiredPendingOrdersResponse, error) {
	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = 100
	}
	var orders []models.Order
	if err := s.db.WithContext(ctx).Select("id").Where("status = ? AND pay_expire_at < ?", models.OrderStatusPendingPayment, time.Now()).Limit(limit).Find(&orders).Error; err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(orders))
	for _, order := range orders {
		ids = append(ids, order.ID)
	}
	return &orderpb.ListExpiredPendingOrdersResponse{OrderIds: ids}, nil
}

func (s testOrderServer) CreateSeckillOrder(ctx context.Context, req *orderpb.CreateSeckillOrderRequest) (*orderpb.OrderStatusResponse, error) {
	order := models.Order{
		ID:              req.GetOrderId(),
		UserID:          uint(req.GetUserId()),
		TotalAmount:     int(req.GetPrice()) * int(req.GetQuantity()),
		PayableAmount:   int(req.GetPrice()) * int(req.GetQuantity()),
		Status:          models.OrderStatusPendingPayment,
		PayStatus:       models.PayStatusUnpaid,
		PayExpireAt:     timeFromProto(req.GetPayExpireAt()),
		AfterSaleStatus: models.AfterSaleStatusNone,
		Items: []models.OrderItem{{
			SkuID:         uint(req.GetSkuId()),
			Quantity:      int(req.GetQuantity()),
			Price:         int(req.GetPrice()),
			PayableAmount: int(req.GetPrice()) * int(req.GetQuantity()),
		}},
	}
	if err := s.db.WithContext(ctx).Create(&order).Error; err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

func (s testOrderServer) ApplyRefund(context.Context, *orderpb.ApplyRefundRequest) (*orderpb.OrderStatusResponse, error) {
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

func (s testOrderServer) CompleteRefund(context.Context, *orderpb.CompleteRefundRequest) (*orderpb.OrderStatusResponse, error) {
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

func (s testOrderServer) RejectRefund(context.Context, *orderpb.RejectRefundRequest) (*orderpb.OrderStatusResponse, error) {
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

type testPaymentServer struct {
	paymentpb.UnimplementedPaymentInternalServiceServer
	db *gorm.DB
}

func (s testPaymentServer) GetPaymentByOrder(ctx context.Context, req *paymentpb.GetPaymentByOrderRequest) (*paymentpb.PaymentOrder, error) {
	var payment models.PaymentOrder
	if err := s.db.WithContext(ctx).First(&payment, "order_id = ?", req.GetOrderId()).Error; err != nil {
		return nil, status.Error(codes.NotFound, "payment not found")
	}
	return paymentToProto(payment), nil
}

type testAfterSaleServer struct {
	aftersalepb.UnimplementedAfterSaleInternalServiceServer
	db *gorm.DB
}

func (s testAfterSaleServer) GetPendingAfterSaleCount(ctx context.Context, _ *aftersalepb.GetPendingAfterSaleCountRequest) (*aftersalepb.PendingAfterSaleCount, error) {
	var count int64
	if err := s.db.WithContext(ctx).Model(&models.AfterSaleOrder{}).Where("status = ?", models.AfterSaleStatusApplying).Count(&count).Error; err != nil {
		return nil, err
	}
	return &aftersalepb.PendingAfterSaleCount{Count: count}, nil
}

func (s testAfterSaleServer) ListAllRefunds(ctx context.Context, _ *aftersalepb.ListAllRefundsRequest) (*aftersalepb.ListAllRefundsResponse, error) {
	var refunds []models.RefundOrder
	if err := s.db.WithContext(ctx).Order("created_at desc").Find(&refunds).Error; err != nil {
		return nil, err
	}
	out := &aftersalepb.ListAllRefundsResponse{RefundOrders: make([]*aftersalepb.RefundOrder, 0, len(refunds))}
	for _, refund := range refunds {
		out.RefundOrders = append(out.RefundOrders, refundToProto(refund))
	}
	return out, nil
}

func (s testAfterSaleServer) GetAfterSalesByOrder(ctx context.Context, req *aftersalepb.GetAfterSalesByOrderRequest) (*aftersalepb.GetAfterSalesByOrderResponse, error) {
	var afterSales []models.AfterSaleOrder
	if err := s.db.WithContext(ctx).Where("order_id = ?", req.GetOrderId()).Find(&afterSales).Error; err != nil {
		return nil, err
	}
	var refunds []models.RefundOrder
	if err := s.db.WithContext(ctx).Where("order_id = ?", req.GetOrderId()).Find(&refunds).Error; err != nil {
		return nil, err
	}
	out := &aftersalepb.GetAfterSalesByOrderResponse{
		AfterSales:   make([]*aftersalepb.AfterSaleOrder, 0, len(afterSales)),
		RefundOrders: make([]*aftersalepb.RefundOrder, 0, len(refunds)),
	}
	for _, afterSale := range afterSales {
		out.AfterSales = append(out.AfterSales, afterSaleToProto(afterSale))
	}
	for _, refund := range refunds {
		out.RefundOrders = append(out.RefundOrders, refundToProto(refund))
	}
	return out, nil
}

type testCartServer struct {
	cartpb.UnimplementedCartInternalServiceServer
	db *gorm.DB
}

func (s testCartServer) ClearItems(ctx context.Context, req *cartpb.ClearItemsRequest) (*cartpb.CartStatusResponse, error) {
	skuIDs := make([]uint, 0, len(req.GetSkuIds()))
	for _, skuID := range req.GetSkuIds() {
		skuIDs = append(skuIDs, uint(skuID))
	}
	if len(skuIDs) > 0 {
		if err := s.db.WithContext(ctx).Where("user_id = ? AND sku_id IN ?", req.GetUserId(), skuIDs).Delete(&models.CartItem{}).Error; err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
	}
	return &cartpb.CartStatusResponse{Status: "success"}, nil
}

func couponCandidate(uc models.UserCoupon, subtotal int) (int, bool, string) {
	if uc.Status != models.UserCouponStatusAvailable {
		return 0, false, "优惠券不可用"
	}
	now := time.Now()
	if !uc.Coupon.StartTime.IsZero() && now.Before(uc.Coupon.StartTime) {
		return 0, false, "优惠券未开始"
	}
	if !uc.Coupon.EndTime.IsZero() && now.After(uc.Coupon.EndTime) {
		return 0, false, "优惠券已过期"
	}
	if subtotal < uc.Coupon.MinAmount {
		return 0, false, "未满足使用门槛"
	}
	discount := 0
	switch uc.Coupon.Type {
	case 1, 3:
		discount = uc.Coupon.Value
	case 2:
		discount = subtotal * (100 - uc.Coupon.Value) / 100
	}
	if discount > subtotal {
		discount = subtotal
	}
	return discount, true, ""
}

func skuToProto(sku models.Sku) *productpb.Sku {
	out := &productpb.Sku{
		Id:          uint64(sku.ID),
		SpuId:       uint64(sku.SpuID),
		Title:       sku.Title,
		Specs:       sku.Specs,
		Price:       int64(sku.Price),
		Stock:       int32(sku.Stock),
		SalesVolume: int32(sku.SalesVolume),
		CreatedAt:   timeValue(sku.CreatedAt),
		UpdatedAt:   timeValue(sku.UpdatedAt),
	}
	if sku.Spu != nil {
		out.Spu = &productpb.Spu{
			Id:          uint64(sku.Spu.ID),
			CategoryId:  uint64(sku.Spu.CategoryID),
			Name:        sku.Spu.Name,
			Subtitle:    sku.Spu.Subtitle,
			Description: sku.Spu.Description,
			MainImage:   sku.Spu.MainImage,
			Images:      sku.Spu.Images,
			DetailHtml:  sku.Spu.DetailHTML,
			Status:      int32(sku.Spu.Status),
			CreatedAt:   timeValue(sku.Spu.CreatedAt),
			UpdatedAt:   timeValue(sku.Spu.UpdatedAt),
			IsSeckill:   sku.Spu.IsSeckill,
		}
	}
	return out
}

func reviewToProto(review models.ProductReview) *productpb.ProductReview {
	return &productpb.ProductReview{
		Id:        uint64(review.ID),
		UserId:    uint64(review.UserID),
		Username:  review.Username,
		SpuId:     uint64(review.SpuID),
		SkuId:     uint64(review.SkuID),
		OrderId:   review.OrderID,
		Rating:    int32(review.Rating),
		Comment:   review.Comment,
		Images:    review.Images,
		Status:    int32(review.Status),
		CreatedAt: timeValue(review.CreatedAt),
	}
}

func reservationToProto(reservation models.InventoryReservation) *inventorypb.InventoryReservation {
	return &inventorypb.InventoryReservation{
		Id:        reservation.ID,
		OrderId:   reservation.OrderID,
		UserId:    uint64(reservation.UserID),
		SkuId:     uint64(reservation.SkuID),
		Quantity:  int32(reservation.Quantity),
		Status:    int32(reservation.Status),
		ExpireAt:  timeValue(reservation.ExpireAt),
		CreatedAt: timeValue(reservation.CreatedAt),
		UpdatedAt: timeValue(reservation.UpdatedAt),
	}
}

func paymentToProto(payment models.PaymentOrder) *paymentpb.PaymentOrder {
	return &paymentpb.PaymentOrder{
		Id:             payment.ID,
		OrderId:        payment.OrderID,
		UserId:         uint64(payment.UserID),
		Channel:        int32(payment.Channel),
		Amount:         int64(payment.Amount),
		Currency:       payment.Currency,
		Status:         int32(payment.Status),
		ChannelTradeNo: payment.ChannelTradeNo,
		PayUrl:         payment.PayURL,
		IdempotencyKey: payment.IdempotencyKey,
		PaidAt:         timePtr(payment.PaidAt),
		Version:        int32(payment.Version),
		CreatedAt:      timeValue(payment.CreatedAt),
		UpdatedAt:      timeValue(payment.UpdatedAt),
	}
}

func afterSaleToProto(afterSale models.AfterSaleOrder) *aftersalepb.AfterSaleOrder {
	return &aftersalepb.AfterSaleOrder{
		Id:               afterSale.ID,
		OrderId:          afterSale.OrderID,
		UserId:           uint64(afterSale.UserID),
		Type:             int32(afterSale.Type),
		Status:           int32(afterSale.Status),
		Reason:           afterSale.Reason,
		ProofUrls:        afterSale.ProofURLs,
		ApplyAmount:      int64(afterSale.ApplyAmount),
		ApprovedAmount:   int64(afterSale.ApprovedAmount),
		RefundId:         afterSale.RefundID,
		ReturnTrackingNo: afterSale.ReturnTrackingNo,
		Version:          int32(afterSale.Version),
		CreatedAt:        timeValue(afterSale.CreatedAt),
		UpdatedAt:        timeValue(afterSale.UpdatedAt),
	}
}

func refundToProto(refund models.RefundOrder) *aftersalepb.RefundOrder {
	return &aftersalepb.RefundOrder{
		Id:              refund.ID,
		PaymentOrderId:  refund.PaymentOrderID,
		OrderId:         refund.OrderID,
		AfterSaleId:     refund.AfterSaleID,
		Amount:          int64(refund.Amount),
		Reason:          refund.Reason,
		Status:          int32(refund.Status),
		ChannelRefundNo: refund.ChannelRefundNo,
		IdempotencyKey:  refund.IdempotencyKey,
		RefundedAt:      timePtr(refund.RefundedAt),
		CreatedAt:       timeValue(refund.CreatedAt),
		UpdatedAt:       timeValue(refund.UpdatedAt),
	}
}

func timeValue(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func timePtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return timestamppb.New(*t)
}

func timeFromProto(t *timestamppb.Timestamp) *time.Time {
	if t == nil {
		return nil
	}
	out := t.AsTime()
	return &out
}
