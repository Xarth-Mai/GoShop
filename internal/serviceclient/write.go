package serviceclient

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"GoShop/api/gen/cartpb"
	"GoShop/api/gen/inventorypb"
	"GoShop/api/gen/orderpb"
	"GoShop/api/gen/promotionpb"
	"GoShop/core"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

type ReserveStockItem struct {
	SkuID uint `json:"skuId"`
	Qty   int  `json:"qty"`
}

type RefundCompleteItem struct {
	OrderItemID uint `json:"orderItemId"`
	Amount      int  `json:"amount"`
}

type RestockStockItem struct {
	SkuID    uint `json:"skuId"`
	Quantity int  `json:"quantity"`
}

type CancelPendingOrderResult struct {
	OrderID  string `json:"orderId"`
	Status   int    `json:"status"`
	Canceled bool   `json:"canceled"`
}

type SeckillOrderRequest struct {
	OrderID     string    `json:"orderId"`
	UserID      uint      `json:"userId"`
	SkuID       uint      `json:"skuId"`
	Price       int       `json:"price"`
	Quantity    int       `json:"quantity"`
	PayExpireAt time.Time `json:"payExpireAt"`
}

func CancelPendingOrder(db *gorm.DB, orderID, reason string) (CancelPendingOrderResult, error) {
	var out CancelPendingOrderResult
	err := write("order", db, 8105, http.MethodPost, fmt.Sprintf("/api/internal/orders/%s/cancel-pending", orderID), map[string]interface{}{
		"reason": reason,
	}, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := orderpb.NewOrderInternalServiceClient(conn).CancelPendingOrder(ctx, &orderpb.CancelPendingOrderRequest{OrderId: orderID, Reason: reason})
		if err != nil {
			return err
		}
		out = CancelPendingOrderResult{OrderID: resp.GetOrderId(), Status: int(resp.GetStatus()), Canceled: resp.GetCanceled()}
		return nil
	})
	return out, err
}

func ListExpiredPendingOrders(db *gorm.DB, limit int) ([]string, error) {
	var out []string
	err := read("order", db, 8105, http.MethodGet, fmt.Sprintf("/api/internal/orders/expired-pending?limit=%d", limit), nil, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := orderpb.NewOrderInternalServiceClient(conn).ListExpiredPendingOrders(ctx, &orderpb.ListExpiredPendingOrdersRequest{Limit: int32(limit)})
		if err != nil {
			return err
		}
		out = resp.GetOrderIds()
		return nil
	})
	return out, err
}

func ReleaseCouponLock(db *gorm.DB, userCouponID uint, orderID string) error {
	return write("promotion", db, 8104, http.MethodPost, "/api/internal/promotion/release", map[string]interface{}{
		"userCouponId": userCouponID,
		"orderId":      orderID,
	}, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := promotionpb.NewPromotionInternalServiceClient(conn).ReleaseCoupon(ctx, &promotionpb.ReleaseCouponRequest{UserCouponId: uint64(userCouponID), OrderId: orderID})
		return err
	})
}

func ReleaseStock(db *gorm.DB, orderID string) error {
	return write("inventory", db, 8103, http.MethodPost, "/api/internal/inventory/release", map[string]interface{}{
		"orderId": orderID,
	}, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := inventorypb.NewInventoryInternalServiceClient(conn).ReleaseStock(ctx, &inventorypb.ReleaseStockRequest{OrderId: orderID})
		return err
	})
}

func ClearCartItems(db *gorm.DB, userID uint, skuIDs []uint) error {
	return write("cart", db, 8108, http.MethodPost, "/api/internal/cart/clear-items", map[string]interface{}{
		"userId": userID,
		"skuIds": skuIDs,
	}, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		pbIDs := make([]uint64, 0, len(skuIDs))
		for _, skuID := range skuIDs {
			pbIDs = append(pbIDs, uint64(skuID))
		}
		_, err := cartpb.NewCartInternalServiceClient(conn).ClearItems(ctx, &cartpb.ClearItemsRequest{UserId: uint64(userID), SkuIds: pbIDs})
		return err
	})
}

func LockCoupon(db *gorm.DB, userID, userCouponID uint, orderID string, subtotal int) (int, error) {
	var out struct {
		DiscountAmount int `json:"discountAmount"`
	}
	err := write("promotion", db, 8104, http.MethodPost, "/api/internal/promotion/lock", map[string]interface{}{
		"userId":       userID,
		"userCouponId": userCouponID,
		"orderId":      orderID,
		"subtotal":     subtotal,
	}, &out, func(ctx context.Context, conn *grpc.ClientConn) error {
		resp, err := promotionpb.NewPromotionInternalServiceClient(conn).LockCoupon(ctx, &promotionpb.LockCouponRequest{UserId: uint64(userID), UserCouponId: uint64(userCouponID), OrderId: orderID, Subtotal: int64(subtotal)})
		if err != nil {
			return err
		}
		out.DiscountAmount = int(resp.GetDiscountAmount())
		return nil
	})
	return out.DiscountAmount, err
}

