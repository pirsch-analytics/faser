package favicon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/emvi/logbuch"
	"github.com/pirsch-analytics/faser/pkg/server"
	"golang.org/x/net/html"
)

const (
	userAgent       = "Mozilla/5.0 (compatible; Faser/1.0; +https://github.com/pirsch-analytics/faser)"
	maxIndexSize    = 2 << 20 // 2 MB
	maxIconSize     = 1 << 20 // 1 MB
	requestTimeout  = 4 * time.Second
	maxRedirects    = 10
	cacheDirPerm    = 0755
	cacheFilePerm   = 0644
	defaultIconPath = "/favicon.ico"
)

var (
	errForbiddenIP = errors.New("connection to private or reserved IP address not allowed")

	httpClient = newHTTPClient(false)
)

// newHTTPClient creates a client that refuses to connect to private, loopback, and otherwise reserved addresses to prevent SSRF.
func newHTTPClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{
		Timeout: requestTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			if allowPrivate {
				return nil
			}

			host, _, err := net.SplitHostPort(address)

			if err != nil {
				return err
			}

			ip := net.ParseIP(host)

			if ip == nil || !isPublicIP(ip) {
				return errForbiddenIP
			}

			return nil
		},
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   requestTimeout,
		ResponseHeaderTimeout: requestTimeout,
		MaxIdleConns:          100,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   requestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}

			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("unsupported redirect scheme: %s", req.URL.Scheme)
			}

			return nil
		},
	}
}

func isPublicIP(ip net.IP) bool {
	return !(ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		isSharedAddressSpace(ip))
}

// isSharedAddressSpace checks for carrier-grade NAT addresses (100.64.0.0/10).
func isSharedAddressSpace(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 100 && ip4[1]&0xc0 == 64
}

func downloadFavicon(ctx context.Context, hostname string) string {
	// lookup index.html (or whatever html is served) first
	iconURL, err := lookupIndex(ctx, hostname)

	if err != nil {
		logbuch.Debug("Error loading index to look up favicon", logbuch.Fields{
			"err":      err,
			"hostname": hostname,
		})
	}

	if iconURL != "" {
		filename, err := downloadIcon(ctx, iconURL, hostname)

		if err == nil {
			return filename
		}

		logbuch.Debug("Error downloading favicon from link", logbuch.Fields{
			"err":      err,
			"hostname": hostname,
			"url":      iconURL,
		})
	}

	// fallback to favicon.ico
	for _, scheme := range []string{"https", "http"} {
		filename, err := downloadIcon(ctx, scheme+"://"+hostname+defaultIconPath, hostname)

		if err == nil {
			return filename
		}

		logbuch.Debug("Error downloading favicon.ico", logbuch.Fields{
			"err":      err,
			"hostname": hostname,
			"scheme":   scheme,
		})
	}

	return ""
}

// lookupIndex loads the index page for given hostname and returns the absolute URL of the largest icon found.
func lookupIndex(ctx context.Context, hostname string) (string, error) {
	var resp *http.Response
	var err error

	for _, scheme := range []string{"https", "http"} {
		resp, err = get(ctx, scheme+"://"+hostname, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")

		if err == nil {
			break
		}
	}

	if err != nil {
		return "", err
	}

	defer resp.Body.Close()
	doc, err := html.Parse(io.LimitReader(resp.Body, maxIndexSize))

	if err != nil {
		return "", err
	}

	head := findHeadNode(doc)

	if head == nil {
		return "", errors.New("error finding head node")
	}

	icons := findLinkIconNodes(head)

	if len(icons) == 0 {
		return "", errors.New("error finding link nodes")
	}

	href := strings.TrimSpace(getHref(findLargestIconNode(icons)))

	if href == "" {
		return "", errors.New("error finding href attribute")
	}

	// relative links must be resolved against the final URL (after redirects) and <base> if present
	baseURL := resp.Request.URL

	if base := findBaseHref(head); base != "" {
		if u, err := baseURL.Parse(base); err == nil {
			baseURL = u
		}
	}

	iconURL, err := baseURL.Parse(href)

	if err != nil {
		return "", err
	}

	if iconURL.Scheme != "http" && iconURL.Scheme != "https" {
		return "", fmt.Errorf("unsupported icon URL scheme: %s", iconURL.Scheme)
	}

	return iconURL.String(), nil
}

func get(ctx context.Context, rawURL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)

	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	resp, err := httpClient.Do(req)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	return resp, nil
}

