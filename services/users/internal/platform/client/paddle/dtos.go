package paddle

type transactionResponse struct {
	Data struct {
		ID string `json:"id"`
	} `json:"data"`
}

type invoiceURLResponse struct {
	Data struct {
		URL string `json:"url"`
	} `json:"data"`
}

type paymentMethodResponse struct {
	Data struct {
		ID         string `json:"id"`
		CustomerID string `json:"customer_id"`
		AddressID  string `json:"address_id"`
		Type       string `json:"type"`
		Card       *struct {
			Type        string `json:"type"`
			Last4       string `json:"last4"`
			ExpiryMonth int32  `json:"expiry_month"`
			ExpiryYear  int32  `json:"expiry_year"`
		} `json:"card"`
		Paypal *struct {
			Email string `json:"email"`
		} `json:"paypal"`
	} `json:"data"`
}

type subscriptionResponse struct {
	Data struct {
		ID                   string `json:"id"`
		Status               string `json:"status"`
		CurrentBillingPeriod struct {
			StartsAt string `json:"starts_at"`
			EndsAt   string `json:"ends_at"`
		} `json:"current_billing_period"`
		ScheduledChange *struct {
			Action      string `json:"action"`
			EffectiveAt string `json:"effective_at"`
			ResumeAt    string `json:"resume_at"`
		} `json:"scheduled_change"`
		NextBilledAt string `json:"next_billed_at"`
		CanceledAt   string `json:"canceled_at"`
		PausedAt     string `json:"paused_at"`
	} `json:"data"`
}
