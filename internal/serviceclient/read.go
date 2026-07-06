package serviceclient

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"GoShop/api/gen/aftersalepb"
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
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

const timeout = 2 * time.Second

type grpcConnKey struct {
	service string
	addr    string
}

var grpcConnCache sync.Map

type AddressSnapshot struct {
	ID            uint   `json:"id"`
	UserID        uint   `json:"userId"`
	ReceiverName  string `json:"receiverName"`
	ReceiverPhone string `json:"receiverPhone"`
	Province      string `json:"province"`
	City          string `json:"city"`
	District      string `json:"district"`
	DetailAddress string `json:"detailAddress"`
	FullAddress   string `json:"fullAddress"`
}

type ProductCartSummary struct {
	SkuID        uint   `json:"skuId"`
	SpuID        uint   `json:"spuId"`
	SpuName      string `json:"spuName"`
	SkuName      string `json:"skuName"`
	CategoryName string `json:"categoryName"`
	Price        int    `json:"price"`
	Image        string `json:"image"`
}

type OrderPaymentSource struct {
	OrderID      string     `json:"orderId"`
	UserID       uint       `json:"userId"`
	TotalAmount  int        `json:"totalAmount"`
	Status       int        `json:"status"`
	PayStatus    int        `json:"payStatus"`
	UserCouponID uint       `json:"userCouponId"`
	PayExpireAt  *time.Time `json:"payExpireAt,omitempty"`
}

type OrderRefundSource struct {
	OrderID         string            `json:"orderId"`
	UserID          uint              `json:"userId"`
	TotalAmount     int               `json:"totalAmount"`
	Status          int               `json:"status"`
	PayStatus       int               `json:"payStatus"`
	AfterSaleStatus int               `json:"afterSaleStatus"`
	Items           []OrderRefundItem `json:"items"`
}

type OrderRefundItem struct {
	OrderItemID      uint `json:"orderItemId"`
	SkuID            uint `json:"skuId"`
	Quantity         int  `json:"quantity"`
	PayableAmount    int  `json:"payableAmount"`
	RefundedAmount   int  `json:"refundedAmount"`
	RefundableQty    int  `json:"refundableQuantity"`
	RefundableAmount int  `json:"refundableAmount"`
}

type AfterSalesByOrder struct {
	AfterSales   []models.AfterSaleOrder `json:"afterSales"`
	RefundOrders []models.RefundOrder    `json:"refundOrders"`
}

type SkuInventory struct {
	Available int `json:"available"`
}

type CouponCandidate struct {
	UserCouponID   uint   `json:"userCouponId"`
	Available      bool   `json:"available"`
	Reason         string `json:"reason"`
	DiscountAmount int    `json:"discountAmount"`
}

func GetAddressSnapshot(db *gorm.DB, userID, addressID uint) (AddressSnapshot, error) {
	var out AddressSnapshot
	path := fmt.Sprintf("/api/internal/addresses/%d/snapshot?userId=%d", addressID, userID)
	err := read("user", db, 8101, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := userpb.NewAddressServiceClient(conn).GetAddressSnapshot(ctx, &userpb.GetAddressSnapshotRequest{AddressId: uint64(addressID), UserId: uint64(userID)})
		if err != nil {
			return err
		}
		out = AddressSnapshot{
			ID:            uint(resp.GetId()),
			UserID:        uint(resp.GetUserId()),
			ReceiverName:  resp.GetReceiverName(),
			ReceiverPhone: resp.GetReceiverPhone(),
			Province:      resp.GetProvince(),
			City:          resp.GetCity(),
			District:      resp.GetDistrict(),
			DetailAddress: resp.GetDetailAddress(),
			FullAddress:   resp.GetFullAddress(),
		}
		return nil
	})
	return out, err
}