func findHeadNode(node *html.Node) *html.Node {
	if node.Type == html.ElementNode && node.Data == "head" {
		return node
	}

	for c := node.FirstChild; c != nil; c = c.NextSibling {
		if n := findHeadNode(c); n != nil {
			return n
		}
	}

	return nil
}

func findBaseHref(headNode *html.Node) string {
	for c := headNode.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "base" {
			return strings.TrimSpace(getHref(c))
		}
	}

	return ""
}

func findLinkIconNodes(headNode *html.Node) []html.Node {
	nodes := make([]html.Node, 0)

	for c := headNode.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "link" && hasRelAttribute(c) {
			nodes = append(nodes, *c)
		}
	}

	return nodes
}

func hasRelAttribute(node *html.Node) bool {
	for _, attr := range node.Attr {
		if strings.ToLower(attr.Key) == "rel" {
			for _, val := range strings.Fields(strings.ToLower(attr.Val)) {
				if val == "icon" || val == "apple-touch-icon" || val == "apple-touch-icon-precomposed" {
					return true
				}
			}
		}
	}

	return false
}

func findLargestIconNode(nodes []html.Node) *html.Node {
	width := -1
	var largest *html.Node

	for i := range nodes {
		w := getSizesWidth(&nodes[i])

		if w >= width {
			width = w
			largest = &nodes[i]
		}
	}

	return largest
}

func getSizesWidth(node *html.Node) int {
	for _, attr := range node.Attr {
		if strings.ToLower(attr.Key) == "sizes" && attr.Val != "" {
			sizes := strings.Fields(strings.ToLower(attr.Val))

			if len(sizes) > 0 {
				dimension := strings.Split(sizes[len(sizes)-1], "x")

				if len(dimension) == 2 {
					width, err := strconv.Atoi(dimension[0])

					if err != nil {
						return 0
					}

					return width
				}
			}

			return 0
		}
	}

	return 0
}

func getHref(node *html.Node) string {
	if node == nil {
		return ""
	}

	for _, attr := range node.Attr {
		if strings.ToLower(attr.Key) == "href" {
			return attr.Val
		}
	}

	return ""
}

func downloadIcon(ctx context.Context, rawURL, hostname string) (string, error) {
	resp, err := get(ctx, rawURL, "image/*,*/*;q=0.8")

	if err != nil {
		return "", err
	}

	defer resp.Body.Close()
	file, err := io.ReadAll(io.LimitReader(resp.Body, maxIconSize+1))

	if err != nil {
		return "", err
	}

	if len(file) > maxIconSize {
		return "", errors.New("icon too large")
	}

	ext := detectIconExt(file)

	if ext == "" {
		return "", fmt.Errorf("unsupported icon content type: %s", resp.Header.Get("Content-Type"))
	}

	dir := filepath.Join(server.Config().Cache.Dir, hostname)

	if err := os.MkdirAll(dir, cacheDirPerm); err != nil {
		return "", err
	}

	filename := "favicon" + ext

	if err := os.WriteFile(filepath.Join(dir, filename), file, cacheFilePerm); err != nil {
		return "", err
	}

	return filename, nil
}

// detectIconExt returns the file extension for the icon based on its content or an empty string if it's not a supported image.
// The extension is not taken from the URL, as it's often missing or wrong and must not be trusted.
func detectIconExt(data []byte) string {
	if len(data) >= 4 && data[0] == 0 && data[1] == 0 && (data[2] == 1 || data[2] == 2) && data[3] == 0 {
		return ".ico"
	}

	switch http.DetectContentType(data) {
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/x-icon", "image/vnd.microsoft.icon":
		return ".ico"
	case "image/bmp":
		return ".bmp"
	}

	if isSVG(data) {
		return ".svg"
	}

	return ""
}

func isSVG(data []byte) bool {
	n := min(len(data), 1024)
	start := strings.ToLower(string(data[:n]))
	return strings.Contains(start, "<svg")
}
