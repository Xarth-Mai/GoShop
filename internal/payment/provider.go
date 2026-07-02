package payment

type PaymentCreateRequest struct {
	OrderID  string
	UserID   uint
	Amount   int
	Currency string
}

type PaymentCreateResponse struct {
	PaymentOrderID string
	PayURL         string
	Status         int
}

type PaymentQueryResponse struct {
	PaymentOrderID string
	Status         int
	ChannelTradeNo string
}

type CallbackResult struct {
	PaymentOrderID string
	OrderID        string
	Amount         int
	EventID        string
	ChannelTradeNo string
	Status         string // "paid", "failed", etc.
}

type PaymentProvider interface {
	CreatePayment(req PaymentCreateRequest) (PaymentCreateResponse, error)
	QueryPayment(paymentOrderID string) (PaymentQueryResponse, error)
	HandleCallback(rawPayload []byte) (CallbackResult, error)
}
