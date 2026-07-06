package grpcserver

import (
	"context"
	"fmt"
	"time"

	"GoShop/api/gen/aftersalepb"
	"GoShop/api/gen/inventorypb"
	"GoShop/api/gen/orderpb"
	"GoShop/api/gen/paymentpb"
	"GoShop/api/gen/productpb"
	"GoShop/api/gen/userpb"
	"GoShop/core"
	inventoryservice "GoShop/internal/inventory"
	"GoShop/models"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

func readDB() *gorm.DB {
	if core.ReplicaDB != nil {
		return core.ReplicaDB
	}
	return core.DB
}

func missingDB() error {
	return status.Error(codes.Unavailable, "database not initialized")
}

type addressServer struct {
	userpb.UnimplementedAddressServiceServer
}

func (addressServer) GetAddressSnapshot(ctx context.Context, req *userpb.GetAddressSnapshotRequest) (*userpb.AddressSnapshot, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	query := db.WithContext(ctx).Where("id = ?", req.GetAddressId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	var address models.Address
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

type productServer struct {
	productpb.UnimplementedProductInternalServiceServer
}

func (productServer) GetSku(ctx context.Context, req *productpb.GetSkuRequest) (*productpb.Sku, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var sku models.Sku
	if err := db.WithContext(ctx).Preload("Spu").Where("id = ?", req.GetSkuId()).First(&sku).Error; err != nil {
		return nil, status.Error(codes.NotFound, "sku not found")
	}
	return skuToProto(sku), nil
}

func (productServer) GetCartSummary(ctx context.Context, req *productpb.GetCartSummaryRequest) (*productpb.ProductCartSummary, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var sku models.Sku
	if err := db.WithContext(ctx).Where("id = ?", req.GetSkuId()).First(&sku).Error; err != nil {
		return nil, status.Error(codes.NotFound, "sku not found")
	}
	var spu models.Spu
	if err := db.WithContext(ctx).Where("id = ?", sku.SpuID).First(&spu).Error; err != nil {
		return nil, status.Error(codes.NotFound, "spu not found")
	}
	var category models.Category
	_ = db.WithContext(ctx).Select("name").First(&category, "id = ?", spu.CategoryID).Error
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

func (productServer) ListReviewsByOrder(ctx context.Context, req *productpb.ListReviewsByOrderRequest) (*productpb.ListReviewsByOrderResponse, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	query := db.WithContext(ctx).Where("order_id = ?", req.GetOrderId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	var reviews []models.ProductReview
	if err := query.Order("created_at desc").Find(&reviews).Error; err != nil {
		return nil, err
	}
	resp := &productpb.ListReviewsByOrderResponse{Reviews: make([]*productpb.ProductReview, 0, len(reviews))}
	for _, review := range reviews {
		resp.Reviews = append(resp.Reviews, reviewToProto(review))
	}
	return resp, nil
}

type orderServer struct {
	orderpb.UnimplementedOrderInternalServiceServer
}

func (orderServer) GetPaymentSource(ctx context.Context, req *orderpb.GetPaymentSourceRequest) (*orderpb.OrderPaymentSource, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	query := db.WithContext(ctx).Where("id = ?", req.GetOrderId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	var order models.Order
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

func (orderServer) GetRefundSource(ctx context.Context, req *orderpb.GetRefundSourceRequest) (*orderpb.OrderRefundSource, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	query := db.WithContext(ctx).Preload("Items").Where("id = ?", req.GetOrderId())
	if req.GetUserId() > 0 {
		query = query.Where("user_id = ?", req.GetUserId())
	}
	var order models.Order
	if err := query.First(&order).Error; err != nil {
		return nil, status.Error(codes.NotFound, "order not found")
	}
	items := make([]*orderpb.OrderRefundItem, 0, len(order.Items))
	for _, item := range order.Items {
		refundable := item.PayableAmount - item.RefundedAmount
		if refundable < 0 {
			refundable = 0
		}
		refundableQty := 0
		if item.Quantity > 0 && item.PayableAmount > 0 && refundable > 0 {
			refundableQty = refundable * item.Quantity / item.PayableAmount
			if refundableQty <= 0 {
				refundableQty = 1
			}
		}
		items = append(items, &orderpb.OrderRefundItem{
			OrderItemId:        uint64(item.ID),
			SkuId:              uint64(item.SkuID),
			Quantity:           int32(item.Quantity),
			PayableAmount:      int64(item.PayableAmount),
			RefundedAmount:     int64(item.RefundedAmount),
			RefundableQuantity: int32(refundableQty),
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

func (orderServer) GetReviewEligibility(ctx context.Context, req *orderpb.GetReviewEligibilityRequest) (*orderpb.ReviewEligibility, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var count int64
	err := db.WithContext(ctx).Model(&models.Order{}).
		Joins("JOIN order_items ON order_items.order_id = orders.id").
		Where("orders.id = ? AND orders.user_id = ? AND orders.status = ? AND order_items.sku_id = ?",
			req.GetOrderId(), req.GetUserId(), models.OrderStatusCompleted, req.GetSkuId()).
		Count(&count).Error
	if err != nil {
		return nil, err
	}
	return &orderpb.ReviewEligibility{Eligible: count > 0}, nil
}

type inventoryServer struct {
	inventorypb.UnimplementedInventoryInternalServiceServer
}

func (inventoryServer) ListReservations(ctx context.Context, req *inventorypb.ListReservationsRequest) (*inventorypb.ListReservationsResponse, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var reservations []models.InventoryReservation
	if err := db.WithContext(ctx).Where("order_id = ?", req.GetOrderId()).Order("created_at asc").Find(&reservations).Error; err != nil {
		return nil, err
	}
	resp := &inventorypb.ListReservationsResponse{Reservations: make([]*inventorypb.InventoryReservation, 0, len(reservations))}
	for _, reservation := range reservations {
		resp.Reservations = append(resp.Reservations, reservationToProto(reservation))
	}
	return resp, nil
}

func (inventoryServer) GetSkuInventory(ctx context.Context, req *inventorypb.GetSkuInventoryRequest) (*inventorypb.SkuInventory, error) {
	db := core.DB
	if db == nil {
		db = readDB()
	}
	if db == nil {
		return nil, missingDB()
	}
	stock, err := inventoryservice.NewService(db).GetAvailableStock(db.WithContext(ctx), uint(req.GetSkuId()))
	if err != nil {
		return nil, status.Error(codes.NotFound, "sku inventory not found")
	}
	return &inventorypb.SkuInventory{Available: int32(stock)}, nil
}

type paymentServer struct {
	paymentpb.UnimplementedPaymentInternalServiceServer
}

func (paymentServer) GetPaymentByOrder(ctx context.Context, req *paymentpb.GetPaymentByOrderRequest) (*paymentpb.PaymentOrder, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var payment models.PaymentOrder
	if err := db.WithContext(ctx).Where("order_id = ?", req.GetOrderId()).Order("created_at desc").First(&payment).Error; err != nil {
		return nil, status.Error(codes.NotFound, "payment not found")
	}
	return paymentToProto(payment), nil
}

type afterSaleServer struct {
	aftersalepb.UnimplementedAfterSaleInternalServiceServer
}

func (afterSaleServer) GetAfterSalesByOrder(ctx context.Context, req *aftersalepb.GetAfterSalesByOrderRequest) (*aftersalepb.GetAfterSalesByOrderResponse, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var afterSales []models.AfterSaleOrder
	if err := db.WithContext(ctx).Preload("Items").Where("order_id = ?", req.GetOrderId()).Order("created_at desc").Find(&afterSales).Error; err != nil {
		return nil, err
	}
	var refunds []models.RefundOrder
	if err := db.WithContext(ctx).Where("order_id = ?", req.GetOrderId()).Order("created_at desc").Find(&refunds).Error; err != nil {
		return nil, err
	}
	resp := &aftersalepb.GetAfterSalesByOrderResponse{
		AfterSales:   make([]*aftersalepb.AfterSaleOrder, 0, len(afterSales)),
		RefundOrders: make([]*aftersalepb.RefundOrder, 0, len(refunds)),
	}
	for _, afterSale := range afterSales {
		resp.AfterSales = append(resp.AfterSales, afterSaleToProto(afterSale))
	}
	for _, refund := range refunds {
		resp.RefundOrders = append(resp.RefundOrders, refundToProto(refund))
	}
	return resp, nil
}

func (afterSaleServer) GetPendingAfterSaleCount(ctx context.Context, _ *aftersalepb.GetPendingAfterSaleCountRequest) (*aftersalepb.PendingAfterSaleCount, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var count int64
	if err := db.WithContext(ctx).Model(&models.AfterSaleOrder{}).Where("status = ?", models.AfterSaleStatusApplying).Count(&count).Error; err != nil {
		return nil, err
	}
	return &aftersalepb.PendingAfterSaleCount{Count: count}, nil
}

func (afterSaleServer) ListAllRefunds(ctx context.Context, _ *aftersalepb.ListAllRefundsRequest) (*aftersalepb.ListAllRefundsResponse, error) {
	db := readDB()
	if db == nil {
		return nil, missingDB()
	}
	var refunds []models.RefundOrder
	if err := db.WithContext(ctx).Find(&refunds).Error; err != nil {
		return nil, err
	}
	resp := &aftersalepb.ListAllRefundsResponse{RefundOrders: make([]*aftersalepb.RefundOrder, 0, len(refunds))}
	for _, refund := range refunds {
		resp.RefundOrders = append(resp.RefundOrders, refundToProto(refund))
	}
	return resp, nil
}

func skuToProto(sku models.Sku) *productpb.Sku {
	resp := &productpb.Sku{
		Id:          uint64(sku.ID),
		SpuId:       uint64(sku.SpuID),
		Title:       sku.Title,
		Specs:       sku.Specs,
		Price:       int64(sku.Price),
		Stock:       int32(sku.Stock),
		SalesVolume: int32(sku.SalesVolume),
		CreatedAt:   timestamppb.New(sku.CreatedAt),
		UpdatedAt:   timestamppb.New(sku.UpdatedAt),
	}
	if sku.Spu != nil {
		resp.Spu = &productpb.Spu{
			Id:          uint64(sku.Spu.ID),
			CategoryId:  uint64(sku.Spu.CategoryID),
			Name:        sku.Spu.Name,
			Subtitle:    sku.Spu.Subtitle,
			Description: sku.Spu.Description,
			MainImage:   sku.Spu.MainImage,
			Images:      sku.Spu.Images,
			DetailHtml:  sku.Spu.DetailHTML,
			Status:      int32(sku.Spu.Status),
			CreatedAt:   timestamppb.New(sku.Spu.CreatedAt),
			UpdatedAt:   timestamppb.New(sku.Spu.UpdatedAt),
			IsSeckill:   sku.Spu.IsSeckill,
		}
	}
	return resp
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
		CreatedAt: timestamppb.New(review.CreatedAt),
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
		ExpireAt:  timestamppb.New(reservation.ExpireAt),
		CreatedAt: timestamppb.New(reservation.CreatedAt),
		UpdatedAt: timestamppb.New(reservation.UpdatedAt),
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
		CreatedAt:      timestamppb.New(payment.CreatedAt),
		UpdatedAt:      timestamppb.New(payment.UpdatedAt),
	}
}

func afterSaleToProto(afterSale models.AfterSaleOrder) *aftersalepb.AfterSaleOrder {
	resp := &aftersalepb.AfterSaleOrder{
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
		CreatedAt:        timestamppb.New(afterSale.CreatedAt),
		UpdatedAt:        timestamppb.New(afterSale.UpdatedAt),
		Items:            make([]*aftersalepb.AfterSaleItem, 0, len(afterSale.Items)),
	}
	for _, item := range afterSale.Items {
		resp.Items = append(resp.Items, &aftersalepb.AfterSaleItem{
			Id:                  uint64(item.ID),
			AfterSaleId:         item.AfterSaleID,
			OrderItemId:         uint64(item.OrderItemID),
			SkuId:               uint64(item.SkuID),
			Quantity:            int32(item.Quantity),
			MaxRefundableAmount: int64(item.MaxRefundableAmount),
			ApplyAmount:         int64(item.ApplyAmount),
			ApprovedAmount:      int64(item.ApprovedAmount),
			CreatedAt:           timestamppb.New(item.CreatedAt),
		})
	}
	return resp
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
		CreatedAt:       timestamppb.New(refund.CreatedAt),
		UpdatedAt:       timestamppb.New(refund.UpdatedAt),
	}
}

func timePtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}
