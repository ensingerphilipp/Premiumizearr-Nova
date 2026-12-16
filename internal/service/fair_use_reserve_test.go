package service

import (
	"strings"
	"testing"
	"time"

	"github.com/ensingerphilipp/premiumizearr-nova/internal/config"
	"github.com/ensingerphilipp/premiumizearr-nova/pkg/premiumizeme"
)

// Tests for the MinFairUsePoints download reserve: below the reserve no new
// download to disk starts, the pause holds for fairUseRecheckInterval
// before premiumize.me is asked again, and an unknown balance fails open.

const (
	fairUseJobID   = "job-id"
	fairUseJobName = "Some.Show.S01"
)

// newFairUseTestManager returns a manager whose premiumize.me downloads
// folder holds one completed folder job, with the given reserve.
func newFairUseTestManager(t *testing.T, minPoints int, items ...premiumizeme.Item) (*TransferManagerService, *pmeStub) {
	t.Helper()
	stub := newPmeStub(t, false)
	if len(items) == 0 {
		items = []premiumizeme.Item{{ID: fairUseJobID, Name: fairUseJobName, Type: "folder"}}
	}
	stub.mu.Lock()
	stub.table["main-id"] = items
	stub.mu.Unlock()

	m := newManagerTestService(t, stub, &config.Config{
		DownloadsDirectory:    t.TempDir(),
		TransferDirectory:     "arrDownloads",
		SimultaneousDownloads: 5,
		DownloadSpeedLimit:    100,
		MinFairUsePoints:      minPoints,
	}, map[string]string{})
	return m, stub
}

func setAccountInfo(stub *pmeStub, body string, fail bool) {
	stub.mu.Lock()
	stub.accountInfo = body
	stub.accountInfoFail = fail
	stub.mu.Unlock()
}

func countCalls(stub *pmeStub, pred func(pmeCall) bool) int {
	stub.mu.Lock()
	defer stub.mu.Unlock()
	n := 0
	for _, c := range stub.calls {
		if pred(c) {
			n++
		}
	}
	return n
}

func isAccountInfoCall(c pmeCall) bool { return c.Path == "/api/account/info" }

// isJobListing matches the listing of the job folder, the first request a
// started download makes.
func isJobListing(c pmeCall) bool {
	return c.Path == "/api/folder/list" && c.Query["id"] == fairUseJobID
}

// waitForJobDone waits until the started (empty) job folder was deleted on
// premiumize.me, i.e. its download goroutine has finished.
func waitForJobDone(t *testing.T, stub *pmeStub) {
	t.Helper()
	waitForCall(t, stub, 5*time.Second, "started job did not finish", func(c pmeCall) bool {
		return c.Path == "/api/folder/delete" && c.Query["id"] == fairUseJobID
	})
}

func TestFairUseReserveDisabledMakesNoAccountCalls(t *testing.T) {
	m, stub := newFairUseTestManager(t, 0)

	if !m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned false with the reserve disabled")
	}
	waitForCall(t, stub, 5*time.Second, "download did not start with the reserve disabled", isJobListing)
	waitForJobDone(t, stub)

	if n := countCalls(stub, isAccountInfoCall); n != 0 {
		t.Fatalf("account/info calls = %d, want 0 with MinFairUsePoints = 0", n)
	}
	if status := m.GetStatus(); status != "" {
		t.Fatalf("status = %q, want empty", status)
	}
}

func TestFairUseReservePausesBelowReserveAndHoldsUntilRecheck(t *testing.T) {
	m, stub := newFairUseTestManager(t, 200)
	clock := newFakeClock()
	m.nowFunc = clock.Now
	// 15% of the regular balance left: 150 points.
	setAccountInfo(stub, `{"status":"success","limit_used":0.85,"booster_points":0}`, false)

	if m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned true below the reserve, want false (stop this poll)")
	}
	if status := m.GetStatus(); !strings.Contains(status, "Downloads paused: 150 ") {
		t.Fatalf("status = %q, want the pause message with 150 points left", status)
	}

	// Within the recheck interval the pause holds without asking again,
	// even though the balance has recovered meanwhile.
	setAccountInfo(stub, `{"status":"success","limit_used":0.5,"booster_points":0}`, false)
	clock.Advance(fairUseRecheckInterval - time.Second)
	if m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned true while the pause should hold")
	}
	if n := countCalls(stub, isAccountInfoCall); n != 1 {
		t.Fatalf("account/info calls = %d, want 1 (no lookup while the pause holds)", n)
	}
	assertNoCallWithin(t, stub, 300*time.Millisecond, "a download started below the reserve", isJobListing)

	// After the interval the balance is looked up again and downloads resume.
	clock.Advance(2 * time.Second)
	if !m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned false after the balance recovered")
	}
	waitForCall(t, stub, 5*time.Second, "download did not resume after the balance recovered", isJobListing)
	waitForJobDone(t, stub)
	if n := countCalls(stub, isAccountInfoCall); n != 2 {
		t.Fatalf("account/info calls = %d, want 2", n)
	}
	if status := m.GetStatus(); status != "" {
		t.Fatalf("status = %q, want empty after resuming", status)
	}
}

