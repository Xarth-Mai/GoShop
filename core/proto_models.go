package core

import (
	"time"

	"GoShop/api/gen/aftersalepb"
	"GoShop/api/gen/inventorypb"
	"GoShop/api/gen/paymentpb"
	"GoShop/api/gen/productpb"
	"GoShop/models"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func SkuFromProto(in *productpb.Sku) models.Sku {
	if in == nil {
		return models.Sku{}
	}
	out := models.Sku{
		ID:          uint(in.GetId()),
		SpuID:       uint(in.GetSpuId()),
		Title:       in.GetTitle(),
		Specs:       in.GetSpecs(),
		Price:       int(in.GetPrice()),
		Stock:       int(in.GetStock()),
		SalesVolume: int(in.GetSalesVolume()),
		CreatedAt:   timeValueFromProto(in.GetCreatedAt()),
		UpdatedAt:   timeValueFromProto(in.GetUpdatedAt()),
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
			IsSeckill:   spu.GetIsSeckill(),
			CreatedAt:   timeValueFromProto(spu.GetCreatedAt()),
			UpdatedAt:   timeValueFromProto(spu.GetUpdatedAt()),
		}
	}
	return out
}

func PaymentOrderFromProto(in *paymentpb.PaymentOrder) models.PaymentOrder {
	if in == nil {
		return models.PaymentOrder{}
	}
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
		CreatedAt:      timeValueFromProto(in.GetCreatedAt()),
		UpdatedAt:      timeValueFromProto(in.GetUpdatedAt()),
	}
}

func AfterSaleOrderFromProto(in *aftersalepb.AfterSaleOrder) models.AfterSaleOrder {
	if in == nil {
		return models.AfterSaleOrder{}
	}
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
		CreatedAt:        timeValueFromProto(in.GetCreatedAt()),
		UpdatedAt:        timeValueFromProto(in.GetUpdatedAt()),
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
			CreatedAt:           timeValueFromProto(item.GetCreatedAt()),
		})
	}
	return out
}

func RefundOrderFromProto(in *aftersalepb.RefundOrder) models.RefundOrder {
	if in == nil {
		return models.RefundOrder{}
	}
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
		CreatedAt:       timeValueFromProto(in.GetCreatedAt()),
		UpdatedAt:       timeValueFromProto(in.GetUpdatedAt()),
	}
}

func InventoryReservationFromProto(in *inventorypb.InventoryReservation) models.InventoryReservation {
	if in == nil {
		return models.InventoryReservation{}
	}
	return models.InventoryReservation{
		ID:        in.GetId(),
		OrderID:   in.GetOrderId(),
		UserID:    uint(in.GetUserId()),
		SkuID:     uint(in.GetSkuId()),
		Quantity:  int(in.GetQuantity()),
		Status:    int(in.GetStatus()),
		ExpireAt:  timeValueFromProto(in.GetExpireAt()),
		CreatedAt: timeValueFromProto(in.GetCreatedAt()),
		UpdatedAt: timeValueFromProto(in.GetUpdatedAt()),
	}
}

func ProductReviewFromProto(in *productpb.ProductReview) models.ProductReview {
	if in == nil {
		return models.ProductReview{}
	}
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
		CreatedAt: timeValueFromProto(in.GetCreatedAt()),
	}
}

func timeFromProto(in *timestamppb.Timestamp) *time.Time {
	if in == nil {
		return nil
	}
	t := in.AsTime()
	return &t
}

func timeValueFromProto(in *timestamppb.Timestamp) time.Time {
	if in == nil {
		return time.Time{}
	}
	return in.AsTime()
}
