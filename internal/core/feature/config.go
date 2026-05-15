package feature

// FeatureConfig holds all feature flags and their configurations for a tenant.
type FeatureConfig struct {
	// Core POS features
	MultiCurrency       bool                   `json:"multi_currency"`
	OfflineMode         bool                   `json:"offline_mode"`
	AdvancedReporting   bool                   `json:"advanced_reporting"`
	CustomerLoyalty     bool                   `json:"customer_loyalty"`
	KitchenDisplay      bool                   `json:"kitchen_display"`
	TableManagement     bool                   `json:"table_management"`
	ReservationSystem   bool                   `json:"reservation_system"`
	InventoryTracking   bool                   `json:"inventory_tracking"`
	PurchaseOrdering    bool                   `json:"purchase_ordering"`
	EmployeeScheduling  bool                   `json:"employee_scheduling"`
	MultiLocation       bool                   `json:"multi_location"`
	EcommerceSync       bool                   `json:"ecommerce_sync"`
	GiftCards           bool                   `json:"gift_cards"`
	SplitPayments       bool                   `json:"split_payments"`
	OpenTickets         bool                   `json:"open_tickets"`
	Modifiers           bool                   `json:"modifiers"`
	Combos              bool                   `json:"combos"`
	TimeBasedPricing    bool                   `json:"time_based_pricing"`

	// Vertical-specific configs
	Restaurant *RestaurantFeatures `json:"restaurant,omitempty"`
	Retail     *RetailFeatures     `json:"retail,omitempty"`
	Hospitality *HospitalityFeatures `json:"hospitality,omitempty"`
	Service    *ServiceFeatures    `json:"service,omitempty"`
}

// RestaurantFeatures contains restaurant-specific feature configuration.
type RestaurantFeatures struct {
	TableLayoutEnabled   bool              `json:"table_layout_enabled"`
	CourseManagement     bool              `json:"course_management"`
	TipPooling           bool              `json:"tip_pooling"`
	DriveThruMode        bool              `json:"drive_thru_mode"`
	DeliveryIntegration  bool              `json:"delivery_integration"`
	MenuScheduling       bool              `json:"menu_scheduling"`
	AllergenTracking     bool              `json:"allergen_tracking"`
	PizzaBuilder         bool              `json:"pizza_builder"`
	BarTabManagement     bool              `json:"bar_tab_management"`
	FloorPlanConfig      map[string]interface{} `json:"floor_plan_config,omitempty"`
	MaxTableCount        int               `json:"max_table_count"`
	KitchenPrinterGroups []string          `json:"kitchen_printer_groups"`
}

// RetailFeatures contains retail-specific feature configuration.
type RetailFeatures struct {
	BarcodeScanning     bool              `json:"barcode_scanning"`
	SizeColorMatrix     bool              `json:"size_color_matrix"`
	SerialNumberTracking bool             `json:"serial_number_tracking"`
	LayawayEnabled      bool              `json:"layaway_enabled"`
	ReturnsExchange     bool              `json:"returns_exchange"`
	PurchaseOrders      bool              `json:"purchase_orders"`
	StockTransfers      bool              `json:"stock_transfers"`
	LabelPrinting       bool              `json:"label_printing"`
	MaxSKUCount         int               `json:"max_sku_count"`
	DefaultTaxRate      float64           `json:"default_tax_rate"`
	PriceBookTiers      []string          `json:"price_book_tiers"`
}

// HospitalityFeatures contains hotel/resort-specific feature configuration.
type HospitalityFeatures struct {
	PMSIntegration      bool              `json:"pms_integration"`
	RoomChargePosting   bool              `json:"room_charge_posting"`
	HousekeepingLink    bool              `json:"housekeeping_link"`
	MinibarTracking     bool              `json:"minibar_tracking"`
	ConciergeServices   bool              `json:"concierge_services"`
	SpaBooking          bool              `json:"spa_booking"`
	ActivityBooking     bool              `json:"activity_booking"`
	GuestRecognition    bool              `json:"guest_recognition"`
	FolioSplitting      bool              `json:"folio_splitting"`
	NightAudit          bool              `json:"night_audit"`
	MaxRoomCount        int               `json:"max_room_count"`
	PMSProvider         string            `json:"pms_provider"`
	PMSEndpoint         string            `json:"pms_endpoint"`
}

// ServiceFeatures contains service-business-specific feature configuration.
type ServiceFeatures struct {
	AppointmentBooking  bool              `json:"appointment_booking"`
	ResourceScheduling  bool              `json:"resource_scheduling"`
	ServicePackages     bool              `json:"service_packages"`
	MembershipPlans     bool              `json:"membership_plans"`
	DepositHandling     bool              `json:"deposit_handling"`
	WaitlistManagement  bool              `json:"waitlist_management"`
	RecurringBilling    bool              `json:"recurring_billing"`
	MaxStaffCount       int               `json:"max_staff_count"`
	ServiceCategories   []string          `json:"service_categories"`
	BookingWindowDays   int               `json:"booking_window_days"`
}

