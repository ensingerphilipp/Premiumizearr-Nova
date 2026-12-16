package config

import (
	"errors"
	"io/ioutil"

	"github.com/ensingerphilipp/premiumizearr-nova/internal/utils"
	log "github.com/sirupsen/logrus"

	"os"
	"path"

	"go.yaml.in/yaml/v4"
)

// LoadOrCreateConfig - Loads the config from disk or creates a new one
func LoadOrCreateConfig(altConfigLocation string, _appCallback AppCallback) (Config, error) {
	config, err := loadConfigFromDisk(altConfigLocation)

	if err != nil {
		if err == ErrFailedToFindConfigFile {
			log.Warn("No config file found, created default config file")
			config = defaultConfig()
		}
		if err == ErrInvalidConfigFile || err == ErrFailedToSaveConfig {
			return config, err
		}
	}

	// Override directory if running in docker
	if utils.IsRunningInDockerContainer() {
		// Override config data directories if blank
		if config.BlackholeDirectory == "" {
			log.Trace("Running in docker, overriding blank directory settings for blackhole directory to /blackhole inside the container")
			config.BlackholeDirectory = "/blackhole"
		}
		if config.DownloadsDirectory == "" {
			log.Trace("Running in docker, overriding blank directory settings for downloads directory to /downloads inside the container")
			config.DownloadsDirectory = "/downloads"
		}
	}

	log.Tracef("Setting config location to %s", altConfigLocation)

	config.appCallback = _appCallback
	config.altConfigLocation = altConfigLocation

	if config.EnableArrSubfolders {
		if err := ValidateArrs(config.Arrs); err != nil {
			// This failure happens before any service starts (app.Start
			// panics on it), so the web UI is unreachable - only point at
			// paths that work from here.
			log.Errorf("Invalid Arrs configuration: %s. EnableArrSubfolders requires every Arr Name to be a lowercase slug (letters, digits, hyphens only) since it is used as the subfolder name. Fix the Arr names in config.yaml and restart, or set EnableArrSubfolders back to false.", err)
			return config, ErrInvalidArrConfig
		}
		// An empty blackhole directory is unusable for per-Arr subfolders:
		// local folders and uploads would resolve to relative paths
		// (findings S-19/S-29). Docker installs were backfilled above, so
		// this only triggers for an explicit local config.
		if config.BlackholeDirectory == "" {
			log.Errorf("Invalid config: %s. Set BlackholeDirectory in config.yaml and restart, or set EnableArrSubfolders back to false.", ErrEmptyBlackholeDirectory)
			return config, ErrEmptyBlackholeDirectory
		}
	}

	config.Save()

	return config, nil
}

// Save - Saves the config to disk
func (c *Config) Save() error {
	return c.persist(*c)
}

// persist marshals cfg - not necessarily the live *c state - and writes it
// to this config's file location. The file path comes from the live struct
// (altConfigLocation); the content comes from the caller's candidate, so a
// pending update can be persisted before it is published to readers.
func (c *Config) persist(cfg Config) error {
	log.Trace("Marshaling & saving config")
	data, err := yaml.Marshal(cfg)
	if err != nil {
		log.Error(err)
		return err
	}

	savePath := "./config.yaml"
	if c.altConfigLocation != "" {
		savePath = path.Join(c.altConfigLocation, "config.yaml")
	}

	log.Tracef("Writing config to %s", savePath)
	err = ioutil.WriteFile(savePath, data, 0644)
	if err != nil {
		log.Errorf("Failed to save config file: %+v", err)
		return err
	}

	log.Trace("Config saved")
	return nil
}

