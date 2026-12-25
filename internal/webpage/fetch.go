package webpage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"

	"github.com/jackt/pset/internal/cleanup"
)

// The limits on what an address may answer with: the old homework's time
// and size.
const (
	fetchTimeout = 20 * time.Second
	maxBytes     = 20 << 20
	maxRedirects = 5
	// minText is how little text is no page: less, and it is an image, a
	// page its scripts would have built, or nothing.
	minText = 40
)

// Page is what an address answered with: a PDF, or a page's text.
type Page struct {
	// Name is what to call it until it is read: a page's own title, or a
	// PDF's file name.
	Name string
	// PDF is the file, when the address gave one.
	PDF []byte
	// Lines is a page's text, when it gave a web page.
	Lines []Line
}

// Address is an address PSet opens, tidied: http or https, with a host and
// no password in it, its #fragment dropped (the same page either way).
func Address(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !opens(u) {
		return "", BadAddress.New().OnField("url")
	}
	u.Fragment, u.RawFragment = "", ""
	u.Host = strings.ToLower(u.Host)
	return u.String(), nil
}

func opens(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}

// Fetcher opens web addresses.
type Fetcher struct {
	// Private lets it open this computer's and private networks' addresses:
	// a test's own server, never the app's.
	Private bool
	// Timeout is how long one page may take in all; 0 is 20 seconds.
	Timeout time.Duration
	// MaxBytes is how much one may answer with; 0 is 20 MB.
	MaxBytes int64
}

var (
	errNotPublic = errors.New("webpage: not a public address")
	errRedirects = errors.New("webpage: too many redirects")
	errScheme    = errors.New("webpage: redirected to an address PSet doesn't open")
)

// client opens one page. Every connection it makes, a redirect's too, is
// checked against the address it is really made to, after the name is looked
// up, so no name and no redirect leads it into the student's own network. It
// goes through no proxy, which would hide that address from the check, and
// keeps no cookies and no connections.
func (f Fetcher) client() *http.Client {
	d := &net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil || (!f.Private && !public(at.Addr())) {
			return errNotPublic
		}
		return nil
	}}
	return &http.Client{
		Transport: &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true, DisableKeepAlives: true},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			switch {
			case len(via) > maxRedirects:
				return errRedirects
			case !opens(req.URL):
				return errScheme
			}
			return nil
		},
	}
}

// reserved are the ranges Go's own checks leave in that are not the public
// internet: "this network", carrier-grade NAT (and Tailscale), protocol
// assignments, benchmarking, the old class E, and the IPv6 ranges that wrap
// an IPv4 address (6to4, Teredo, local NAT64).
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("fec0::/10"), netip.MustParsePrefix("::/96"),
}

// nat64 is the range an IPv6-only network reaches IPv4 through: the last
// four bytes are the address meant.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// public says whether an address is on the public internet.
func public(a netip.Addr) bool {
	a = a.Unmap()
	if nat64.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte(b[12:]))
	}
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// Get opens an address and reads what it answered with. Anything it can't
// use (a refusal, a sign-in page, a page with no text, something that is no
// page) is an error on the url field, never a page with nothing on it.
func (f Fetcher) Get(ctx context.Context, address string) (Page, error) {
	address, err := Address(address)
	if err != nil {
		return Page{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, or(f.Timeout, fetchTimeout))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Page{}, BadAddress.Wrap(err).OnField("url")
	}
	// Some course sites refuse a client that names itself Go's.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/pdf,text/plain;q=0.8")
	resp, err := f.client().Do(req)
	switch {
	case errors.Is(err, errNotPublic):
		return Page{}, NotPublic.Wrap(err).OnField("url")
	case errors.Is(err, errRedirects):
		return Page{}, TooManyRedirects.Wrap(err).OnField("url")
	case err != nil:
		return Page{}, Unreachable.Wrap(err).OnField("url")
	}
	defer cleanup.Close(resp.Body)
	// Sent on to a sign-in page, unless the address asked for already looked
	// like one (cas.example.edu may be a college).
	sentToSignIn := signInAddress(resp.Request.URL) && !signInAddress(req.URL)
	switch {
	case resp.StatusCode == http.StatusUnauthorized, sentToSignIn:
		return Page{}, SignIn.New().OnField("url")
	case resp.StatusCode != http.StatusOK:
		return Page{}, Refused.New("status", strconv.Itoa(resp.StatusCode)).OnField("url")
	}
	most := or(f.MaxBytes, maxBytes)
	// Counted once unpacked, so a small answer can't unpack into a huge one.
	body, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	switch {
	case err != nil:
		return Page{}, CutOff.Wrap(err).OnField("url")
	case int64(len(body)) > most:
		// Refused, not cut: half a page would read as homework taken away.
		return Page{}, TooBig.New("max", strconv.FormatInt(most>>20, 10)+" MB").OnField("url")
	}
	return read(body, resp.Header.Get("Content-Type"), resp.Request.URL)
}

func or[T comparable](v, otherwise T) T {
	var zero T
	if v == zero {
		return otherwise
	}
	return v
}

// read is an answer's body as a page: by what it is (its bytes for a PDF,
// since servers mislabel them), not by where it came from.
func read(body []byte, contentType string, from *url.URL) (Page, error) {
	if bytes.Contains(body[:min(len(body), 1024)], []byte("%PDF-")) {
		name := path.Base(from.Path)
		if name == "." || name == "/" {
			name = from.Host
		}
		return Page{Name: name, PDF: body}, nil
	}
	kind, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		kind, _, _ = strings.Cut(http.DetectContentType(body), ";")
	}
	if kind != "text/html" && kind != "application/xhtml+xml" && kind != "text/plain" {
		return Page{}, NotAPage.New().OnField("url")
	}
	// Old course pages come in old encodings.
	r, err := charset.NewReader(bytes.NewReader(body), contentType)
	if err != nil {
		return Page{}, CutOff.Wrap(err).OnField("url")
	}
	text, err := io.ReadAll(r)
	if err != nil {
		return Page{}, CutOff.Wrap(err).OnField("url")
	}
	p := parsed{}
	if kind == "text/plain" {
		p.lines = plain(string(text))
	} else if p, err = parse(string(text)); err != nil {
		if errors.Is(err, errTooLong) {
			return Page{}, TooBig.New("max", strconv.Itoa(maxText>>20)+" MB of text").OnField("url")
		}
		return Page{}, NotAPage.Wrap(err).OnField("url")
	}
	n := 0
	for _, l := range p.lines {
		n += utf8.RuneCountInString(l.Text)
	}
	switch {
	case p.password && n < signInText:
		return Page{}, SignIn.New().OnField("url")
	case n < minText:
		return Page{}, Empty.New().OnField("url")
	case n > maxText:
		return Page{}, TooBig.New("max", strconv.Itoa(maxText>>20)+" MB of text").OnField("url")
	}
	name := p.title
	if name == "" {
		name = strings.TrimSuffix(from.Host+from.Path, "/")
	}
	return Page{Name: name, Lines: p.lines}, nil
}

// signInText is how little text a page asking for a password holds when the
// password is what it is for; a course page with a sign-in box in its
// corner says more.
const signInText = 1500

var signInWords = regexp.MustCompile(`(?i)(^|[/._-])(login|log-in|logon|signin|sign-in|sso|cas|saml2?|shibboleth|idp|adfs|oauth2?|authorize)([/._-]|$)`)

// signInAddress says whether an address looks like a sign-in page's.
func signInAddress(u *url.URL) bool { return signInWords.MatchString(u.Hostname() + u.Path) }