func GetProductSku(db *gorm.DB, skuID uint) (models.Sku, error) {
	var out models.Sku
	path := fmt.Sprintf("/api/internal/products/%d", skuID)
	err := read("product", db, 8102, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := productpb.NewProductInternalServiceClient(conn).GetSku(ctx, &productpb.GetSkuRequest{SkuId: uint64(skuID)})
		if err != nil {
			return err
		}
		out = skuFromProto(resp)
		return nil
	})
	return out, err
}

func GetProductCartSummary(db *gorm.DB, skuID uint) (ProductCartSummary, error) {
	var out ProductCartSummary
	path := fmt.Sprintf("/api/internal/products/%d/cart-summary", skuID)
	err := read("product", db, 8102, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := productpb.NewProductInternalServiceClient(conn).GetCartSummary(ctx, &productpb.GetCartSummaryRequest{SkuId: uint64(skuID)})
		if err != nil {
			return err
		}
		out = ProductCartSummary{
			SkuID:        uint(resp.GetSkuId()),
			SpuID:        uint(resp.GetSpuId()),
			SpuName:      resp.GetSpuName(),
			SkuName:      resp.GetSkuName(),
			CategoryName: resp.GetCategoryName(),
			Price:        int(resp.GetPrice()),
			Image:        resp.GetImage(),
		}
		return nil
	})
	return out, err
}

func ListReviewsByOrder(db *gorm.DB, orderID string, userID uint) ([]models.ProductReview, error) {
	var out []models.ProductReview
	path := fmt.Sprintf("/api/internal/reviews/by-order/%s?userId=%d", orderID, userID)
	err := read("product", db, 8102, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := productpb.NewProductInternalServiceClient(conn).ListReviewsByOrder(ctx, &productpb.ListReviewsByOrderRequest{OrderId: orderID, UserId: uint64(userID)})
		if err != nil {
			return err
		}
		out = make([]models.ProductReview, 0, len(resp.GetReviews()))
		for _, review := range resp.GetReviews() {
			out = append(out, reviewFromProto(review))
		}
		return nil
	})
	return out, err
}

func GetOrderPaymentSource(db *gorm.DB, userID uint, orderID string) (OrderPaymentSource, error) {
	var out OrderPaymentSource
	path := fmt.Sprintf("/api/internal/orders/%s/payment-source?userId=%d", orderID, userID)
	err := read("order", db, 8105, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := orderpb.NewOrderInternalServiceClient(conn).GetPaymentSource(ctx, &orderpb.GetPaymentSourceRequest{OrderId: orderID, UserId: uint64(userID)})
		if err != nil {
			return err
		}
		out = OrderPaymentSource{
			OrderID:      resp.GetOrderId(),
			UserID:       uint(resp.GetUserId()),
			TotalAmount:  int(resp.GetTotalAmount()),
			Status:       int(resp.GetStatus()),
			PayStatus:    int(resp.GetPayStatus()),
			UserCouponID: uint(resp.GetUserCouponId()),
			PayExpireAt:  timeFromProto(resp.GetPayExpireAt()),
		}
		return nil
	})
	return out, err
}

func GetOrderRefundSource(db *gorm.DB, userID uint, orderID string) (OrderRefundSource, error) {
	var out OrderRefundSource
	path := fmt.Sprintf("/api/internal/orders/%s/refund-source?userId=%d", orderID, userID)
	err := read("order", db, 8105, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := orderpb.NewOrderInternalServiceClient(conn).GetRefundSource(ctx, &orderpb.GetRefundSourceRequest{OrderId: orderID, UserId: uint64(userID)})
		if err != nil {
			return err
		}
		out = OrderRefundSource{
			OrderID:         resp.GetOrderId(),
			UserID:          uint(resp.GetUserId()),
			TotalAmount:     int(resp.GetTotalAmount()),
			Status:          int(resp.GetStatus()),
			PayStatus:       int(resp.GetPayStatus()),
			AfterSaleStatus: int(resp.GetAfterSaleStatus()),
			Items:           make([]OrderRefundItem, 0, len(resp.GetItems())),
		}
		for _, item := range resp.GetItems() {
			out.Items = append(out.Items, OrderRefundItem{
				OrderItemID:      uint(item.GetOrderItemId()),
				SkuID:            uint(item.GetSkuId()),
				Quantity:         int(item.GetQuantity()),
				PayableAmount:    int(item.GetPayableAmount()),
				RefundedAmount:   int(item.GetRefundedAmount()),
				RefundableQty:    int(item.GetRefundableQuantity()),
				RefundableAmount: int(item.GetRefundableAmount()),
			})
		}
		return nil
	})
	return out, err
}

