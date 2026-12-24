package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shmuky/BluetoothStudio/internal/updater"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: btstudio-release <keygen|sign> [flags]")
		os.Exit(1)
	}
	switch os.Args[1] {
	case "keygen":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fatal(err)
		}
		out := map[string]string{
			"public_key":  base64.RawURLEncoding.EncodeToString(pub),
			"private_key": base64.RawURLEncoding.EncodeToString(priv.Seed()),
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)

	case "sign":
		fs := flag.NewFlagSet("sign", flag.ExitOnError)
		ver := fs.String("version", "", "Release version (e.g. 0.2.0)")
		ch := fs.String("channel", "stable", "Release channel (stable|beta)")
		baseURL := fs.String("base-url", updater.DefaultBaseURL, "Public release base URL")
		privB64 := fs.String("private-key", os.Getenv("BTSTUDIO_RELEASE_PRIVKEY"), "Ed25519 32-byte seed (base64url)")
		notes := fs.String("notes", "", "Release notes")
		outDir := fs.String("out-dir", ".", "Directory to write manifest.json and manifest.json.sig")
		_ = fs.Parse(os.Args[2:])

		if *ver == "" || fs.NArg() == 0 {
			fatal(fmt.Errorf("usage: btstudio-release sign --version X.Y.Z --channel stable <platform=path>..."))
		}

		m := updater.Manifest{
			Channel:        *ch,
			Version:        strings.TrimPrefix(*ver, "v"),
			RolloutPercent: 100,
			Artifacts:      map[string]updater.Artifact{},
			Notes:          *notes,
			PublishedAt:    time.Now().UTC().Format(time.RFC3339),
		}

		for _, arg := range fs.Args() {
			parts := strings.SplitN(arg, "=", 2)
			if len(parts) != 2 {
				fatal(fmt.Errorf("expected platform=path, got %q", arg))
			}
			plat, fpath := parts[0], parts[1]
			data, err := os.ReadFile(fpath)
			if err != nil {
				fatal(err)
			}
			sum := sha256.Sum256(data)
			m.Artifacts[plat] = updater.Artifact{
				URL:    fmt.Sprintf("%s/%s/%s", strings.TrimRight(*baseURL, "/"), m.Version, filepath.Base(fpath)),
				SHA256: hex.EncodeToString(sum[:]),
				Size:   int64(len(data)),
			}
		}

		raw, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			fatal(err)
		}
		if err := os.MkdirAll(*outDir, 0o755); err != nil {
			fatal(err)
		}
		mPath := filepath.Join(*outDir, "manifest.json")
		if err := os.WriteFile(mPath, raw, 0o644); err != nil {
			fatal(err)
		}

		if *privB64 != "" {
			seed, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(*privB64))
			if err != nil || len(seed) != ed25519.SeedSize {
				fatal(fmt.Errorf("invalid Ed25519 private key seed"))
			}
			priv := ed25519.NewKeyFromSeed(seed)
			sig := ed25519.Sign(priv, raw)
			sPath := filepath.Join(*outDir, "manifest.json.sig")
			if err := os.WriteFile(sPath, []byte(base64.RawURLEncoding.EncodeToString(sig)), 0o644); err != nil {
				fatal(err)
			}
			fmt.Printf("Signed %s and %s (%d artifacts)\n", mPath, sPath, len(m.Artifacts))
		} else {
			fmt.Printf("Wrote unsigned %s (%d artifacts)\n", mPath, len(m.Artifacts))
		}

	default:
		fatal(fmt.Errorf("unknown subcommand %q", os.Args[1]))
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
