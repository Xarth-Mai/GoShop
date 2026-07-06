package checkout

import (
	"fmt"
	"strings"

	"GoShop/api/gen/productpb"
	"GoShop/api/gen/promotionpb"
	"GoShop/api/gen/userpb"
	"GoShop/core"
	"GoShop/internal/promotion"
	"GoShop/models"

	"gorm.io/gorm"
)

type ItemReq struct {
	SkuID    uint `json:"skuId" binding:"required"`
	Quantity int  `json:"quantity" binding:"required"`
}

type PreviewRequest struct {
	Items        []ItemReq `json:"items" binding:"required,dive"`
	AddressID    uint      `json:"addressId" binding:"required"`
	UserCouponID uint      `json:"userCouponId"`
}

type ItemPreview struct {
	SkuID              uint `json:"skuId"`
	Quantity           int  `json:"quantity"`
	Price              int  `json:"price"`
	OriginAmount       int  `json:"originAmount"`
	ItemDiscountAmount int  `json:"itemDiscountAmount"`
	PayableAmount      int  `json:"payableAmount"`
}

type CouponCandidate struct {
	UserCouponID   uint   `json:"userCouponId"`
	Available      bool   `json:"available"`
	Reason         string `json:"reason"`
	DiscountAmount int    `json:"discountAmount"`
}

type Preview struct {
	Items                []ItemPreview     `json:"items"`
	GoodsOriginAmount    int               `json:"goodsOriginAmount"`
	GoodsDiscountAmount  int               `json:"goodsDiscountAmount"`
	ShippingFee          int               `json:"shippingFee"`
	TaxFee               int               `json:"taxFee"`
	PayableAmount        int               `json:"payableAmount"`
	SelectedUserCouponID uint              `json:"selectedUserCouponId"`
	CouponCandidates     []CouponCandidate `json:"couponCandidates"`
}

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

type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) Service {
	return Service{DB: db}
}

func (s Service) Calculate(userID uint, req PreviewRequest) (Preview, error) {
	if len(req.Items) == 0 {
		return Preview{}, fmt.Errorf("下单商品清单不能为空")
	}
	var address AddressSnapshot
	if req.AddressID > 0 {
		var err error
		address, err = LoadAddressSnapshot(s.DB, userID, req.AddressID)
		if err != nil {
			return Preview{}, fmt.Errorf("收货地址不存在")
		}
	}

	var preview Preview
	for _, item := range req.Items {
		if item.Quantity <= 0 {
			return Preview{}, fmt.Errorf("商品数量必须大于 0")
		}
		ctx, cancel, conn, err := core.GetGRPCConn("product", s.DB)
		if err != nil {
			return Preview{}, fmt.Errorf("商品规格 ID %d 不存在或服务异常", item.SkuID)
		}
		client := productpb.NewProductInternalServiceClient(conn)
		resp, err := client.GetSku(ctx, &productpb.GetSkuRequest{SkuId: uint64(item.SkuID)})
		cancel()
		if err != nil {
			return Preview{}, fmt.Errorf("商品规格 ID %d 不存在或服务异常", item.SkuID)
		}
		origin := int(resp.GetPrice()) * item.Quantity
		preview.Items = append(preview.Items, ItemPreview{
			SkuID:         item.SkuID,
			Quantity:      item.Quantity,
			Price:         int(resp.GetPrice()),
			OriginAmount:  origin,
			PayableAmount: origin,
		})
		preview.GoodsOriginAmount += origin
	}

	preview.ShippingFee = 1000
	var template models.ShippingTemplate
	if err := s.DB.Preload("Regions").First(&template).Error; err == nil {
		if template.FreeThreshold > 0 && preview.GoodsOriginAmount >= template.FreeThreshold {
			preview.ShippingFee = 0
		} else {
			totalWeight := 0
			for _, item := range preview.Items {
				totalWeight += 500 * item.Quantity
			}
			fee := template.BasePrice
			if totalWeight > template.BaseWeightG {
				extraWeight := totalWeight - template.BaseWeightG
				extraUnits := (extraWeight + template.ExtraWeightG - 1) / template.ExtraWeightG
				fee += extraUnits * template.ExtraPrice
			}
			if req.AddressID > 0 && address.Province != "" {
				for _, r := range template.Regions {
					if strings.Contains(address.Province, r.Province) || strings.Contains(r.Province, address.Province) {
						fee += r.ExtraFee
						break
					}
				}
			}
			preview.ShippingFee = fee
		}
	} else {
		if preview.GoodsOriginAmount >= 9900 {
			preview.ShippingFee = 0
		}
	}
	preview.TaxFee = preview.GoodsOriginAmount * 5 / 100

	preview.CouponCandidates = s.couponCandidates(userID, req.UserCouponID, preview.GoodsOriginAmount)
	selectedDiscount := 0
	for _, candidate := range preview.CouponCandidates {
		if candidate.UserCouponID == req.UserCouponID && candidate.Available {
			selectedDiscount = candidate.DiscountAmount
			preview.SelectedUserCouponID = candidate.UserCouponID
			break
		}
	}
	if selectedDiscount > preview.GoodsOriginAmount {
		selectedDiscount = preview.GoodsOriginAmount
	}
	preview.GoodsDiscountAmount = selectedDiscount
	allocateDiscount(preview.Items, selectedDiscount)

	preview.PayableAmount = preview.GoodsOriginAmount + preview.ShippingFee + preview.TaxFee - preview.GoodsDiscountAmount
	if preview.GoodsOriginAmount > 0 && preview.PayableAmount <= 0 {
		preview.PayableAmount = 1
	}

	return preview, nil
}

