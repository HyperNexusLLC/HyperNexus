package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Edition represents the product edition
type Edition string

const (
	EditionHyperNexus   Edition = "hypernexus"
	EditionTormentNexus Edition = "tormentnexus"
)

// BrandingConfig holds all branding-related configuration
type BrandingConfig struct {
	// Edition determines the product branding and behavior
	Edition Edition `json:"edition"`

	// ProductName is the edition's display name.
	ProductName string `json:"product_name"`

	// CompanyName is the company/organization name
	CompanyName string `json:"company_name"`

	// TrayTooltip is the system tray tooltip text
	TrayTooltip string `json:"tray_tooltip"`

	// DashboardTitle is the title shown in the dashboard
	DashboardTitle string `json:"dashboard_title"`

	// CloudEndpoint is the Streamable HTTP endpoint for corporate mode
	// Empty string means local mode
	CloudEndpoint string `json:"cloud_endpoint,omitempty"`

	// CloudAuth is the authentication token for cloud connection
	CloudAuth string `json:"cloud_auth,omitempty"`

	// ConfigDir is the configuration directory name
	ConfigDir string `json:"config_dir"`

	// RegistryKey is the Windows registry key name
	RegistryKey string `json:"registry_key"`
}

var (
	currentConfig *BrandingConfig
	configOnce    sync.Once
	configMutex   sync.RWMutex
)

// GetBranding returns the current branding configuration
func GetBranding() *BrandingConfig {
	configOnce.Do(func() {
		currentConfig = loadBrandingConfig()
	})
	configMutex.RLock()
	defer configMutex.RUnlock()
	return currentConfig
}

// SetBranding updates the branding configuration (for testing or runtime switching)
func SetBranding(cfg *BrandingConfig) {
	configMutex.Lock()
	defer configMutex.Unlock()
	currentConfig = cfg
}

// GetProductName returns the current edition's display name.
func GetProductName() string {
	return GetBranding().ProductName
}

// GetCompanyName returns the current edition's company name.
func GetCompanyName() string {
	return GetBranding().CompanyName
}

// GetDashboardTitle returns the current edition's dashboard title.
func GetDashboardTitle() string {
	return GetBranding().DashboardTitle
}

// GetTrayTooltip returns the current edition's tray tooltip.
func GetTrayTooltip() string {
	return GetBranding().TrayTooltip
}

// IsCorporateMode returns true if running in HyperNexus corporate mode
func IsCorporateMode() bool {
	return GetBranding().Edition == EditionHyperNexus
}

// IsCloudConnected returns true if connected to cloud endpoint
func IsCloudConnected() bool {
	return GetBranding().CloudEndpoint != ""
}

// loadBrandingConfig applies settings from the selected edition's config directory.
func loadBrandingConfig() *BrandingConfig {
	defaults := HyperNexusBranding()
	if buildEdition == EditionTormentNexus {
		defaults = tormentNexusBranding()
	}
	if cfg, err := loadFromFile(defaults); err == nil {
		return cfg
	}
	if edition := os.Getenv("HN_EDITION"); buildEdition == EditionHyperNexus && (edition == "hypernexus" || edition == "corporate") {
		return HyperNexusCorporateBranding()
	}
	return defaults
}

func tormentNexusBranding() *BrandingConfig {
	const name = "TormentNexus"
	return &BrandingConfig{
		Edition:        EditionTormentNexus,
		ProductName:    name,
		CompanyName:    name + " Team",
		TrayTooltip:    name + " (Running)",
		DashboardTitle: name + " Dashboard",
		ConfigDir:      "." + string(EditionTormentNexus),
		RegistryKey:    name,
	}
}

// HyperNexusBranding returns branding for the open source edition
func HyperNexusBranding() *BrandingConfig {
	return &BrandingConfig{
		Edition:        EditionHyperNexus,
		ProductName:    "HyperNexus",
		CompanyName:    "HyperNexus Team",
		TrayTooltip:    "HyperNexus (Running)",
		DashboardTitle: "HyperNexus Dashboard",
		ConfigDir:      ".hypernexus",
		RegistryKey:    "HyperNexus",
	}
}

// HyperNexusCorporateBranding returns branding for the corporate edition
func HyperNexusCorporateBranding() *BrandingConfig {
	return &BrandingConfig{
		Edition:        EditionHyperNexus,
		ProductName:    "HyperNexus",
		CompanyName:    "HyperNexus Corp",
		TrayTooltip:    "HyperNexus (Running)",
		DashboardTitle: "HyperNexus Dashboard",
		ConfigDir:      ".hypernexus",
		RegistryKey:    "HyperNexus",
		// Cloud endpoint can be configured later
		CloudEndpoint: os.Getenv("HN_CLOUD_ENDPOINT"),
		CloudAuth:     os.Getenv("HN_CLOUD_AUTH"),
	}
}

// loadFromFile reads the selected edition's settings over its defaults.
func loadFromFile(defaults *BrandingConfig) (*BrandingConfig, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(homeDir, defaults.ConfigDir, "branding.json"))
	if err != nil {
		return nil, err
	}
	cfg := *defaults
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	cfg.Edition = defaults.Edition
	return &cfg, nil
}

// SaveToFile saves the current branding configuration to a file
func SaveToFile(cfg *BrandingConfig) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	configDir := filepath.Join(homeDir, cfg.ConfigDir)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return err
	}

	configPath := filepath.Join(configDir, "branding.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(configPath, data, 0644)
}
