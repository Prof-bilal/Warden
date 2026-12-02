package broker

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
)

// MaxHTTPOutputBytes caps brokered HTTP and command/publish stdout/stderr.
const MaxHTTPOutputBytes int64 = 2 << 20

const redactedToken = "[WARDEN_REDACTED]"

// ScrubBytes replaces supported literal and encoded variants of secrets
// (length >= 6) with [WARDEN_REDACTED], returning the scrubbed bytes and count.
func ScrubBytes(data []byte, secrets []string) ([]byte, int) {
	return scrubBytesMinLen(data, secrets, 6)
}

// ReadAndScrub reads up to maxBytes from r, truncating if r exceeds maxBytes,
// and scrubs secrets of length >= 6 bytes.
func ReadAndScrub(r io.Reader, secrets []string, maxBytes int64) (out []byte, redactions int, truncated bool, err error) {
	if maxBytes <= 0 {
		return nil, 0, false, fmt.Errorf("maxBytes must be positive")
	}
	buf, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, 0, false, err
	}
	if int64(len(buf)) > maxBytes {
		buf = buf[:maxBytes]
		truncated = true
	}
	scrubbed, count := ScrubBytes(buf, secrets)
	return scrubbed, count, truncated, nil
}

func scrubBytesMinLen(data []byte, secrets []string, minLen int) ([]byte, int) {
	variants := buildSecretVariants(secrets, minLen)
	if len(variants) == 0 || len(data) == 0 {
		return data, 0
	}
	src := string(data)
	var b strings.Builder
	b.Grow(len(src))
	count := 0
	for i := 0; i < len(src); {
		matched := ""
		for _, v := range variants {
			if len(v) <= len(src)-i && src[i:i+len(v)] == v {
				matched = v
				break
			}
		}
		if matched != "" {
			b.WriteString(redactedToken)
			i += len(matched)
			count++
			continue
		}
		b.WriteByte(src[i])
		i++
	}
	if count == 0 {
		return data, 0
	}
	return []byte(b.String()), count
}

func buildSecretVariants(secrets []string, minLen int) []string {
	seen := make(map[string]struct{})
	add := func(v string) {
		if v == "" || v == redactedToken {
			return
		}
		seen[v] = struct{}{}
	}

	b64Encodings := []struct {
		full *base64.Encoding
		raw  *base64.Encoding
	}{
		{base64.StdEncoding, base64.RawStdEncoding},
		{base64.URLEncoding, base64.RawURLEncoding},
	}

	for _, secret := range secrets {
		if len(secret) < minLen {
			continue
		}
		add(secret)
		add(url.QueryEscape(secret))
		if jb, err := json.Marshal(secret); err == nil && len(jb) >= 2 {
			add(string(jb[1 : len(jb)-1]))
		}
		raw := []byte(secret)
		hexLower := hex.EncodeToString(raw)
		add(hexLower)
		add(strings.ToUpper(hexLower))

		for _, enc := range b64Encodings {
			add(enc.full.EncodeToString(raw))
			add(enc.raw.EncodeToString(raw))
			if len(raw) >= 6 {
				for _, spec := range []struct {
					prefixLen   int
					prefixChars int
				}{
					{1, 2},
					{2, 3},
				} {
					padded := make([]byte, spec.prefixLen+len(raw))
					copy(padded[spec.prefixLen:], raw)
					encoded := enc.raw.EncodeToString(padded)
					stableEnd := ((spec.prefixLen + len(raw)) * 8) / 6
					if stableEnd > spec.prefixChars && stableEnd <= len(encoded) {
						sub := encoded[spec.prefixChars:stableEnd]
						if len(sub) >= 6 {
							add(sub)
						}
					}
				}
			}
		}
	}

	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i] < out[j]
	})
	return out
}
