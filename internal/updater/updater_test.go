package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSignedManifestCheck(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	manifest := Manifest{
		Channel:        "stable",
		Version:        "9.9.9",
		RolloutPercent: 100,
		Artifacts: map[string]Artifact{
			PlatformKey(): {
				URL:    "https://ironbit.shmuky.dev/releases/bluetooth-studio/9.9.9/btstudio",
				SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				Size:   1024,
			},
		},
	}
	rawManifest, _ := json.Marshal(manifest)
	sig := ed25519.Sign(priv, rawManifest)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stable/manifest.json":
			_, _ = w.Write(rawManifest)
		case "/stable/manifest.json.sig":
			_, _ = w.Write([]byte(base64.RawURLEncoding.EncodeToString(sig)))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	u := &Updater{
		BaseURL:   srv.URL,
		Channel:   "stable",
		PublicKey: base64.RawURLEncoding.EncodeToString(pub),
		Client:    srv.Client(),
	}

	res := u.Check(context.Background())
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if !res.SignatureValid || !res.UpdateAvailable || res.LatestVersion != "9.9.9" {
		t.Fatalf("unexpected check result: %+v", res)
	}
}
