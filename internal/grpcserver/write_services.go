package grpcserver

import (
	"context"
	"time"

	"GoShop/api/gen/cartpb"
	"GoShop/api/gen/inventorypb"
	"GoShop/api/gen/orderpb"
	"GoShop/api/gen/promotionpb"
	"GoShop/core"
	"GoShop/internal/inventory"
	ordersvc "GoShop/internal/order"
	"GoShop/internal/promotion"
	"GoShop/models"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

func writeDB() *gorm.DB {
	return core.DB
}

func (orderServer) CancelPendingOrder(ctx context.Context, req *orderpb.CancelPendingOrderRequest) (*orderpb.CancelPendingOrderResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	var before models.Order
	if err := db.WithContext(ctx).Select("id", "status").First(&before, "id = ?", req.GetOrderId()).Error; err != nil {
		return nil, status.Error(codes.NotFound, "order not found")
	}
	reason := req.GetReason()
	if reason == "" {
		reason = "支付超时自动取消并释放库存"
	}
	if err := ordersvc.NewService(db.WithContext(ctx)).CancelPendingOrder(req.GetOrderId(), reason); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	var after models.Order
	if err := db.WithContext(ctx).Select("id", "status").First(&after, "id = ?", req.GetOrderId()).Error; err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &orderpb.CancelPendingOrderResponse{
		OrderId:  req.GetOrderId(),
		Status:   int32(after.Status),
		Canceled: before.Status == models.OrderStatusPendingPayment && after.Status == models.OrderStatusCanceled,
	}, nil
}

func (orderServer) ListExpiredPendingOrders(ctx context.Context, req *orderpb.ListExpiredPendingOrdersRequest) (*orderpb.ListExpiredPendingOrdersResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	ids, err := ordersvc.NewService(db.WithContext(ctx)).ListExpiredPendingOrders(int(req.GetLimit()))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &orderpb.ListExpiredPendingOrdersResponse{OrderIds: ids}, nil
}

func (orderServer) CreateSeckillOrder(ctx context.Context, req *orderpb.CreateSeckillOrderRequest) (*orderpb.OrderStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	err := ordersvc.NewService(db.WithContext(ctx)).CreateSeckillOrder(ordersvc.SeckillCreateRequest{
		OrderID:     req.GetOrderId(),
		UserID:      uint(req.GetUserId()),
		SkuID:       uint(req.GetSkuId()),
		Price:       int(req.GetPrice()),
		Quantity:    int(req.GetQuantity()),
		PayExpireAt: protoTimeValue(req.GetPayExpireAt()),
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

func (orderServer) ApplyRefund(ctx context.Context, req *orderpb.ApplyRefundRequest) (*orderpb.OrderStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	if err := ordersvc.NewService(db.WithContext(ctx)).ApplyRefund(req.GetOrderId(), uint(req.GetUserId()), req.GetReason(), req.GetProof()); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

func (orderServer) CompleteRefund(ctx context.Context, req *orderpb.CompleteRefundRequest) (*orderpb.OrderStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	items := make([]ordersvc.RefundCompleteItem, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		items = append(items, ordersvc.RefundCompleteItem{OrderItemID: uint(item.GetOrderItemId()), Amount: int(item.GetAmount())})
	}
	if err := ordersvc.NewService(db.WithContext(ctx)).CompleteRefund(req.GetOrderId(), items, req.GetRemark()); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

func (orderServer) RejectRefund(ctx context.Context, req *orderpb.RejectRefundRequest) (*orderpb.OrderStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	if err := ordersvc.NewService(db.WithContext(ctx)).RejectRefund(req.GetOrderId()); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &orderpb.OrderStatusResponse{Status: "success"}, nil
}

func (inventoryServer) ReserveStock(ctx context.Context, req *inventorypb.ReserveStockRequest) (*inventorypb.InventoryStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	items := make([]inventory.ReserveItem, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		items = append(items, inventory.ReserveItem{SkuID: uint(item.GetSkuId()), Quantity: int(item.GetQty())})
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return inventory.NewService(tx).ReserveStock(tx, req.GetOrderId(), uint(req.GetUserId()), items, time.Now().Add(30*time.Minute))
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &inventorypb.InventoryStatusResponse{Status: "success"}, nil
}

func (inventoryServer) ReleaseStock(ctx context.Context, req *inventorypb.ReleaseStockRequest) (*inventorypb.InventoryStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return inventory.NewService(tx).ReleaseOrderReservations(tx, req.GetOrderId())
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &inventorypb.InventoryStatusResponse{Status: "success"}, nil
}

func (inventoryServer) RestockStock(ctx context.Context, req *inventorypb.RestockStockRequest) (*inventorypb.InventoryStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	if req.GetOrderId() == "" || len(req.GetItems()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "missing orderId or items")
	}
	sourceID, err := inventory.RestockSourceID(req.GetRefundId(), req.GetAfterSaleId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	items := make([]inventory.RestockItem, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		items = append(items, inventory.RestockItem{SkuID: uint(item.GetSkuId()), Quantity: int(item.GetQuantity())})
	}
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return inventory.NewService(tx).RestockItemsForOrder(tx, req.GetOrderId(), sourceID, items)
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &inventorypb.InventoryStatusResponse{Status: "success"}, nil
}

type promotionServer struct {
	promotionpb.UnimplementedPromotionInternalServiceServer
}

func (promotionServer) ListCouponCandidates(ctx context.Context, req *promotionpb.ListCouponCandidatesRequest) (*promotionpb.ListCouponCandidatesResponse, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	candidates := promotion.NewService(db.WithContext(ctx)).CouponCandidates(uint(req.GetUserId()), uint(req.GetSelectedUserCouponId()), int(req.GetSubtotal()))
	resp := &promotionpb.ListCouponCandidatesResponse{Candidates: make([]*promotionpb.CouponCandidate, 0, len(candidates))}
	for _, candidate := range candidates {
		resp.Candidates = append(resp.Candidates, &promotionpb.CouponCandidate{
			UserCouponId:   uint64(candidate.UserCouponID),
			Available:      candidate.Available,
			Reason:         candidate.Reason,
			DiscountAmount: int64(candidate.DiscountAmount),
		})
	}
	return resp, nil
}

func (promotionServer) LockCoupon(ctx context.Context, req *promotionpb.LockCouponRequest) (*promotionpb.LockCouponResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	discount := 0
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		discount, err = promotion.NewService(tx).LockCouponForOrder(tx, uint(req.GetUserId()), uint(req.GetUserCouponId()), req.GetOrderId(), int(req.GetSubtotal()))
		return err
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &promotionpb.LockCouponResponse{DiscountAmount: int64(discount)}, nil
}

func (promotionServer) ReleaseCoupon(ctx context.Context, req *promotionpb.ReleaseCouponRequest) (*promotionpb.PromotionStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return promotion.NewService(tx).ReleaseCouponLock(tx, uint(req.GetUserCouponId()), req.GetOrderId())
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &promotionpb.PromotionStatusResponse{Status: "success"}, nil
}

type cartServer struct {
	cartpb.UnimplementedCartInternalServiceServer
}

func (cartServer) ClearItems(ctx context.Context, req *cartpb.ClearItemsRequest) (*cartpb.CartStatusResponse, error) {
	db := writeDB()
	if db == nil {
		return nil, missingDB()
	}
	skuIDs := make([]uint, 0, len(req.GetSkuIds()))
	for _, skuID := range req.GetSkuIds() {
		skuIDs = append(skuIDs, uint(skuID))
	}
	if len(skuIDs) == 0 {
		return &cartpb.CartStatusResponse{Status: "success"}, nil
	}
	if err := db.WithContext(ctx).Where("user_id = ? AND sku_id IN ?", req.GetUserId(), skuIDs).Delete(&models.CartItem{}).Error; err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &cartpb.CartStatusResponse{Status: "success"}, nil
}

func protoTimeValue(in *timestamppb.Timestamp) time.Time {
	if in == nil {
		return time.Time{}
	}
	return in.AsTime()
}
