package config

import (
	"errors"
	"fmt"
	"regexp"
)

// DefaultMaxActivePremiumizeTransfers is the number of active transfers reserved for PremiumizeArr by default.
const DefaultMaxActivePremiumizeTransfers = 20

var (
	ErrInvalidConfigFile       = errors.New("invalid Config File")
	ErrFailedToFindConfigFile  = errors.New("failed to find config file")
	ErrFailedToSaveConfig      = errors.New("failed to save config")
	ErrInvalidArrConfig        = errors.New("invalid arr config")
	ErrEmptyBlackholeDirectory = errors.New("invalid config: EnableArrSubfolders requires a non-empty BlackholeDirectory")
)

// ArrType enum for Sonarr/Radarr/Lidarr
type ArrType string

// AppCallback - Callback for the app to use
type AppCallback func(oldConfig Config, newConfig Config)

const (
	Sonarr ArrType = "Sonarr"
	Radarr ArrType = "Radarr"
	Lidarr ArrType = "Lidarr"
)

type ArrConfig struct {
	// Name must be a slug (used as the download subfolder name locally and on pme)
	Name   string  `yaml:"Name" json:"Name"`
	URL    string  `yaml:"URL" json:"URL"`
	APIKey string  `yaml:"APIKey" json:"APIKey"`
	Type   ArrType `yaml:"Type" json:"Type"`
}

var arrNameSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidateArrs checks that every Arr name is a valid, unique slug
func ValidateArrs(arrs []ArrConfig) error {
	seen := make(map[string]bool, len(arrs))
	for _, arr := range arrs {
		if !arrNameSlugPattern.MatchString(arr.Name) {
			return fmt.Errorf("%w: %q is not a valid slug (only lowercase letters, digits and hyphens)", ErrInvalidArrConfig, arr.Name)
		}
		if seen[arr.Name] {
			return fmt.Errorf("%w: name %q is used by more than one Arr", ErrInvalidArrConfig, arr.Name)
		}
		seen[arr.Name] = true
	}
	return nil
}

type Config struct {
	altConfigLocation string
	appCallback       AppCallback

	//PremiumizemeAPIKey string with yaml and json tag
	PremiumizemeAPIKey string `yaml:"PremiumizemeAPIKey" json:"PremiumizemeAPIKey"`

	Arrs []ArrConfig `yaml:"Arrs" json:"Arrs"`

	BlackholeDirectory           string `yaml:"BlackholeDirectory" json:"BlackholeDirectory"`
	PollBlackholeDirectory       bool   `yaml:"PollBlackholeDirectory" json:"PollBlackholeDirectory"`
	PollBlackholeIntervalMinutes int    `yaml:"PollBlackholeIntervalMinutes" json:"PollBlackholeIntervalMinutes"`

	DownloadsDirectory string `yaml:"DownloadsDirectory" json:"DownloadsDirectory"`
	TransferDirectory  string `yaml:"TransferDirectory" json:"TransferDirectory"`

	BindIP   string `yaml:"bindIP" json:"BindIP"`
	BindPort string `yaml:"bindPort" json:"BindPort"`

	WebRoot string `yaml:"WebRoot" json:"WebRoot"`

	SimultaneousDownloads int `yaml:"SimultaneousDownloads" json:"SimultaneousDownloads"`
	// MaxActivePremiumizeTransfers caps blackhole submissions at this many
	// total queued/running transfers on the account; transfers added outside
	// the blackhole count against the limit too. Missing or non-positive
	// values in config files are reset to the default during config loading.
	MaxActivePremiumizeTransfers int  `yaml:"MaxActivePremiumizeTransfers" json:"MaxActivePremiumizeTransfers"`
	DownloadSpeedLimit           int  `yaml:"DownloadSpeedLimit" json:"DownloadSpeedLimit"`
	EnableTlsCheck               bool `yaml:"EnableTlsCheck" json:"EnableTlsCheck"`
	TransferOnlyMode             bool `yaml:"TransferOnlyMode" json:"TransferOnlyMode"`
	EnableArrSubfolders          bool `yaml:"EnableArrSubfolders" json:"EnableArrSubfolders"`

	// MinFairUsePoints keeps this many premiumize.me fair-use points in
	// reserve for use outside Premiumizearr: while the account's remaining
	// points (regular + booster) are below it, no new download to disk
	// starts. Running downloads and cloud transfers continue, and downloads
	// resume on their own once the balance is back at the reserve. 0
	// disables the reserve; missing or negative values in config files are
	// reset to 0 during config loading.
	MinFairUsePoints int `yaml:"MinFairUsePoints" json:"MinFairUsePoints"`

	ArrHistoryUpdateIntervalSeconds int `yaml:"ArrHistoryUpdateIntervalSeconds" json:"ArrHistoryUpdateIntervalSeconds"`

	// ErroredTransferDeleteGracePeriodSeconds is how long an errored
	// premiumize.me transfer without a matching "grabbed" *arr history
	// record is kept (and re-checked against all configured *arrs) before
	// it is deleted from premiumize.me. Values <= 0 fall back to the
	// default of 300 seconds (5 minutes).
	ErroredTransferDeleteGracePeriodSeconds int `yaml:"ErroredTransferDeleteGracePeriodSeconds" json:"ErroredTransferDeleteGracePeriodSeconds"`
}