// TestFairUseReserveCountsBoosterPointsAndAllowsAtReserve pins the boundary:
// a balance exactly at the reserve, made of regular and booster points,
// still allows the download.
func TestFairUseReserveCountsBoosterPointsAndAllowsAtReserve(t *testing.T) {
	m, stub := newFairUseTestManager(t, 200)
	// 0 regular points left, 200 booster points.
	setAccountInfo(stub, `{"status":"success","limit_used":1,"booster_points":200}`, false)

	if !m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned false at exactly the reserve")
	}
	waitForCall(t, stub, 5*time.Second, "download did not start at exactly the reserve", isJobListing)
	waitForJobDone(t, stub)
}

func TestFairUseReserveFailsOpenWhenBalanceIsUnknown(t *testing.T) {
	for name, setup := range map[string]func(*pmeStub){
		"lookup fails":       func(s *pmeStub) { setAccountInfo(s, "", true) },
		"limit_used missing": func(s *pmeStub) { setAccountInfo(s, `{"status":"success","booster_points":0}`, false) },
	} {
		t.Run(name, func(t *testing.T) {
			m, stub := newFairUseTestManager(t, 200)
			setup(stub)

			if !m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
				t.Fatalf("checkFolder returned false with an unknown balance, want fail-open")
			}
			waitForCall(t, stub, 5*time.Second, "download did not start with an unknown balance", isJobListing)
			waitForJobDone(t, stub)
			if status := m.GetStatus(); !strings.Contains(status, "unknown") {
				t.Fatalf("status = %q, want the unknown-balance message", status)
			}
		})
	}
}

// TestFairUseReserveStillWrapsFileItems: wrapping a single-file transfer
// into a folder costs no fair-use points, so it is not held by the reserve
// and does not look up the balance.
func TestFairUseReserveStillWrapsFileItems(t *testing.T) {
	m, stub := newFairUseTestManager(t, 200, premiumizeme.Item{ID: "file-id", Name: "movie.mkv", Type: "file"})
	setAccountInfo(stub, `{"status":"success","limit_used":0.99,"booster_points":0}`, false)

	if !m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned false for a file item")
	}
	if !stub.anyCall(func(c pmeCall) bool {
		return c.Path == "/api/folder/create" && c.Query["name"] == "movie.mkv.folder"
	}) {
		t.Fatalf("file item was not wrapped into a folder: calls = %v", stub.calls)
	}
	if n := countCalls(stub, isAccountInfoCall); n != 0 {
		t.Fatalf("account/info calls = %d, want 0 for a file item", n)
	}
}

// TestFairUseReserveChangeAppliesOnNextPoll: lowering the reserve in the
// config ends a running pause on the next poll instead of after the
// recheck interval.
func TestFairUseReserveChangeAppliesOnNextPoll(t *testing.T) {
	m, stub := newFairUseTestManager(t, 200)
	clock := newFakeClock()
	m.nowFunc = clock.Now
	setAccountInfo(stub, `{"status":"success","limit_used":0.85,"booster_points":0}`, false)

	if m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned true below the reserve")
	}

	oldConfig := *m.config
	m.config.MinFairUsePoints = 100
	m.ConfigUpdatedCallback(oldConfig, *m.config)

	if !m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned false after lowering the reserve below the balance")
	}
	waitForCall(t, stub, 5*time.Second, "download did not start after lowering the reserve", isJobListing)
	waitForJobDone(t, stub)
}

// TestFairUseReserveDisablingClearsPauseStatus: setting the reserve back to
// 0 lets downloads start again and clears the pause message.
func TestFairUseReserveDisablingClearsPauseStatus(t *testing.T) {
	m, stub := newFairUseTestManager(t, 200)
	setAccountInfo(stub, `{"status":"success","limit_used":0.85,"booster_points":0}`, false)

	if m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned true below the reserve")
	}

	oldConfig := *m.config
	m.config.MinFairUsePoints = 0
	m.ConfigUpdatedCallback(oldConfig, *m.config)

	if !m.checkFolder("main-id", m.config.DownloadsDirectory, rootExclusions{}) {
		t.Fatalf("checkFolder returned false with the reserve disabled")
	}
	waitForCall(t, stub, 5*time.Second, "download did not start after disabling the reserve", isJobListing)
	waitForJobDone(t, stub)
	if status := m.GetStatus(); status != "" {
		t.Fatalf("status = %q, want empty after disabling the reserve", status)
	}
}
