package core

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"syscall"
)

type headers map[string]string

func noRedirect(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
func credentials(c M) headers {
	if key := str(c, "key"); key != "" {
		return headers{"X-Api-Key": key}
	}
	if user := str(c, "username"); user != "" {
		return headers{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+str(c, "password")))}
	}
	return headers{}
}
func sameOrigin(base, value string) string {
	from, e := webURL(base)
	if e != nil || value == "" {
		return ""
	}
	dest, e := from.Parse(value)
	if e != nil || dest.User != nil || dest.Scheme != from.Scheme || !strings.EqualFold(dest.Host, from.Host) {
		return ""
	}
	dest.Fragment = ""
	return dest.String()
}

// Transport errors often include a complete URL with credentials or API keys.
// Only report the failure category, never the original error text.
func connectionFailure(err error) error {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var network net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return bad("Connexion interrompue avant la fin de la requête.")
	case errors.As(err, &cert):
		return bad("Certificat HTTPS non valide pour cette adresse. Vérifiez le nom du serveur, la date et le certificat.")
	case errors.As(err, &dns):
		return bad("Le nom du serveur ne peut pas être résolu. Vérifiez son adresse et le DNS.")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return bad("Délai de réponse dépassé. Le serveur n’a pas répondu à temps.")
	case errors.Is(err, syscall.ECONNREFUSED):
		return bad("Connexion refusée. Vérifiez que le service est démarré et que le port est correct.")
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.EOF):
		return bad("Connexion fermée par le serveur avant la réponse.")
	default:
		return bad("Serveur inaccessible. Vérifiez le réseau, le certificat et le port.")
	}
}

func httpUserAgent() string {
	return first(os.Getenv("USER_AGENT"), "Lectivane/1.0 (personal library)")
}

func httpRequest(ctx context.Context, client *http.Client, method, uri string, h headers, body io.Reader) (*http.Response, error) {
	return requestStatus(ctx, client, method, uri, h, body, false)
}
func requestStatus(ctx context.Context, client *http.Client, method, uri string, h headers, body io.Reader, conditional bool) (*http.Response, error) {
	if _, e := webURL(uri); e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, method, uri, body)
	if e != nil {
		return nil, invalid
	}
	req.Header.Set("User-Agent", httpUserAgent())
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, connectionFailure(e)
	}
	if conditional && res.StatusCode == http.StatusNotModified {
		return res, nil
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		_ = res.Body.Close()
		return nil, fail{502, fmt.Sprintf("HTTP %d", res.StatusCode)}
	}
	return res, nil
}
func readLimited(in io.Reader, n int64) ([]byte, error) {
	data, e := io.ReadAll(io.LimitReader(in, n+1))
	if e != nil || int64(len(data)) > n {
		return nil, bad("Réponse incomplète ou trop volumineuse.")
	}
	return data, nil
}
func request(ctx context.Context, cl *http.Client, uri string, h headers, payload any) ([]byte, http.Header, error) {
	method := "GET"
	var body io.Reader
	hs := headers{}
	maps.Copy(hs, h)
	if payload != nil {
		method = "POST"
		switch v := payload.(type) {
		case url.Values:
			hs["Content-Type"] = "application/x-www-form-urlencoded"
			body = strings.NewReader(v.Encode())
		case io.Reader:
			body = v
		default:
			hs["Content-Type"] = "application/json"
			body = strings.NewReader(encoded(v))
		}
	}
	res, err := httpRequest(ctx, cl, method, uri, hs, body)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	data, err := readLimited(res.Body, 12000000)
	return data, res.Header, err
}
func (a *App) fetch(ctx context.Context, uri string, h headers, payload any, dest any) (http.Header, error) {
	data, hdr, err := request(ctx, a.client, uri, h, payload)
	if err != nil {
		return nil, err
	}
	if dest != nil && json.Unmarshal(data, dest) != nil {
		return nil, bad("Réponse JSON invalide. Vérifiez l’adresse de l’API.")
	}
	return hdr, nil
}
func fieldList(list any, k string) []string {
	ss := []string{}
	for _, it := range asList(list) {
		if s := str(obj(it), k); s != "" {
			ss = append(ss, s)
		}
	}
	return ss
}
func head(v any) string {
	for _, s := range stringsOf(v) {
		return s
	}
	return ""
}
