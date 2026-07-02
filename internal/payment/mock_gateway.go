package payment

import (
	"GoShop/models"

	"gorm.io/gorm"
)

func CreateMockPaymentOrderFromSource(tx *gorm.DB, source orderPaymentSource) (models.PaymentOrder, error) {
	payment := models.PaymentOrder{
		ID:             PaymentOrderID(source.OrderID),
		OrderID:        source.OrderID,
		UserID:         source.UserID,
		Channel:        models.PaymentChannelMock,
		Amount:         source.TotalAmount,
		Currency:       "CNY",
		Status:         models.PaymentStatusCreated,
		IdempotencyKey: "mock:create:" + source.OrderID,
	}

	var existing models.PaymentOrder
	err := tx.Where("id = ?", payment.ID).First(&existing).Error
	if err == nil {
		return existing, nil
	}
	if err != gorm.ErrRecordNotFound {
		return payment, err
	}
	return payment, tx.Create(&payment).Error
}

func FormatMockCallback(paymentOrderID, eventID, channelTradeNo, status string) (string, string, string) {
	if eventID == "" {
		eventID = "mock-callback:" + paymentOrderID
	}
	if channelTradeNo == "" {
		channelTradeNo = "MOCK-CB-" + paymentOrderID
	}
	if status == "" {
		status = "paid"
	}
	return eventID, channelTradeNo, status
}

func ProcessMockRefund(afterSaleID string) (string, string) {
	return "REF-" + afterSaleID, "MOCK-REF-" + afterSaleID
}
