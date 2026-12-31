package updater

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/slots"
)

const (
	repo       = "ulm0/argus"
	githubAPI  = "https://api.github.com"
	binaryDest = "/usr/local/bin/argus"
)

// Release holds information about a GitHub release.
type Release struct {
	Version     string
	DownloadURL string
	ChecksumURL string
	AssetName   string
	PublishedAt time.Time
}

var apiBase = githubAPI // but in tests

var (
	pendingMu      sync.RWMutex
	pendingRelease *Release
	checkedAt      time.Time
)

// Check asks GitHub for a newer release and remembers the answer.
func Check(currentVersion, channel string) (*Release, error) {
	r, err := CheckLatest(currentVersion, channel)
	if err != nil {
		return nil, err
	}
	pendingMu.Lock()
	defer pendingMu.Unlock()
	pendingRelease, checkedAt = r, time.Now()
	return r, nil
}

// CheckedAt is when Check last got an answer; zero if it never did.
func CheckedAt() time.Time {
	pendingMu.RLock()
	defer pendingMu.RUnlock()
	return checkedAt
}

// GetPendingRelease returns the currently stored pending release, or nil if none.
func GetPendingRelease() *Release {
	pendingMu.RLock()
	defer pendingMu.RUnlock()
	return pendingRelease
}

