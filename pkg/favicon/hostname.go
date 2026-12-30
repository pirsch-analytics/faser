package favicon

import (
	"net/url"
	"strings"
)

const maxHostnameLength = 253

func getHostname(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.ParseRequestURI(rawURL)

	if err != nil || u.Host == "" {
		if strings.Contains(rawURL, "://") {
			return ""
		}

		rawURL = "http://" + rawURL
		u, err = url.ParseRequestURI(rawURL)

		if err != nil {
			return ""
		}
	}

	hostname := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")

	if !isValidHostname(hostname) {
		return ""
	}

	return hostname
}

// isValidHostname makes sure the hostname is safe to use as a directory name and to look up.
func isValidHostname(hostname string) bool {
	if hostname == "" || len(hostname) > maxHostnameLength {
		return false
	}

	for _, label := range strings.Split(hostname, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}

		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}

	return true
}
