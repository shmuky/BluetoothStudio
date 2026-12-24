package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/minio/selfupdate"
)

// Build-time injected variables via -ldflags.
var (
	Version          = "0.1.0-dev"
	DefaultBaseURL   = "https://ironbit.shmuky.dev/releases/bluetooth-studio"
	DefaultChannel   = "stable"
	DefaultPublicKey = "" // Base64url Ed25519 public key baked at release build time
)

// Artifact describes a single OS/arch binary inside a signed Iron release manifest.
type Artifact struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Manifest matches the IronHost release manifest format so Windows and Ubuntu update in tandem.
type Manifest struct {
	Channel        string              `json:"channel"`
	Version        string              `json:"version"`
	MinVersion     string              `json:"min_version,omitempty"`
	RolloutPercent int                 `json:"rollout_percent"`
	Artifacts      map[string]Artifact `json:"artifacts"`
	Notes          string              `json:"notes,omitempty"`
	PublishedAt    string              `json:"published_at,omitempty"`
}

// CheckResult is returned to the UI and CLI when checking for updates.
type CheckResult struct {
	CurrentVersion  string    `json:"current_version"`
	LatestVersion   string    `json:"latest_version,omitempty"`
	UpdateAvailable bool      `json:"update_available"`
	Channel         string    `json:"channel"`
	BaseURL         string    `json:"base_url"`
	PlatformKey     string    `json:"platform_key"`
	SignatureValid  bool      `json:"signature_valid"`
	Notes           string    `json:"notes,omitempty"`
	PublishedAt     string    `json:"published_at,omitempty"`
	Artifact        *Artifact `json:"artifact,omitempty"`
	Error           string    `json:"error,omitempty"`
}

// Updater manages Ed25519-verified self-updates from the dedicated Iron release URL.
type Updater struct {
	BaseURL   string
	Channel   string
	PublicKey string
	Client    *http.Client
}

// New creates an Updater using environment overrides or Iron defaults.
func New() *Updater {
	base := strings.TrimRight(os.Getenv("BTSTUDIO_UPDATE_URL"), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	ch := strings.TrimSpace(os.Getenv("BTSTUDIO_UPDATE_CHANNEL"))
	if ch == "" {
		ch = DefaultChannel
	}
	pub := strings.TrimSpace(os.Getenv("BTSTUDIO_UPDATE_PUBKEY"))
	if pub == "" {
		pub = DefaultPublicKey
	}
	return &Updater{
		BaseURL:   base,
		Channel:   ch,
		PublicKey: pub,
		Client:    &http.Client{Timeout: 60 * time.Second},
	}
}

// PlatformKey returns "<goos>-<goarch>" (e.g. "windows-amd64", "linux-amd64").
func PlatformKey() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

// Check fetches the channel manifest and verifies its signature and version.
func (u *Updater) Check(ctx context.Context) CheckResult {
	res := CheckResult{
		CurrentVersion: Version,
		Channel:        u.Channel,
		BaseURL:        u.BaseURL,
		PlatformKey:    PlatformKey(),
	}

	manifestURL := fmt.Sprintf("%s/%s/manifest.json", u.BaseURL, u.Channel)
	raw, err := u.httpGet(ctx, manifestURL)
	if err != nil {
		res.Error = fmt.Sprintf("fetch manifest (%s): %v", manifestURL, err)
		return res
	}

	if u.PublicKey != "" {
		sigURL := manifestURL + ".sig"
		sigRaw, err := u.httpGet(ctx, sigURL)
		if err != nil {
			res.Error = fmt.Sprintf("fetch manifest signature: %v", err)
			return res
		}
		if err := VerifySignature(u.PublicKey, raw, sigRaw); err != nil {
			res.Error = fmt.Sprintf("manifest signature invalid: %v", err)
			return res
		}
		res.SignatureValid = true
	}

	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		res.Error = fmt.Sprintf("parse manifest JSON: %v", err)
		return res
	}

	res.LatestVersion = m.Version
	res.Notes = m.Notes
	res.PublishedAt = m.PublishedAt
	if art, ok := m.Artifacts[res.PlatformKey]; ok {
		rebased, err := rebaseArtifactURL(u.BaseURL, art.URL)
		if err == nil {
			art.URL = rebased
		}
		res.Artifact = &art
		res.UpdateAvailable = CompareSemver(m.Version, Version) > 0
	} else {
		res.Error = fmt.Sprintf("no artifact for %s in manifest %s", res.PlatformKey, m.Version)
	}
	return res
}

