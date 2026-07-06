package serviceclient

import (
	"context"
	"time"

	"GoShop/api/gen/cartpb"
	"GoShop/api/gen/inventorypb"
	"GoShop/api/gen/orderpb"
	"GoShop/api/gen/promotionpb"

	"google.golang.org/grpc"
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
	err := write("order", db, func(ctx context.Context, conn *grpc.ClientConn) error {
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
	err := read("order", db, func(ctx context.Context, conn *grpc.ClientConn) error {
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
	return write("promotion", db, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := promotionpb.NewPromotionInternalServiceClient(conn).ReleaseCoupon(ctx, &promotionpb.ReleaseCouponRequest{UserCouponId: uint64(userCouponID), OrderId: orderID})
		return err
	})
}

func ReleaseStock(db *gorm.DB, orderID string) error {
	return write("inventory", db, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := inventorypb.NewInventoryInternalServiceClient(conn).ReleaseStock(ctx, &inventorypb.ReleaseStockRequest{OrderId: orderID})
		return err
	})
}

func ClearCartItems(db *gorm.DB, userID uint, skuIDs []uint) error {
	return write("cart", db, func(ctx context.Context, conn *grpc.ClientConn) error {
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
	err := write("promotion", db, func(ctx context.Context, conn *grpc.ClientConn) error {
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
	return write("inventory", db, func(ctx context.Context, conn *grpc.ClientConn) error {
		pbItems := make([]*inventorypb.ReserveItem, 0, len(items))
		for _, item := range items {
			pbItems = append(pbItems, &inventorypb.ReserveItem{SkuId: uint64(item.SkuID), Qty: int32(item.Qty)})
		}
		_, err := inventorypb.NewInventoryInternalServiceClient(conn).ReserveStock(ctx, &inventorypb.ReserveStockRequest{OrderId: orderID, UserId: uint64(userID), Items: pbItems})
		return err
	})
}

func ApplyRefund(db *gorm.DB, orderID string, userID uint, reason, proof string) error {
	return write("order", db, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := orderpb.NewOrderInternalServiceClient(conn).ApplyRefund(ctx, &orderpb.ApplyRefundRequest{OrderId: orderID, UserId: uint64(userID), Reason: reason, Proof: proof})
		return err
	})
}

func CompleteOrderRefund(db *gorm.DB, orderID string, items []RefundCompleteItem, remark string) error {
	return write("order", db, func(ctx context.Context, conn *grpc.ClientConn) error {
		pbItems := make([]*orderpb.CompleteRefundItem, 0, len(items))
		for _, item := range items {
			pbItems = append(pbItems, &orderpb.CompleteRefundItem{OrderItemId: uint64(item.OrderItemID), Amount: int64(item.Amount)})
		}
		_, err := orderpb.NewOrderInternalServiceClient(conn).CompleteRefund(ctx, &orderpb.CompleteRefundRequest{OrderId: orderID, Items: pbItems, Remark: remark})
		return err
	})
}

func RestockStock(db *gorm.DB, orderID, refundID, afterSaleID string, items []RestockStockItem) error {
	return write("inventory", db, func(ctx context.Context, conn *grpc.ClientConn) error {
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
	return write("order", db, func(ctx context.Context, conn *grpc.ClientConn) error {
		_, err := orderpb.NewOrderInternalServiceClient(conn).RejectRefund(ctx, &orderpb.RejectRefundRequest{OrderId: orderID})
		return err
	})
}

func CreateSeckillOrder(db *gorm.DB, req SeckillOrderRequest) error {
	return write("order", db, func(ctx context.Context, conn *grpc.ClientConn) error {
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

func write(service string, db *gorm.DB, call func(context.Context, *grpc.ClientConn) error) error {
	return callGRPC(service, db, call)
}
