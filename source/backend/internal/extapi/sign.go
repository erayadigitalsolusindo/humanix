// Package extapi: REST API eksternal ber-HMAC (/api/ext/v1) untuk aplikasi lain (mis. SIMRS Khanza)
// dan pengelolaan kredensialnya (/api/v1/api-clients). Skema tanda tangan sama dengan ARUS API.
package extapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
)

// CanonicalQuery: parameter diurutkan menurut nama lalu nilai, tiap nama & nilai di-QueryEscape (spasi = +).
func CanonicalQuery(raw string) string {
	vals, _ := url.ParseQuery(raw)
	type kv struct{ k, v string }
	pairs := make([]kv, 0, len(vals))
	for k, vs := range vals {
		for _, v := range vs {
			pairs = append(pairs, kv{k, v})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].k != pairs[j].k {
			return pairs[i].k < pairs[j].k
		}
		return pairs[i].v < pairs[j].v
	})
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = url.QueryEscape(p.k) + "=" + url.QueryEscape(p.v)
	}
	return strings.Join(out, "&")
}

// StringToSign menyusun 7 baris kanonik tanpa newline di akhir.
func StringToSign(method, path, query, ts, nonce string, body []byte) string {
	h := sha256.Sum256(body)
	return strings.Join([]string{"HMAC-SHA256", strings.ToUpper(method), path, query, ts, nonce, hex.EncodeToString(h[:])}, "\n")
}

// Sign = hex(HMAC-SHA256(secret, string-to-sign)).
func Sign(secret, stringToSign string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(stringToSign))
	return hex.EncodeToString(m.Sum(nil))
}
