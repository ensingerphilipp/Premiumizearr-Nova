package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"github.com/ensingerphilipp/premiumizearr-nova/internal/config"
)

type ConfigChangeResponse struct {
	Succeeded bool   `json:"succeeded"`
	Status    string `json:"status"`
}

// numericConfigFields must exactly match the integer fields of
// config.Config, addressed by their JSON keys (TestNumericConfigFieldsMatchesConfigIntFields
// enforces the exact-set invariant). Client-side counterpart: numericFields
// in web/src/pages/Config.svelte.
var numericConfigFields = []string{
	"PollBlackholeIntervalMinutes",
	"SimultaneousDownloads",
	"MaxActivePremiumizeTransfers",
	"MinFairUsePoints",
	"DownloadSpeedLimit",
	"ArrHistoryUpdateIntervalSeconds",
	"ErroredTransferDeleteGracePeriodSeconds",
}

// optionalConfigPayloadFields may be missing from a POST /api/config
// payload, so API clients written before these settings existed keep
// working. A missing value decodes as 0: for MaxActivePremiumizeTransfers
// the next config load normalizes that back to the default, for
// MinFairUsePoints 0 means the fair-use reserve is disabled.
var optionalConfigPayloadFields = map[string]bool{
	"MaxActivePremiumizeTransfers": true,
	"MinFairUsePoints":             true,
}

// configJSONKeySet is the set of JSON keys of config.Config's exported
// fields, derived once from the struct's json tags.
var configJSONKeySet = configJSONKeysOf(config.Config{})

// configJSONKeysOf derives the JSON keys of a struct's exported fields from
// their json tags (first token; a "-" tag skips the field; an absent or
// empty tag falls back to the Go field name).
func configJSONKeysOf(v any) map[string]bool {
	t := reflect.TypeOf(v)
	keys := make(map[string]bool, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue // unexported
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		key := strings.Split(tag, ",")[0]
		if key == "" {
			key = f.Name
		}
		keys[key] = true
	}
	return keys
}

// numericConfigFieldFor resolves a payload key to the canonical numeric
// config field it decodes into. encoding/json matches field names
// case-insensitively, so the validation must match the same way.
func numericConfigFieldFor(key string) (string, bool) {
	for _, field := range numericConfigFields {
		if strings.EqualFold(key, field) {
			return field, true
		}
	}
	return "", false
}

// validateConfigPayload rejects a top-level JSON null payload, an incomplete
// payload for required config fields (missing fields would be silently zeroed
// by whole-struct replace), and explicit JSON null for numeric fields.
// MaxActivePremiumizeTransfers and MinFairUsePoints stay optional here for
// older API clients (optionalConfigPayloadFields); a missing value stores 0
// like any other as-is value: the next config load normalizes the cap back
// to its default, and a 0 reserve is disabled.
// An explicit 0 remains valid for settings where 0 has a meaning, such as an
// unlimited download speed.
func validateConfigPayload(body []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		// Not a JSON object; the struct decode in the caller reports it.
		return nil
	}
	if raw == nil {
		// A top-level null body decodes into a nil map here and into a
		// zero-value config.Config in the caller, wiping the config.
		return fmt.Errorf("payload is null; expected a JSON object of config fields")
	}
	var missing []string
	for key := range configJSONKeySet {
		// Settings added after the first API clients stay optional; see
		// optionalConfigPayloadFields.
		if optionalConfigPayloadFields[key] {
			continue
		}
		if _, present := raw[key]; !present {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("missing config field(s): %s", strings.Join(missing, ", "))
	}
	for key, value := range raw {
		if field, ok := numericConfigFieldFor(key); ok && string(bytes.TrimSpace(value)) == "null" {
			return fmt.Errorf("field %q is null; numeric fields must be numbers, not empty", field)
		}
	}

	return nil
}

func (s *WebServerService) ConfigHandler(w http.ResponseWriter, r *http.Request) {

	switch r.Method {
	case http.MethodGet:
		data, err := json.Marshal(s.config)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Write(data)
	case http.MethodPost:
		// Cap body buffering: a legitimate payload is a few hundred bytes,
		// so 1 MiB leaves ample headroom while bounding the memory an
		// unauthenticated request can force into ReadAll.
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			EncodeAndWriteConfigChangeResponse(w, &ConfigChangeResponse{
				Succeeded: false,
				Status:    fmt.Sprintf("Config failed to update: %s", err.Error()),
			})
			return
		}
		if err := validateConfigPayload(body); err != nil {
			EncodeAndWriteConfigChangeResponse(w, &ConfigChangeResponse{
				Succeeded: false,
				Status:    fmt.Sprintf("Config failed to update: %s", err.Error()),
			})
			return
		}
		var newConfig config.Config
		if err := json.Unmarshal(body, &newConfig); err != nil {
			EncodeAndWriteConfigChangeResponse(w, &ConfigChangeResponse{
				Succeeded: false,
				Status:    fmt.Sprintf("Config failed to update: %s", err.Error()),
			})
			return
		}
		// Mirror the startup gate in LoadOrCreateConfig: slug validation
		// applies only with the feature on, so an upgrade whose legacy
		// config.yaml still carries capitalized names can save unrelated
		// changes without being forced to retype every Arr name.
		if newConfig.EnableArrSubfolders {
			if err := config.ValidateArrs(newConfig.Arrs); err != nil {
				EncodeAndWriteConfigChangeResponse(w, &ConfigChangeResponse{
					Succeeded: false,
					Status:    err.Error(),
				})
				return
			}
			// Mirror the startup gate as well: an empty blackhole
			// directory is unusable for per-Arr subfolders (local folders
			// and uploads would resolve to relative paths, findings
			// S-19/S-29), so the save is rejected with a clear message
			// instead of being silently accepted.
			if newConfig.BlackholeDirectory == "" {
				EncodeAndWriteConfigChangeResponse(w, &ConfigChangeResponse{
					Succeeded: false,
					Status:    config.ErrEmptyBlackholeDirectory.Error(),
				})
				return
			}
		}
		// The persistence error is reported instead of a blanket success:
		// the config was validated above, so a save failure is a real
		// problem the user needs to see (finding C-4f). The reconfiguration
		// of the services is asynchronous and its failures are logged and
		// retried by the services without undoing the saved config.
		if err := s.config.UpdateConfig(newConfig); err != nil {
			EncodeAndWriteConfigChangeResponse(w, &ConfigChangeResponse{
				Succeeded: false,
				Status:    fmt.Sprintf("Config was validated but could not be saved: %s", err.Error()),
			})
			return
		}
		EncodeAndWriteConfigChangeResponse(w, &ConfigChangeResponse{
			Succeeded: true,
			Status:    "Config updated",
		})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}

}

func EncodeAndWriteConfigChangeResponse(w http.ResponseWriter, resp *ConfigChangeResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Write(data)
}
