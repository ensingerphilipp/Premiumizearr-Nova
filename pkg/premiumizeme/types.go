package premiumizeme

type SimpleResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type AccountInfoResponse struct {
	Status        string   `json:"status"`
	Message       string   `json:"message"`
	LimitUsed     *float64 `json:"limit_used"`
	BoosterPoints *float64 `json:"booster_points"`
}

func (accountInfo AccountInfoResponse) QuotaExhausted() bool {
	return accountInfo.LimitUsed != nil &&
		accountInfo.BoosterPoints != nil &&
		*accountInfo.LimitUsed >= 1.0 &&
		*accountInfo.BoosterPoints <= 0
}

// FairUseRegularPointsMax is the regular fair-use balance of a premium
// account: it starts at 1000 points, which is also the most it can hold
// (premiumize.me help, "How much can I download?"). limit_used is the used
// fraction of this balance; booster points are reported separately.
const FairUseRegularPointsMax = 1000.0

// RemainingFairUsePoints returns the fair-use points the account can still
// spend: the unused part of the regular balance plus any booster points.
// As a rule of thumb, 1 point is 1 GB of download traffic. ok is false when
// the response carries no limit_used, so callers can treat the balance as
// unknown instead of as empty.
func (accountInfo AccountInfoResponse) RemainingFairUsePoints() (points float64, ok bool) {
	if accountInfo.LimitUsed == nil {
		return 0, false
	}
	used := *accountInfo.LimitUsed
	if used < 0 {
		used = 0
	}
	if used > 1 {
		used = 1
	}
	points = (1 - used) * FairUseRegularPointsMax
	if accountInfo.BoosterPoints != nil && *accountInfo.BoosterPoints > 0 {
		points += *accountInfo.BoosterPoints
	}
	return points, true
}

type GenerateZipResponse struct {
	Status   string `json:"status"`
	Location string `json:"location"`
}

type GenerateFileLinkResponse struct {
	Status string `json:"status"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Link   string `json:"link"`
	Type   string `json:"type"`
}

type ListTransfersResponse struct {
	Status    string     `json:"status"`
	Transfers []Transfer `json:"transfers"`
}

type CreateTransferResponse struct {
	Status  string `json:"status"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

type CreateFolderResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	ID      string `json:"id"`
}

type ListFoldersResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Content  []Item `json:"content"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
	FolderID string `json:"folder_id"`
}

type Item struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	CreatedAt  int    `json:"created_at"`
	MimeType   string `json:"mime_type"`
	Link       string `json:"link"`
	StreamLink string `json:"stream_link"`
}
type FolderItems struct {
	Status   string `json:"status"`
	Contant  []Item `json:"content"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
	FolderID string `json:"folder_id"`
}

type Transfer struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Message  string  `json:"message"`
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	Src      string  `json:"src"`
	FolderID string  `json:"folder_id"`
	FileID   string  `json:"file_id"`
}

const (
	ERROR_FOLDER_ALREADY_EXISTS = "This folder already exists."
)
