package payments

import "context"

type CheckoutRequest struct {
	UserID   uint
	Amount   int64
	Currency string
	Metadata map[string]string
}

type Provider interface {
	Name() string
	CreateCheckout(ctx context.Context, req CheckoutRequest) (string, error)
	VerifyWebhook(ctx context.Context, payload []byte, signature string) error
}
