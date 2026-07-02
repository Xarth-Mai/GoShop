package payment

import (
	"encoding/json"
	"GoShop/models"
)

type MockProvider struct{}

func NewMockProvider() *MockProvider {
	return &MockProvider{}
}

func (p *MockProvider) CreatePayment(req PaymentCreateRequest) (PaymentCreateResponse, error) {
	return PaymentCreateResponse{
		PaymentOrderID: "PAY-" + req.OrderID,
		PayURL:         "http://mockpay.goshop/pay/" + req.OrderID,
		Status:         models.PaymentStatusCreated,
	}, nil
}

func (p *MockProvider) QueryPayment(paymentOrderID string) (PaymentQueryResponse, error) {
	return PaymentQueryResponse{
		PaymentOrderID: paymentOrderID,
		Status:         models.PaymentStatusPaid,
		ChannelTradeNo: "MOCK-TRADE-" + paymentOrderID,
	}, nil
}

func (p *MockProvider) HandleCallback(rawPayload []byte) (CallbackResult, error) {
	var req MockCallbackRequest
	if err := json.Unmarshal(rawPayload, &req); err != nil {
		return CallbackResult{}, err
	}

	eventID, channelTradeNo, status := FormatMockCallback(req.PaymentOrderID, req.EventID, req.ChannelTradeNo, req.Status)

	return CallbackResult{
		PaymentOrderID: req.PaymentOrderID,
		OrderID:        req.OrderID,
		Amount:         req.Amount,
		EventID:        eventID,
		ChannelTradeNo: channelTradeNo,
		Status:         status,
	}, nil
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
