package host

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ConfigFromEnv reads the environment CONTRACT.md lists. It first decodes every
// NAME_B64 into NAME in the process's own environment (and removes NAME_B64),
// so a brain's own variables arrive the same way; a decoded value holding a NUL,
// which no environment can carry, is refused, where the shell would drop the NUL.
// A value that is set but
// unusable is an error: a server that started without it would refuse calls
// one by one instead. Errors never quote a value.
func ConfigFromEnv() (Config, error) {
	if err := decodeB64Env(); err != nil {
		return Config{}, err
	}
	cfg := Config{
		GitSHA:          envOr("VOQALIZE_GIT_SHA", defaultGitSHA),
		AllowUnverified: os.Getenv("VOQALIZE_ALLOW_UNVERIFIED") == "1",
		GeminiAPIKey:    os.Getenv("GEMINI_API_KEY"),
		OpenAIAPIKey:    os.Getenv("OPENAI_API_KEY"),
		GeminiBaseURL:   os.Getenv("GEMINI_BASE_URL"),
		OpenAIBaseURL:   os.Getenv("OPENAI_BASE_URL"),
		DrainTimeout:    defaultDrainTimeout,
		CloseGrace:      defaultCloseGrace,
	}
	port, err := strconv.ParseUint(envOr("PORT", "8080"), 10, 16)
	if err != nil {
		return Config{}, errors.New("host: PORT is not a port number")
	}
	cfg.Addr = ":" + strconv.FormatUint(port, 10)
	if v := os.Getenv("BRAINS_DRAIN_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return Config{}, errors.New("host: BRAINS_DRAIN_TIMEOUT is not a positive Go duration (such as 60m)")
		}
		cfg.DrainTimeout = d
	}
	if cfg.PublicKeys, err = splitPEMBundle(os.Getenv("VOQALIZE_BRAIN_PUBKEYS")); err != nil {
		return Config{}, fmt.Errorf("host: VOQALIZE_BRAIN_PUBKEYS: %w", err)
	}
	return cfg, nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

var b64Name = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)_B64$`)

// decodeB64Env is demos/docker-entrypoint.sh: Docker's env files hold one line
// per value, so a multi-line secret is shipped as NAME_B64. Like the shell's
// $(...), it drops the value's trailing newlines.
func decodeB64Env() error {
	for _, kv := range os.Environ() {
		full, _, _ := strings.Cut(kv, "=")
		m := b64Name.FindStringSubmatch(full)
		if m == nil {
			continue
		}
		encoded := os.Getenv(full) // now: X_B64_B64 may just have set X_B64
		raw, err := decodeB64(encoded)
		if err != nil {
			return fmt.Errorf("host: %s is not base64", full)
		}
		value := strings.TrimRight(string(raw), "\n")
		if err := os.Setenv(m[1], value); err != nil {
			return fmt.Errorf("host: %s does not decode to an environment value", full)
		}
		if err := os.Unsetenv(full); err != nil {
			return fmt.Errorf("host: unset %s: %w", full, err)
		}
		slog.Info("host: decoded an environment variable", "from", full, "to", m[1], "bytes", len(value))
	}
	return nil
}

// decodeB64 is `base64 -d`: newlines are skipped, nothing else is (a carriage
// return is an error, where Go's decoder skips it), and padding may end one part
// of several joined together.
func decodeB64(encoded string) ([]byte, error) {
	encoded = strings.ReplaceAll(encoded, "\n", "")
	if strings.Contains(encoded, "\r") {
		return nil, errors.New("carriage return")
	}
	var out []byte
	for len(encoded) > 0 {
		end := len(encoded)
		if pad := strings.IndexByte(encoded, '='); pad >= 0 {
			end = min(end, (pad/4+1)*4)
		}
		part, err := base64.StdEncoding.DecodeString(encoded[:end])
		if err != nil {
			return nil, err
		}
		out, encoded = append(out, part...), encoded[end:]
	}
	return out, nil
}

// checkPublicKeys is splitPEMBundle for each of the keys of a Config, so that
// none reaches the SDK that it would silently skip or half read.
func checkPublicKeys(given []string) ([]string, error) {
	keys := []string{}
	for i, text := range given {
		split, err := splitPEMBundle(text)
		if err == nil && split == nil {
			err = errors.New("blank")
		}
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", i+1, err)
		}
		keys = append(keys, split...)
	}
	return keys, nil
}

// splitPEMBundle splits concatenated public keys into one PEM each. Blank gives
// nil, the SDK's embedded keys. Every key must load: a damaged one would only
// show as calls closed with 4000, after a deploy that looked healthy.
func splitPEMBundle(bundle string) ([]string, error) {
	if strings.TrimSpace(bundle) == "" {
		return nil, nil
	}
	var keys []string
	for rest := []byte(bundle); ; {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			break
		}
		if err := checkPublicKey(block); err != nil {
			return nil, fmt.Errorf("key %d: %w", len(keys)+1, err)
		}
		keys = append(keys, string(pem.EncodeToMemory(&pem.Block{Type: block.Type, Bytes: block.Bytes})))
	}
	// pem.Decode steps over a block it cannot read, without saying so.
	if begun := strings.Count(bundle, "-----BEGIN "); begun != len(keys) || begun == 0 {
		return nil, fmt.Errorf("%d PEM blocks begin and %d are readable", begun, len(keys))
	}
	return keys, nil
}

func checkPublicKey(block *pem.Block) error {
	var key any
	var err error
	switch block.Type {
	case "PUBLIC KEY":
		key, err = x509.ParsePKIXPublicKey(block.Bytes)
	case "RSA PUBLIC KEY":
		key, err = x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return errors.New("not a public key")
	}
	if err != nil {
		return errors.New("does not parse")
	}
	if rk, ok := key.(*rsa.PublicKey); !ok || rk.N.BitLen() < 1024 { // Go verifies with no less
		return errors.New("not an RSA key of 1024 bits or more")
	}
	return nil
}
