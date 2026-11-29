package x402

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// MaxAllowedOrigins bounds [Connection.AllowedOrigins].
//
// source: app/models/x402/connection.rb:12
const MaxAllowedOrigins = 10

// loopbackHosts are the hosts an http origin may name.
var loopbackHosts = []string{"localhost", "127.0.0.1", "[::1]"}

// hostname matches a DNS host name or an IPv4 address.
var hostname = regexp.MustCompile(`(?i)\A[a-z0-9-]+(\.[a-z0-9-]+)*\z`)

// parsedOrigin is an http(s) URL with a host.
type parsedOrigin struct {
	scheme, host string
	port         int
	u            *url.URL
}

// parseOrigin parses s as an http or https URL with a host, as Ruby's
// URI.parse with URI::HTTP does; false otherwise.
func parseOrigin(s string) (parsedOrigin, bool) {
	u, err := url.Parse(s)
	if err != nil || u.Opaque != "" {
		return parsedOrigin{}, false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return parsedOrigin{}, false
	}
	host := u.Hostname()
	if host == "" {
		return parsedOrigin{}, false
	}
	if strings.Contains(u.Host, "[") {
		host = "[" + host + "]"
	}
	port := 443
	if scheme == "http" {
		port = 80
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			return parsedOrigin{}, false
		}
		port = n
	} else if strings.HasSuffix(u.Host, ":") {
		return parsedOrigin{}, false
	}
	return parsedOrigin{scheme: scheme, host: host, port: port, u: u}, true
}

func (o parsedOrigin) format() string {
	def := 443
	if o.scheme == "http" {
		def = 80
	}
	out := o.scheme + "://" + strings.ToLower(o.host)
	if o.port != def {
		out += ":" + strconv.Itoa(o.port)
	}
	return out
}

// NormalizeOrigin returns the canonical form of a bare web origin: the
// lowercase scheme and host, without the default port. The origin has
// no path (other than "/"), query, fragment or user info, a port in
// 1–65535, and is https unless its host is a loopback. It returns false
// for anything else.
//
// source: app/services/x402/origin.rb:9-15
func NormalizeOrigin(s string) (string, bool) {
	o, ok := parseOrigin(s)
	if !ok {
		return "", false
	}
	u := o.u
	bare := (u.Path == "" || u.Path == "/") && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
		!strings.Contains(s, "#") && u.User == nil
	authority := o.port >= 1 && o.port <= 65535 && (strings.HasPrefix(o.host, "[") || hostname.MatchString(o.host))
	if !bare || !authority {
		return "", false
	}
	if o.scheme != "https" && !slices.Contains(loopbackHosts, strings.ToLower(o.host)) {
		return "", false
	}
	return o.format(), true
}

// OriginOf returns the origin of the URL s, which has no user info;
// false for anything else.
//
// source: app/services/x402/origin.rb:17-23
func OriginOf(s string) (string, bool) {
	o, ok := parseOrigin(s)
	if !ok || o.u.User != nil {
		return "", false
	}
	return o.format(), true
}

// OriginHost returns the authority of an origin: its host and port.
//
// source: app/services/x402/origin.rb:25-27
func OriginHost(origin string) string {
	if _, rest, ok := strings.Cut(origin, "://"); ok {
		return rest
	}
	return origin
}

// NormalizeOrigins returns origins normalized, an origin that does not
// normalize kept as given for validation to report, without repetition.
//
// source: app/models/x402/connection.rb:72-76
func NormalizeOrigins(origins []string) []string {
	out := make([]string, 0, len(origins))
	for _, o := range origins {
		if n, ok := NormalizeOrigin(o); ok {
			o = n
		}
		if !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}