// Apply downloads, SHA-256 verifies, preflights, and atomically swaps the current binary.
func (u *Updater) Apply(ctx context.Context) (CheckResult, error) {
	check := u.Check(ctx)
	if check.Error != "" {
		return check, fmt.Errorf("%s", check.Error)
	}
	if !check.UpdateAvailable || check.Artifact == nil {
		return check, nil
	}

	art := check.Artifact
	binBytes, err := u.httpGet(ctx, art.URL)
	if err != nil {
		return check, fmt.Errorf("download artifact: %w", err)
	}
	if art.Size > 0 && int64(len(binBytes)) != art.Size {
		return check, fmt.Errorf("size mismatch: got %d bytes, expected %d", len(binBytes), art.Size)
	}
	sum := sha256.Sum256(binBytes)
	gotHex := hex.EncodeToString(sum[:])
	if !strings.EqualFold(gotHex, art.SHA256) {
		return check, fmt.Errorf("SHA-256 mismatch: got %s, expected %s", gotHex, art.SHA256)
	}

	// Preflight test: write to temp file and run `<staged> version` before replacing live binary.
	tmpDir, err := os.MkdirTemp("", "btstudio-update-*")
	if err != nil {
		return check, err
	}
	defer os.RemoveAll(tmpDir)

	stagedName := "btstudio"
	if runtime.GOOS == "windows" {
		stagedName += ".exe"
	}
	stagedPath := filepath.Join(tmpDir, stagedName)
	if err := os.WriteFile(stagedPath, binBytes, 0o755); err != nil {
		return check, fmt.Errorf("stage binary: %w", err)
	}

	pfCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(pfCtx, stagedPath, "version").CombinedOutput(); err != nil {
		return check, fmt.Errorf("preflight check failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	// Atomic in-place self-update (handles Windows locked .exe rename safely).
	if err := selfupdate.Apply(bytes.NewReader(binBytes), selfupdate.Options{}); err != nil {
		if rErr := selfupdate.RollbackError(err); rErr != nil {
			return check, fmt.Errorf("apply update failed (%v) and rollback failed (%v)", err, rErr)
		}
		return check, fmt.Errorf("apply update failed (rolled back): %w", err)
	}

	return check, nil
}

func (u *Updater) httpGet(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	// Descriptive User-Agent avoids Cloudflare Error 1010 on workers.dev / ironbit.shmuky.dev.
	req.Header.Set("User-Agent", fmt.Sprintf("BluetoothStudio/%s (%s/%s)", Version, runtime.GOOS, runtime.GOARCH))
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 128<<20))
}

// VerifySignature checks an Ed25519 signature (base64url or raw 64 bytes) against payload.
func VerifySignature(pubB64 string, payload, sigBytes []byte) error {
	pub, err := decodeB64Flexible(strings.TrimSpace(pubB64))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid Ed25519 public key")
	}
	var sig []byte
	if len(sigBytes) == ed25519.SignatureSize {
		sig = sigBytes
	} else {
		sig, err = decodeB64Flexible(strings.TrimSpace(string(sigBytes)))
		if err != nil || len(sig) != ed25519.SignatureSize {
			return fmt.Errorf("invalid Ed25519 signature encoding")
		}
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), payload, sig) {
		return fmt.Errorf("signature verification failed")
	}
	return nil
}

func decodeB64Flexible(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{
		base64.RawURLEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.StdEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("invalid base64")
}

func rebaseArtifactURL(baseURL, artURL string) (string, error) {
	bu, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	au, err := url.Parse(artURL)
	if err != nil {
		return "", err
	}
	au.Scheme = bu.Scheme
	au.Host = bu.Host
	return au.String(), nil
}

// CompareSemver compares two vX.Y.Z strings; returns 1 if a > b, -1 if a < b, 0 if equal.
func CompareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	// Release version beats -dev prerelease of the same X.Y.Z
	aDev := strings.Contains(a, "-")
	bDev := strings.Contains(b, "-")
	if !aDev && bDev {
		return 1
	}
	if aDev && !bDev {
		return -1
	}
	return 0
}

func parseSemver(s string) [3]int {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		out[i], _ = strconv.Atoi(parts[i])
	}
	return out
}