func loadConfigFromDisk(altConfigLocation string) (Config, error) {
	var config Config

	log.Trace("Trying to load config from disk")
	configLocation := path.Join(altConfigLocation, "config.yaml")

	log.Tracef("Reading config from %s", configLocation)
	file, err := ioutil.ReadFile(configLocation)

	if err != nil {
		log.Trace("Failed to find config file")
		return config, ErrFailedToFindConfigFile
	}

	log.Trace("Loading to interface")
	var configInterface map[string]interface{}
	err = yaml.Unmarshal(file, &configInterface)
	if err != nil {
		log.Errorf("Failed to unmarshal config file: %+v", err)
		return config, ErrInvalidConfigFile
	}

	log.Trace("Unmarshalling to struct")
	err = yaml.Unmarshal(file, &config)
	if err != nil {
		log.Errorf("Failed to unmarshal config file: %+v", err)
		return config, ErrInvalidConfigFile
	}

	log.Trace("Checking for missing config fields")
	updated := false

	if configInterface["Arrs"] == nil {
		log.Info("Arrs not set, setting to an empty list")
		config.Arrs = []ArrConfig{}
		updated = true
	}

	if configInterface["PollBlackholeDirectory"] == nil {
		log.Info("PollBlackholeDirectory not set, setting to false")
		config.PollBlackholeDirectory = false
		updated = true
	}

	if configInterface["SimultaneousDownloads"] == nil {
		log.Info("SimultaneousDownloads not set, setting to 5")
		config.SimultaneousDownloads = 5
		updated = true
	}

	if configInterface["DownloadSpeedLimit"] == nil {
		log.Info("DownloadSpeedLimit not set, setting to 100 Megabytes per second")
		config.DownloadSpeedLimit = 100
		updated = true
	}

	if configInterface["EnableTlsCheck"] == nil {
		log.Info("EnableTlsCheck not set, setting to false")
		config.EnableTlsCheck = false
		updated = true
	}

	if configInterface["TransferOnlyMode"] == nil {
		log.Info("TransferOnlyMode not set, setting to false")
		config.TransferOnlyMode = false
		updated = true
	}

	if configInterface["EnableArrSubfolders"] == nil {
		log.Info("EnableArrSubfolders not set, setting to false")
		config.EnableArrSubfolders = false
		updated = true
	}

	if configInterface["PollBlackholeIntervalMinutes"] == nil {
		log.Info("PollBlackholeIntervalMinutes not set, setting to 10")
		config.PollBlackholeIntervalMinutes = 10
		updated = true
	}

	if configInterface["ArrHistoryUpdateIntervalSeconds"] == nil {
		log.Info("ArrHistoryUpdateIntervalSeconds not set, setting to 20")
		config.ArrHistoryUpdateIntervalSeconds = 20
		updated = true
	}

	if configInterface["ErroredTransferDeleteGracePeriodSeconds"] == nil {
		log.Info("ErroredTransferDeleteGracePeriodSeconds not set, setting to 300")
		config.ErroredTransferDeleteGracePeriodSeconds = 300
		updated = true
	}

	if configInterface["MaxActivePremiumizeTransfers"] == nil || config.MaxActivePremiumizeTransfers <= 0 {
		log.Info("MaxActivePremiumizeTransfers not set to a positive value, setting to 20")
		config.MaxActivePremiumizeTransfers = DefaultMaxActivePremiumizeTransfers
		updated = true
	}

	if configInterface["MinFairUsePoints"] == nil || config.MinFairUsePoints < 0 {
		log.Info("MinFairUsePoints not set to a non-negative value, setting to 0 (fair-use reserve disabled)")
		config.MinFairUsePoints = 0
		updated = true
	}

	config.altConfigLocation = altConfigLocation

	if updated {
		log.Trace("Version updated saving")
		err = config.Save()

		if err == nil {
			log.Trace("Config saved")
			return config, nil
		} else {
			log.Errorf("Failed to save config to %s", configLocation)
			log.Error(err)
			return config, ErrFailedToSaveConfig
		}
	}

	log.Trace("Config loaded")
	return config, nil
}

func defaultConfig() Config {
	return Config{
		PremiumizemeAPIKey: "xxxxxxxxx",
		Arrs: []ArrConfig{
			{Name: "sonarr", URL: "http://127.0.0.1:8989", APIKey: "xxxxxxxxx", Type: Sonarr},
			{Name: "radarr", URL: "http://127.0.0.1:7878", APIKey: "xxxxxxxxx", Type: Radarr},
			{Name: "lidarr", URL: "http://127.0.0.1:8686", APIKey: "xxxxxxxxx", Type: Lidarr},
		},
		BlackholeDirectory:                      "",
		PollBlackholeDirectory:                  false,
		PollBlackholeIntervalMinutes:            10,
		DownloadsDirectory:                      "",
		TransferDirectory:                       "arrDownloads",
		BindIP:                                  "0.0.0.0",
		BindPort:                                "8182",
		WebRoot:                                 "",
		SimultaneousDownloads:                   5,
		MaxActivePremiumizeTransfers:            DefaultMaxActivePremiumizeTransfers,
		MinFairUsePoints:                        0,
		DownloadSpeedLimit:                      100,
		EnableTlsCheck:                          false,
		TransferOnlyMode:                        false,
		EnableArrSubfolders:                     false,
		ArrHistoryUpdateIntervalSeconds:         20,
		ErroredTransferDeleteGracePeriodSeconds: 300,
	}
}

var (
	ErrDownloadDirectorySetToRoot    = errors.New("download directory set to root")
	ErrDownloadDirectoryNotWriteable = errors.New("download directory not writeable")
)

func (c *Config) GetDownloadsBaseLocation() (string, error) {
	if c.DownloadsDirectory == "" {
		log.Tracef("Download directory not set, using default: %s", os.TempDir())
		return path.Join(os.TempDir(), "premiumizearrd"), nil
	}

	if c.DownloadsDirectory == "/" || c.DownloadsDirectory == "\\" || c.DownloadsDirectory == "C:\\" {
		log.Error("Download directory set to root, please set a directory")
		return "", ErrDownloadDirectorySetToRoot
	}

	if !utils.IsDirectoryWriteable(c.DownloadsDirectory) {
		log.Errorf("Download directory not writeable: %s", c.DownloadsDirectory)
		return c.DownloadsDirectory, ErrDownloadDirectoryNotWriteable
	}

	log.Tracef("Download directory set to: %s", c.DownloadsDirectory)
	return c.DownloadsDirectory, nil
}