func GetReviewEligibility(db *gorm.DB, orderID string, userID, skuID uint) (bool, error) {
	var out struct {
		Eligible bool `json:"eligible"`
	}
	path := fmt.Sprintf("/api/internal/orders/%s/review-eligibility?userId=%d&skuId=%d", orderID, userID, skuID)
	err := read("order", db, 8105, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := orderpb.NewOrderInternalServiceClient(conn).GetReviewEligibility(ctx, &orderpb.GetReviewEligibilityRequest{
			OrderId: orderID,
			UserId:  uint64(userID),
			SkuId:   uint64(skuID),
		})
		if err != nil {
			return err
		}
		out.Eligible = resp.GetEligible()
		return nil
	})
	return out.Eligible, err
}

func GetPaymentByOrder(db *gorm.DB, orderID string) (models.PaymentOrder, error) {
	var out models.PaymentOrder
	path := fmt.Sprintf("/api/internal/payments/by-order/%s", orderID)
	err := read("payment", db, 8106, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := paymentpb.NewPaymentInternalServiceClient(conn).GetPaymentByOrder(ctx, &paymentpb.GetPaymentByOrderRequest{OrderId: orderID})
		if err != nil {
			return err
		}
		out = paymentFromProto(resp)
		return nil
	})
	return out, err
}

func GetPendingAfterSaleCount(db *gorm.DB) (int64, error) {
	var out struct {
		Count int64 `json:"count"`
	}
	err := read("aftersale", db, 8107, http.MethodGet, "/api/internal/aftersales/pending-count", nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := aftersalepb.NewAfterSaleInternalServiceClient(conn).GetPendingAfterSaleCount(ctx, &aftersalepb.GetPendingAfterSaleCountRequest{})
		if err != nil {
			return err
		}
		out.Count = resp.GetCount()
		return nil
	})
	return out.Count, err
}

func ListAllRefunds(db *gorm.DB) ([]models.RefundOrder, error) {
	var out []models.RefundOrder
	err := read("aftersale", db, 8107, http.MethodGet, "/api/internal/aftersales/all-refunds", nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := aftersalepb.NewAfterSaleInternalServiceClient(conn).ListAllRefunds(ctx, &aftersalepb.ListAllRefundsRequest{})
		if err != nil {
			return err
		}
		out = make([]models.RefundOrder, 0, len(resp.GetRefundOrders()))
		for _, refund := range resp.GetRefundOrders() {
			out = append(out, refundFromProto(refund))
		}
		return nil
	})
	return out, err
}

func GetAfterSalesByOrder(db *gorm.DB, orderID string) (AfterSalesByOrder, error) {
	var out AfterSalesByOrder
	path := fmt.Sprintf("/api/internal/aftersales/by-order/%s", orderID)
	err := read("aftersale", db, 8107, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := aftersalepb.NewAfterSaleInternalServiceClient(conn).GetAfterSalesByOrder(ctx, &aftersalepb.GetAfterSalesByOrderRequest{OrderId: orderID})
		if err != nil {
			return err
		}
		out.AfterSales = make([]models.AfterSaleOrder, 0, len(resp.GetAfterSales()))
		out.RefundOrders = make([]models.RefundOrder, 0, len(resp.GetRefundOrders()))
		for _, afterSale := range resp.GetAfterSales() {
			out.AfterSales = append(out.AfterSales, afterSaleFromProto(afterSale))
		}
		for _, refund := range resp.GetRefundOrders() {
			out.RefundOrders = append(out.RefundOrders, refundFromProto(refund))
		}
		return nil
	})
	return out, err
}

