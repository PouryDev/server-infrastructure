package shop

import "time"

// DashboardPeriod uses Tehran calendar days and an equal elapsed previous period.
type DashboardPeriod struct {
	From         time.Time `json:"from"`
	To           time.Time `json:"to"`
	PreviousFrom time.Time `json:"previousFrom"`
	PreviousTo   time.Time `json:"previousTo"`
}

type DashboardMetrics struct {
	Orders     int64   `json:"orders"`
	Paid       int64   `json:"paid"`
	Unpaid     int64   `json:"unpaid"`
	Revenue    int64   `json:"revenue"`
	Discounts  int64   `json:"discounts"`
	Visitors   int64   `json:"visitors"`
	Views      int64   `json:"views"`
	Adds       int64   `json:"adds"`
	Checkouts  int64   `json:"checkouts"`
	AOV        int64   `json:"aov"`
	Conversion float64 `json:"conversion"`
}

type DashboardDay struct {
	Date     string `json:"date"`
	Revenue  int64  `json:"revenue"`
	Orders   int64  `json:"orders"`
	Paid     int64  `json:"paid"`
	Unpaid   int64  `json:"unpaid"`
	Visitors int64  `json:"visitors"`
}

type DashboardOperations struct {
	AwaitingPayment int64 `json:"awaitingPayment"`
	Processing      int64 `json:"processing"`
	ReadyForPickup  int64 `json:"readyForPickup"`
	Shipped         int64 `json:"shipped"`
	ReturnsPending  int64 `json:"returnsPending"`
	ActiveProducts  int64 `json:"activeProducts"`
	OutOfStock      int64 `json:"outOfStock"`
	LowStock        int64 `json:"lowStock"`
}

type DashboardProduct struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	Revenue  int64  `json:"revenue"`
}

type DashboardCategory struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	Revenue  int64  `json:"revenue"`
}

type DashboardGateway struct {
	ID      string `json:"id"`
	Orders  int64  `json:"orders"`
	Revenue int64  `json:"revenue"`
}

// Dashboard contains no customer identifiers or payment credentials.
type Dashboard struct {
	Days                 int                 `json:"days"`
	Timezone             string              `json:"timezone"`
	AnalyticsEnabled     bool                `json:"analyticsEnabled"`
	Period               DashboardPeriod     `json:"period"`
	Current              *DashboardMetrics   `json:"current"`
	Previous             *DashboardMetrics   `json:"previous"`
	Daily                []DashboardDay      `json:"daily"`
	Operations           DashboardOperations `json:"operations"`
	TopProducts          []DashboardProduct  `json:"topProducts"`
	Categories           []DashboardCategory `json:"categories"`
	Gateways             []DashboardGateway  `json:"gateways"`
	ConversionDefinition string              `json:"conversionDefinition"`
	RevenueDefinition    string              `json:"revenueDefinition"`
	ProductRevenueNote   string              `json:"productRevenueNote"`
}