func LoadAddressSnapshot(db *gorm.DB, userID, addressID uint) (AddressSnapshot, error) {
	ctx, cancel, conn, err := core.GetGRPCConn("user", db)
	if err != nil {
		return AddressSnapshot{}, err
	}
	defer cancel()
	client := userpb.NewAddressServiceClient(conn)
	resp, err := client.GetAddressSnapshot(ctx, &userpb.GetAddressSnapshotRequest{AddressId: uint64(addressID), UserId: uint64(userID)})
	if err != nil {
		return AddressSnapshot{}, err
	}
	return AddressSnapshot{
		ID:            uint(resp.GetId()),
		UserID:        uint(resp.GetUserId()),
		ReceiverName:  resp.GetReceiverName(),
		ReceiverPhone: resp.GetReceiverPhone(),
		Province:      resp.GetProvince(),
		City:          resp.GetCity(),
		District:      resp.GetDistrict(),
		DetailAddress: resp.GetDetailAddress(),
		FullAddress:   resp.GetFullAddress(),
	}, nil
}

func (s Service) couponCandidates(userID, selectedUserCouponID uint, subtotal int) []CouponCandidate {
	ctx, cancel, conn, err := core.GetGRPCConn("promotion", s.DB)
	if err != nil {
		return nil
	}
	defer cancel()
	client := promotionpb.NewPromotionInternalServiceClient(conn)
	resp, err := client.ListCouponCandidates(ctx, &promotionpb.ListCouponCandidatesRequest{
		UserId:               uint64(userID),
		SelectedUserCouponId: uint64(selectedUserCouponID),
		Subtotal:             int64(subtotal),
	})
	if err != nil {
		return nil
	}

	candidates := make([]CouponCandidate, 0, len(resp.GetCandidates()))
	for _, candidate := range resp.GetCandidates() {
		candidates = append(candidates, CouponCandidate{
			UserCouponID:   uint(candidate.GetUserCouponId()),
			Available:      candidate.GetAvailable(),
			Reason:         candidate.GetReason(),
			DiscountAmount: int(candidate.GetDiscountAmount()),
		})
	}
	return candidates
}

func couponDiscount(coupon models.Coupon, subtotal int) int {
	return promotion.CouponDiscount(coupon, subtotal)
}

func allocateDiscount(items []ItemPreview, discount int) {
	if discount <= 0 || len(items) == 0 {
		for i := range items {
			items[i].ItemDiscountAmount = 0
			items[i].PayableAmount = items[i].OriginAmount
		}
		return
	}

	totalEligible := 0
	for _, item := range items {
		totalEligible += item.OriginAmount
	}
	if totalEligible <= 0 {
		return
	}

	remain := discount
	for i := range items {
		alloc := 0
		if i == len(items)-1 {
			alloc = remain
		} else {
			alloc = discount * items[i].OriginAmount / totalEligible
		}
		if alloc > items[i].OriginAmount {
			alloc = items[i].OriginAmount
		}
		if alloc < 0 {
			alloc = 0
		}
		items[i].ItemDiscountAmount = alloc
		items[i].PayableAmount = items[i].OriginAmount - alloc
		remain -= alloc
	}
}