// PMSConfig holds Property Management System integration settings.
type PMSConfig struct {
	Provider         string            `json:"provider"`
	Endpoint         string            `json:"endpoint"`
	APIKey           string            `json:"api_key"`
	APISecret        string            `json:"api_secret"`
	PropertyCode     string            `json:"property_code"`
	SyncIntervalMins int               `json:"sync_interval_mins"`
	EnabledEndpoints []string          `json:"enabled_endpoints"`
	CustomMappings   map[string]string `json:"custom_mappings"`
	TimeoutSecs      int               `json:"timeout_secs"`
	RetryAttempts    int               `json:"retry_attempts"`
}

// HardwareProfile defines the hardware devices configured for a tenant.
type HardwareProfile struct {
	ReceiptPrinters []DeviceConfig `json:"receipt_printers"`
	LabelPrinters   []DeviceConfig `json:"label_printers"`
	KitchenPrinters []DeviceConfig `json:"kitchen_printers"`
	CashDrawers     []DeviceConfig `json:"cash_drawers"`
	BarcodeScanners []DeviceConfig `json:"barcode_scanners"`
	CardTerminals   []DeviceConfig `json:"card_terminals"`
	CustomerDisplays []DeviceConfig `json:"customer_displays"`
	ScaleDevices    []DeviceConfig `json:"scale_devices"`
}

// DeviceConfig holds configuration for a single hardware device.
type DeviceConfig struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Driver   string `json:"driver"`
	ConnectionType string `json:"connection_type"` // usb, serial, network, bluetooth
	Address  string `json:"address"`             // port path, IP, or MAC
	Enabled  bool   `json:"enabled"`
	Settings map[string]interface{} `json:"settings,omitempty"`
}

// IntegrationConfig holds third-party integration settings.
type IntegrationConfig struct {
	Accounting   *IntegrationSettings `json:"accounting,omitempty"`
	Ecommerce    *IntegrationSettings `json:"ecommerce,omitempty"`
	Delivery     *IntegrationSettings `json:"delivery,omitempty"`
	CRM          *IntegrationSettings `json:"crm,omitempty"`
	Marketing    *IntegrationSettings `json:"marketing,omitempty"`
	Analytics    *IntegrationSettings `json:"analytics,omitempty"`
}

// IntegrationSettings holds credentials and config for a single integration.
type IntegrationSettings struct {
	Provider    string            `json:"provider"`
	Enabled     bool              `json:"enabled"`
	APIKey      string            `json:"api_key"`
	APISecret   string            `json:"api_secret"`
	Endpoint    string            `json:"endpoint"`
	WebhookURL  string            `json:"webhook_url"`
	SyncEnabled bool              `json:"sync_enabled"`
	Extra       map[string]interface{} `json:"extra,omitempty"`
}

// BrandingConfig holds tenant branding and customization settings.
type BrandingConfig struct {
	BusinessName    string `json:"business_name"`
	LogoURL         string `json:"logo_url"`
	PrimaryColor    string `json:"primary_color"`
	SecondaryColor  string `json:"secondary_color"`
	ReceiptHeader   string `json:"receipt_header"`
	ReceiptFooter   string `json:"receipt_footer"`
	CurrencySymbol  string `json:"currency_symbol"`
	CurrencyCode    string `json:"currency_code"`
	Timezone        string `json:"timezone"`
	DateFormat      string `json:"date_format"`
	TimeFormat      string `json:"time_format"`
	TaxID           string `json:"tax_id"`
	ContactPhone    string `json:"contact_phone"`
	ContactEmail    string `json:"contact_email"`
	Address         string `json:"address"`
	Language        string `json:"language"`
}

// DefaultFeatureConfig returns a FeatureConfig with sensible defaults.
func DefaultFeatureConfig() FeatureConfig {
	return FeatureConfig{
		MultiCurrency:      false,
		OfflineMode:        true,
		AdvancedReporting:  false,
		CustomerLoyalty:    false,
		KitchenDisplay:     false,
		TableManagement:    false,
		ReservationSystem:  false,
		InventoryTracking:  true,
		PurchaseOrdering:   false,
		EmployeeScheduling: false,
		MultiLocation:      false,
		EcommerceSync:      false,
		GiftCards:          false,
		SplitPayments:      true,
		OpenTickets:        false,
		Modifiers:          true,
		Combos:             false,
		TimeBasedPricing:   false,
	}
}