func GetSkuInventory(db *gorm.DB, skuID uint) (SkuInventory, error) {
	var out SkuInventory
	path := fmt.Sprintf("/api/internal/inventory/skus/%d", skuID)
	err := read("inventory", db, 8103, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := inventorypb.NewInventoryInternalServiceClient(conn).GetSkuInventory(ctx, &inventorypb.GetSkuInventoryRequest{SkuId: uint64(skuID)})
		if err != nil {
			return err
		}
		out.Available = int(resp.GetAvailable())
		return nil
	})
	return out, err
}

func ListCouponCandidates(db *gorm.DB, userID, selectedUserCouponID uint, subtotal int) ([]CouponCandidate, error) {
	var out []CouponCandidate
	err := read("promotion", db, 8104, http.MethodPost, "/api/internal/promotion/candidates", map[string]interface{}{
		"userId":               userID,
		"selectedUserCouponId": selectedUserCouponID,
		"subtotal":             subtotal,
	}, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := promotionpb.NewPromotionInternalServiceClient(conn).ListCouponCandidates(ctx, &promotionpb.ListCouponCandidatesRequest{
			UserId:               uint64(userID),
			SelectedUserCouponId: uint64(selectedUserCouponID),
			Subtotal:             int64(subtotal),
		})
		if err != nil {
			return err
		}
		out = make([]CouponCandidate, 0, len(resp.GetCandidates()))
		for _, candidate := range resp.GetCandidates() {
			out = append(out, CouponCandidate{
				UserCouponID:   uint(candidate.GetUserCouponId()),
				Available:      candidate.GetAvailable(),
				Reason:         candidate.GetReason(),
				DiscountAmount: int(candidate.GetDiscountAmount()),
			})
		}
		return nil
	})
	return out, err
}

func ListInventoryReservations(db *gorm.DB, orderID string) ([]models.InventoryReservation, error) {
	var out []models.InventoryReservation
	path := fmt.Sprintf("/api/internal/inventory/reservations/%s", orderID)
	err := read("inventory", db, 8103, http.MethodGet, path, nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := inventorypb.NewInventoryInternalServiceClient(conn).ListReservations(ctx, &inventorypb.ListReservationsRequest{OrderId: orderID})
		if err != nil {
			return err
		}
		out = make([]models.InventoryReservation, 0, len(resp.GetReservations()))
		for _, reservation := range resp.GetReservations() {
			out = append(out, reservationFromProto(reservation))
		}
		return nil
	})
	return out, err
}

func read(service string, db *gorm.DB, httpPort int, method, path string, body, dest interface{}, call func(context.Context, *grpc.ClientConn) error) error {
	if os.Getenv("GOSHOP_FORCE_INTERNAL_FALLBACK") != "1" {
		err := callGRPC(service, db, call)
		if err == nil {
			return nil
		}
		if !readFallbackAllowed(err) {
			return err
		}
	}
	return core.CallInternalService(db, httpPort, method, path, body, dest)
}

func readFallbackAllowed(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Unimplemented:
		return true
	default:
		return false
	}
}

func callGRPC(service string, db *gorm.DB, call func(context.Context, *grpc.ClientConn) error) error {
	addr, err := grpcAddr(service)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx,
		core.GRPCInternalTokenMetadata, core.InternalToken,
		core.GRPCRequestIDMetadata, requestID(service, db),
	)

	conn, err := cachedGRPCConn(service, addr)
	if err != nil {
		return err
	}
	return call(ctx, conn)
}

