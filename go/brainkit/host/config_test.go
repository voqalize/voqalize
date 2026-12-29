package host

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go/conformance"
)

var envNames = []string{"PORT", "VOQALIZE_GIT_SHA", "VOQALIZE_BRAIN_PUBKEYS", "VOQALIZE_ALLOW_UNVERIFIED", "GEMINI_API_KEY",
	"OPENAI_API_KEY", "GEMINI_BASE_URL", "OPENAI_BASE_URL", "BRAINS_DRAIN_TIMEOUT"}

// setEnv gives the test exactly env; the names decoding creates are restored.
func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, n := range envNames {
		t.Setenv(n, "")
	}
	for n, v := range env {
		t.Setenv(n, v)
		if base, ok := strings.CutSuffix(n, "_B64"); ok {
			t.Setenv(base, "")
		}
	}
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestConfigDefaults(t *testing.T) {
	setEnv(t, map[string]string{"VOQALIZE_ALLOW_UNVERIFIED": "true"}) // only "1" counts
	got, err := ConfigFromEnv()
	want := Config{Addr: ":8080", GitSHA: "unknown", DrainTimeout: time.Hour, CloseGrace: 10 * time.Second}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestConfigFromEnv(t *testing.T) {
	other, err := conformance.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	first, second := keys().PublicPEM, other.PublicPEM
	setEnv(t, map[string]string{
		"PORT": "9000", "VOQALIZE_GIT_SHA": "abc", "VOQALIZE_ALLOW_UNVERIFIED": "1", "BRAINS_DRAIN_TIMEOUT": "90s",
		"GEMINI_API_KEY_B64": b64("gem\n"), "OPENAI_API_KEY": "oai", "GEMINI_BASE_URL": "http://g", "OPENAI_BASE_URL": "http://o",
		"VOQALIZE_BRAIN_PUBKEYS_B64": b64("# dev\n" + first + "\n" + second),
		"SOME_BRAINS_OWN_B64":        b64("two\nlines\n\n"),
	})
	got, err := ConfigFromEnv()
	want := Config{Addr: ":9000", GitSHA: "abc", PublicKeys: []string{first, second}, AllowUnverified: true,
		GeminiAPIKey: "gem", OpenAIAPIKey: "oai", GeminiBaseURL: "http://g", OpenAIBaseURL: "http://o",
		DrainTimeout: 90 * time.Second, CloseGrace: 10 * time.Second}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
	if v := os.Getenv("SOME_BRAINS_OWN"); v != "two\nlines" {
		t.Errorf("SOME_BRAINS_OWN = %q", v)
	}
	if _, set := os.LookupEnv("SOME_BRAINS_OWN_B64"); set {
		t.Error("SOME_BRAINS_OWN_B64 is still set")
	}
}

func TestConfigRefuses(t *testing.T) {
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	good := keys().PublicPEM
	for _, tc := range []struct{ name, key, value string }{
		{"port", "PORT", "secret-ish"},
		{"port range", "PORT", "70000"},
		{"drain", "BRAINS_DRAIN_TIMEOUT", "60"},
		{"no drain", "BRAINS_DRAIN_TIMEOUT", "0s"},
		{"base64", "GEMINI_API_KEY_B64", "secret-ish"},
		{"NUL", "GEMINI_API_KEY_B64", b64("secret-ish\x00")},
		{"no PEM", "VOQALIZE_BRAIN_PUBKEYS", "secret-ish"},
		{"escaped newlines", "VOQALIZE_BRAIN_PUBKEYS", strings.ReplaceAll(good, "\n", `\n`)},
		{"cut second key", "VOQALIZE_BRAIN_PUBKEYS", good + good[:200]},
		{"damaged first key", "VOQALIZE_BRAIN_PUBKEYS", strings.Replace(good, "MII", "M!!", 1) + good},
		{"private key", "VOQALIZE_BRAIN_PUBKEYS", string(keys().PrivatePEM)},
		{"EC key", "VOQALIZE_BRAIN_PUBKEYS", string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setEnv(t, map[string]string{tc.key: tc.value})
			_, err := ConfigFromEnv()
			if err == nil || !strings.Contains(err.Error(), strings.TrimSuffix(tc.key, "_B64")) {
				t.Fatalf("error %v", err)
			}
			if strings.Contains(err.Error(), "secret-ish") {
				t.Fatalf("the error quotes the value: %v", err)
			}
		})
	}
}