// IsOnline reports whether api.github.com is reachable.
func IsOnline() bool {
	conn, err := net.DialTimeout("tcp", "api.github.com:443", 5*time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

type githubRelease struct {
	TagName     string    `json:"tag_name"`
	Draft       bool      `json:"draft"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

var versionTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// newest is the channel's newest release: beta has the pre-releases too.
func newest(currentVersion, channel string) (*githubRelease, error) {
	if channel != "beta" {
		return fetchRelease("latest", currentVersion)
	}
	var all []githubRelease
	if err := fetch("?per_page=30", currentVersion, &all); err != nil {
		return nil, err
	}
	var best *githubRelease
	for i, r := range all {
		if !r.Draft && versionTag.MatchString(r.TagName) && (best == nil || compareSemver(r.TagName[1:], best.TagName[1:]) > 0) {
			best = &all[i]
		}
	}
	if best == nil {
		return nil, errors.New("there are no releases")
	}
	return best, nil
}

// Force is the newest release if it is newer, and else this version again. It never goes back to an older one.
func Force(currentVersion, channel string) (*Release, error) {
	if r, err := CheckLatest(currentVersion, channel); err != nil || r != nil {
		return r, err
	}
	tag := currentVersion
	if tag != "" && tag[0] >= '0' && tag[0] <= '9' {
		tag = "v" + tag
	}
	return ByTag(tag, currentVersion)
}

// CheckLatest fetches the channel's newest GitHub release and compares it to currentVersion.
// Returns nil, nil if already up to date.
func CheckLatest(currentVersion, channel string) (*Release, error) {
	r, err := newest(currentVersion, channel)
	if err != nil {
		return nil, err
	}
	current := strings.TrimPrefix(currentVersion, "v")
	if current == "dev" || compareSemver(strings.TrimPrefix(r.TagName, "v"), current) <= 0 {
		return nil, nil
	}
	return r.release()
}

// ByTag fetches a given release, newer or not: a test image is a pre-release, which CheckLatest never sees.
func ByTag(tag, currentVersion string) (*Release, error) {
	r, err := fetchRelease("tags/"+url.PathEscape(tag), currentVersion)
	if err != nil {
		return nil, err
	}
	return r.release()
}

func fetchRelease(which, currentVersion string) (*githubRelease, error) {
	var gr githubRelease
	if err := fetch("/"+which, currentVersion, &gr); err != nil {
		return nil, err
	}
	return &gr, nil
}

func fetch(which, currentVersion string, into any) error {
	url := fmt.Sprintf("%s/repos/%s/releases%s", apiBase, repo, which)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "argus/"+currentVersion)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("github api: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("github api returned %d", resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// release finds this device's asset in it.
func (gr *githubRelease) release() (*Release, error) {
	assetName := assetNameForArch(gr.TagName)
	if platform.LinuxKit() {
		assetName = slots.ManifestName // the image is updated as a whole (internal/slots)
	}
	downloadURL := ""
	checksumURL := ""
	for _, a := range gr.Assets {
		switch a.Name {
		case assetName:
			downloadURL = a.BrowserDownloadURL
		case "checksums.txt":
			checksumURL = a.BrowserDownloadURL
		}
	}
	if downloadURL == "" {
		return nil, fmt.Errorf("no asset found for %s (looked for %s)", gr.TagName, assetName)
	}

	return &Release{
		Version:     gr.TagName,
		DownloadURL: downloadURL,
		ChecksumURL: checksumURL,
		AssetName:   assetName,
		PublishedAt: gr.PublishedAt,
	}, nil
}

// Install downloads the raw argus binary published by GoReleaser (binary format,
// no archive wrapping), atomically replaces /usr/local/bin/argus, and restarts
// the systemd service.
//
// The temp file is created in the same directory as binaryDest so that
// os.Rename stays on the same filesystem (avoiding EXDEV cross-device errors).
func Install(release *Release) error {
	if err := Replace(release); err != nil {
		return err
	}
	// Restart service; best-effort — the binary is already replaced.
	_ = exec.Command("systemctl", "restart", "argus.service").Run()
	return nil
}

// Replace is Install without the restart.
func Replace(release *Release) error {
	// The image's root is read-only: it is updated as a whole image, not by
	// swapping the binary.
	if platform.LinuxKit() {
		return platform.ErrLinuxKit
	}
	destDir := binaryDest[:strings.LastIndex(binaryDest, "/")]

	tmp, err := os.CreateTemp(destDir, ".argus-update-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := downloadTo(release.DownloadURL, tmp); err != nil {
		tmp.Close()
		return fmt.Errorf("download: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync download: %w", err)
	}
	tmp.Close()

	// Verify the downloaded binary against the release checksums before making it
	// executable and swapping it into the root binary path. Fail closed: an
	// unverifiable download is never installed.
	if err := verifyChecksum(tmpPath, release); err != nil {
		return fmt.Errorf("verify download: %w", err)
	}

	if err := os.Chmod(tmpPath, 0755); err != nil {
		return fmt.Errorf("chmod binary: %w", err)
	}

	// Back up the existing binary before swapping.
	backupPath := binaryDest + ".backup"
	backedUp := false
	if _, err := os.Stat(binaryDest); err == nil {
		if err := os.Rename(binaryDest, backupPath); err == nil {
			backedUp = true
		}
	}

	if err := os.Rename(tmpPath, binaryDest); err != nil {
		// Restore the previous binary so a failed swap can't leave the service
		// with no executable at all.
		if backedUp {
			_ = os.Rename(backupPath, binaryDest)
		}
		return fmt.Errorf("install binary: %w", err)
	}

	return nil
}

// assetNameForArch returns the GoReleaser binary asset filename for the current
// architecture, matching the name_template in .goreleaser.yaml.
// e.g. "argus_1.2.3_linux_arm64", "argus_1.2.3_linux_armv6"
func assetNameForArch(tag string) string {
	version := strings.TrimPrefix(tag, "v")
	var archSuffix string
	switch runtime.GOARCH {
	case "arm64":
		archSuffix = "arm64"
	case "arm":
		if goarm == "7" {
			archSuffix = "armv7"
		} else {
			archSuffix = "armv6"
		}
	case "amd64":
		archSuffix = "amd64"
	default:
		archSuffix = runtime.GOARCH
	}
	return fmt.Sprintf("argus_%s_linux_%s", version, archSuffix)
}

// verifyChecksum fetches the release checksums.txt, looks up the SHA-256 for the
// downloaded asset, and compares it to the hash of the file at path.
func verifyChecksum(path string, release *Release) error {
	if release.ChecksumURL == "" {
		return fmt.Errorf("no checksums.txt published for release %s", release.Version)
	}

	want, err := fetchChecksum(release.ChecksumURL, release.AssetName)
	if err != nil {
		return err
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("hash binary: %w", err)
	}
	got := hex.EncodeToString(h.Sum(nil))

	if !strings.EqualFold(got, want) {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", release.AssetName, got, want)
	}
	return nil
}

// fetchChecksum downloads checksums.txt and returns the hex SHA-256 recorded for
// assetName. The file uses the standard "<hash>  <filename>" line format.
func fetchChecksum(url, assetName string) (string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksums download returned %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[1] == assetName {
			return fields[0], nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("no checksum entry for %s", assetName)
}

func downloadTo(url string, dst *os.File) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned %d", resp.StatusCode)
	}
	_, err = io.Copy(dst, resp.Body)
	return err
}

// compareSemver compares two semver strings (e.g. "1.2.3").
// Returns 1 if a > b, -1 if a < b, 0 if equal.
// Non-numeric segments are treated as 0.
func compareSemver(a, b string) int {
	partsA := strings.SplitN(a, ".", 3)
	partsB := strings.SplitN(b, ".", 3)
	for len(partsA) < 3 {
		partsA = append(partsA, "0")
	}
	for len(partsB) < 3 {
		partsB = append(partsB, "0")
	}
	for i := 0; i < 3; i++ {
		na, _ := strconv.Atoi(partsA[i])
		nb, _ := strconv.Atoi(partsB[i])
		if na > nb {
			return 1
		}
		if na < nb {
			return -1
		}
	}
	return 0
}