func cachedGRPCConn(service, addr string) (*grpc.ClientConn, error) {
	key := grpcConnKey{service: service, addr: addr}
	if conn, ok := grpcConnCache.Load(key); ok {
		cached := conn.(*grpc.ClientConn)
		switch cached.GetState() {
		case connectivity.Ready, connectivity.Idle, connectivity.Connecting:
			return cached, nil
		default:
			grpcConnCache.Delete(key)
			_ = cached.Close()
		}
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	actual, loaded := grpcConnCache.LoadOrStore(key, conn)
	if loaded {
		_ = conn.Close()
		return actual.(*grpc.ClientConn), nil
	}
	return conn, nil
}

func resetGRPCConnCacheForTest() {
	grpcConnCache.Range(func(key, value interface{}) bool {
		grpcConnCache.Delete(key)
		if conn, ok := value.(*grpc.ClientConn); ok {
			_ = conn.Close()
		}
		return true
	})
}

func grpcAddr(service string) (string, error) {
	key := "GOSHOP_" + strings.ToUpper(strings.ReplaceAll(service, "-", "_")) + "_GRPC_ADDR"
	if addr := os.Getenv(key); addr != "" {
		return addr, nil
	}
	ports := map[string]int{
		"user":      9101,
		"product":   9102,
		"inventory": 9103,
		"promotion": 9104,
		"order":     9105,
		"payment":   9106,
		"aftersale": 9107,
		"cart":      9108,
	}
	port, ok := ports[service]
	if !ok {
		return "", fmt.Errorf("unknown gRPC service %q", service)
	}
	return "127.0.0.1:" + strconv.Itoa(port), nil
}

func requestID(service string, db *gorm.DB) string {
	if requestID := requestIDFromDB(db); requestID != "" {
		return requestID
	}
	return "grpc-" + service + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
}

func requestIDFromDB(db *gorm.DB) string {
	if db != nil && db.Statement != nil {
		if requestID := core.RequestIDFromContext(db.Statement.Context); requestID != "" {
			return requestID
		}
	}
	return core.CurrentRequestID()
}

func skuFromProto(in *productpb.Sku) models.Sku {
	out := models.Sku{
		ID:          uint(in.GetId()),
		SpuID:       uint(in.GetSpuId()),
		Title:       in.GetTitle(),
		Specs:       in.GetSpecs(),
		Price:       int(in.GetPrice()),
		Stock:       int(in.GetStock()),
		SalesVolume: int(in.GetSalesVolume()),
		CreatedAt:   timeValue(in.GetCreatedAt()),
		UpdatedAt:   timeValue(in.GetUpdatedAt()),
	}
	if in.GetSpu() != nil {
		spu := in.GetSpu()
		out.Spu = &models.Spu{
			ID:          uint(spu.GetId()),
			CategoryID:  uint(spu.GetCategoryId()),
			Name:        spu.GetName(),
			Subtitle:    spu.GetSubtitle(),
			Description: spu.GetDescription(),
			MainImage:   spu.GetMainImage(),
			Images:      spu.GetImages(),
			DetailHTML:  spu.GetDetailHtml(),
			Status:      int(spu.GetStatus()),
			CreatedAt:   timeValue(spu.GetCreatedAt()),
			UpdatedAt:   timeValue(spu.GetUpdatedAt()),
		}
	}
	return out
}

func reviewFromProto(in *productpb.ProductReview) models.ProductReview {
	return models.ProductReview{
		ID:        uint(in.GetId()),
		UserID:    uint(in.GetUserId()),
		Username:  in.GetUsername(),
		SpuID:     uint(in.GetSpuId()),
		SkuID:     uint(in.GetSkuId()),
		OrderID:   in.GetOrderId(),
		Rating:    int(in.GetRating()),
		Comment:   in.GetComment(),
		Images:    in.GetImages(),
		Status:    int(in.GetStatus()),
		CreatedAt: timeValue(in.GetCreatedAt()),
	}
}

func paymentFromProto(in *paymentpb.PaymentOrder) models.PaymentOrder {
	return models.PaymentOrder{
		ID:             in.GetId(),
		OrderID:        in.GetOrderId(),
		UserID:         uint(in.GetUserId()),
		Channel:        int(in.GetChannel()),
		Amount:         int(in.GetAmount()),
		Currency:       in.GetCurrency(),
		Status:         int(in.GetStatus()),
		ChannelTradeNo: in.GetChannelTradeNo(),
		PayURL:         in.GetPayUrl(),
		IdempotencyKey: in.GetIdempotencyKey(),
		PaidAt:         timeFromProto(in.GetPaidAt()),
		Version:        int(in.GetVersion()),
		CreatedAt:      timeValue(in.GetCreatedAt()),
		UpdatedAt:      timeValue(in.GetUpdatedAt()),
	}
}

func afterSaleFromProto(in *aftersalepb.AfterSaleOrder) models.AfterSaleOrder {
	out := models.AfterSaleOrder{
		ID:               in.GetId(),
		OrderID:          in.GetOrderId(),
		UserID:           uint(in.GetUserId()),
		Type:             int(in.GetType()),
		Status:           int(in.GetStatus()),
		Reason:           in.GetReason(),
		ProofURLs:        in.GetProofUrls(),
		ApplyAmount:      int(in.GetApplyAmount()),
		ApprovedAmount:   int(in.GetApprovedAmount()),
		RefundID:         in.GetRefundId(),
		ReturnTrackingNo: in.GetReturnTrackingNo(),
		Version:          int(in.GetVersion()),
		CreatedAt:        timeValue(in.GetCreatedAt()),
		UpdatedAt:        timeValue(in.GetUpdatedAt()),
		Items:            make([]models.AfterSaleItem, 0, len(in.GetItems())),
	}
	for _, item := range in.GetItems() {
		out.Items = append(out.Items, models.AfterSaleItem{
			ID:                  uint(item.GetId()),
			AfterSaleID:         item.GetAfterSaleId(),
			OrderItemID:         uint(item.GetOrderItemId()),
			SkuID:               uint(item.GetSkuId()),
			Quantity:            int(item.GetQuantity()),
			MaxRefundableAmount: int(item.GetMaxRefundableAmount()),
			ApplyAmount:         int(item.GetApplyAmount()),
			ApprovedAmount:      int(item.GetApprovedAmount()),
			CreatedAt:           timeValue(item.GetCreatedAt()),
		})
	}
	return out
}

func refundFromProto(in *aftersalepb.RefundOrder) models.RefundOrder {
	return models.RefundOrder{
		ID:              in.GetId(),
		PaymentOrderID:  in.GetPaymentOrderId(),
		OrderID:         in.GetOrderId(),
		AfterSaleID:     in.GetAfterSaleId(),
		Amount:          int(in.GetAmount()),
		Reason:          in.GetReason(),
		Status:          int(in.GetStatus()),
		ChannelRefundNo: in.GetChannelRefundNo(),
		IdempotencyKey:  in.GetIdempotencyKey(),
		RefundedAt:      timeFromProto(in.GetRefundedAt()),
		CreatedAt:       timeValue(in.GetCreatedAt()),
		UpdatedAt:       timeValue(in.GetUpdatedAt()),
	}
}

func reservationFromProto(in *inventorypb.InventoryReservation) models.InventoryReservation {
	return models.InventoryReservation{
		ID:        in.GetId(),
		OrderID:   in.GetOrderId(),
		UserID:    uint(in.GetUserId()),
		SkuID:     uint(in.GetSkuId()),
		Quantity:  int(in.GetQuantity()),
		Status:    int(in.GetStatus()),
		ExpireAt:  timeValue(in.GetExpireAt()),
		CreatedAt: timeValue(in.GetCreatedAt()),
		UpdatedAt: timeValue(in.GetUpdatedAt()),
	}
}

func timeFromProto(in *timestamppb.Timestamp) *time.Time {
	if in == nil {
		return nil
	}
	t := in.AsTime()
	return &t
}

func timeValue(in *timestamppb.Timestamp) time.Time {
	if in == nil {
		return time.Time{}
	}
	return in.AsTime()
}
