package grpcserver

import (
	"GoShop/api/gen/aftersalepb"
	"GoShop/api/gen/cartpb"
	"GoShop/api/gen/inventorypb"
	"GoShop/api/gen/orderpb"
	"GoShop/api/gen/paymentpb"
	"GoShop/api/gen/productpb"
	"GoShop/api/gen/promotionpb"
	"GoShop/api/gen/userpb"

	"google.golang.org/grpc"
)

func RegisterGeneratedService(s grpc.ServiceRegistrar, serviceName string) bool {
	switch serviceName {
	case "goshop-user-service":
		userpb.RegisterAddressServiceServer(s, addressServer{})
	case "goshop-product-service":
		productpb.RegisterProductInternalServiceServer(s, productServer{})
	case "goshop-inventory-service":
		inventorypb.RegisterInventoryInternalServiceServer(s, inventoryServer{})
	case "goshop-promotion-service":
		promotionpb.RegisterPromotionInternalServiceServer(s, promotionServer{})
	case "goshop-order-service":
		orderpb.RegisterOrderInternalServiceServer(s, orderServer{})
	case "goshop-payment-service":
		paymentpb.RegisterPaymentInternalServiceServer(s, paymentServer{})
	case "goshop-aftersale-service":
		aftersalepb.RegisterAfterSaleInternalServiceServer(s, afterSaleServer{})
	case "goshop-cart-service":
		cartpb.RegisterCartInternalServiceServer(s, cartServer{})
	default:
		return false
	}
	return true
}