func ReserveStock(db *gorm.DB, orderID string, userID uint, items []ReserveStockItem) error {
	return write("inventory", db, 8103, http.MethodPost, "/api/internal/inventory/reserve", map[string]interface{}{
		"orderId": orderID,
		"userId":  userID,
		"items":   items,
	}, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		pbItems := make([]*inventorypb.ReserveItem, 0, len(items))
		for _, item := range items {
			pbItems = append(pbItems, &inventorypb.ReserveItem{SkuId: uint64(item.SkuID), Qty: int32(item.Qty)})
		}
		_, err := inventorypb.NewInventoryInternalServiceClient(conn).ReserveStock(ctx, &inventorypb.ReserveStockRequest{OrderId: orderID, UserId: uint64(userID), Items: pbItems})
		return err
	})
}

func ApplyRefund(db *gorm.DB, orderID string, userID uint, reason, proof string) error {
	return write("order", db, 8105, http.MethodPost, fmt.Sprintf("/api/internal/orders/%s/refund-apply", orderID), map[string]interface{}{
		"userId": userID,
		"reason": reason,
		"proof":  proof,
	}, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := orderpb.NewOrderInternalServiceClient(conn).ApplyRefund(ctx, &orderpb.ApplyRefundRequest{OrderId: orderID, UserId: uint64(userID), Reason: reason, Proof: proof})
		return err
	})
}

func CompleteOrderRefund(db *gorm.DB, orderID string, items []RefundCompleteItem, remark string) error {
	return write("order", db, 8105, http.MethodPost, fmt.Sprintf("/api/internal/orders/%s/refund-complete", orderID), map[string]interface{}{
		"items":  items,
		"remark": remark,
	}, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		pbItems := make([]*orderpb.CompleteRefundItem, 0, len(items))
		for _, item := range items {
			pbItems = append(pbItems, &orderpb.CompleteRefundItem{OrderItemId: uint64(item.OrderItemID), Amount: int64(item.Amount)})
		}
		_, err := orderpb.NewOrderInternalServiceClient(conn).CompleteRefund(ctx, &orderpb.CompleteRefundRequest{OrderId: orderID, Items: pbItems, Remark: remark})
		return err
	})
}

func RestockStock(db *gorm.DB, orderID, refundID, afterSaleID string, items []RestockStockItem) error {
	return write("inventory", db, 8103, http.MethodPost, "/api/internal/inventory/restock", map[string]interface{}{
		"orderId":     orderID,
		"refundId":    refundID,
		"afterSaleId": afterSaleID,
		"items":       items,
	}, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		pbItems := make([]*inventorypb.RestockItem, 0, len(items))
		for _, item := range items {
			pbItems = append(pbItems, &inventorypb.RestockItem{SkuId: uint64(item.SkuID), Quantity: int32(item.Quantity)})
		}
		_, err := inventorypb.NewInventoryInternalServiceClient(conn).RestockStock(ctx, &inventorypb.RestockStockRequest{
			OrderId:     orderID,
			RefundId:    refundID,
			AfterSaleId: afterSaleID,
			Items:       pbItems,
		})
		return err
	})
}

func RejectOrderRefund(db *gorm.DB, orderID string) error {
	return write("order", db, 8105, http.MethodPost, fmt.Sprintf("/api/internal/orders/%s/refund-reject", orderID), nil, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := orderpb.NewOrderInternalServiceClient(conn).RejectRefund(ctx, &orderpb.RejectRefundRequest{OrderId: orderID})
		return err
	})
}

func CreateSeckillOrder(db *gorm.DB, req SeckillOrderRequest) error {
	return write("order", db, 8105, http.MethodPost, "/api/internal/orders/seckill-create", req, nil, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := orderpb.NewOrderInternalServiceClient(conn).CreateSeckillOrder(ctx, &orderpb.CreateSeckillOrderRequest{
			OrderId:     req.OrderID,
			UserId:      uint64(req.UserID),
			SkuId:       uint64(req.SkuID),
			Price:       int64(req.Price),
			Quantity:    int32(req.Quantity),
			PayExpireAt: timestamppb.New(req.PayExpireAt),
		})
		return err
	})
}

func write(service string, db *gorm.DB, httpPort int, method, path string, body, dest interface{}, call func(context.Context, *grpc.ClientConn) error) error {
	if os.Getenv("GOSHOP_FORCE_INTERNAL_FALLBACK") != "1" {
		err := callGRPC(service, db, call)
		if err == nil {
			return nil
		}
		if !writeFallbackAllowed(err) {
			return err
		}
	}
	return core.CallInternalService(db, httpPort, method, path, body, dest)
}

func writeFallbackAllowed(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Unimplemented:
		return true
	default:
		return false
	}
}
