// Package isapi is a minimal client for Hikvision's ISAPI (XML over HTTP with digest authentication), as spoken by NVRs and IP cameras.
//
// Every request is serialised through one mutex: NVRs are small embedded boxes, and OpenTofu would otherwise send up to ten requests in parallel.
package isapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/beevik/etree"
	"github.com/icholy/digest"
)

// Client talks to one device.
type Client struct {
	base      string
	password  string
	userAgent string
	http      *http.Client
	mu        sync.Mutex
	// authFailed is set after a login is rejected by an activated device. Every later request fails fast: Hikvision locks the account (and the client IP) after a handful of failures, and a plan would otherwise send one failing request per resource.
	authFailed atomic.Bool
}

// Config holds the connection settings.
type Config struct {
	Endpoint  string // e.g. http://192.168.1.64
	Username  string
	Password  string
	Timeout   time.Duration
	Insecure  bool   // skip TLS verification (self-signed device certificates)
	UserAgent string // sent on every request
}

// New returns a client. It does not contact the device.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(cfg.Endpoint, "/"))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid endpoint %q: want e.g. http://192.168.1.64", cfg.Endpoint)
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.TLSClientConfig = &tls.Config{InsecureSkipVerify: cfg.Insecure} //nolint:gosec // opt-in, devices ship self-signed certs
	return &Client{
		base:      u.String(),
		password:  cfg.Password,
		userAgent: cfg.UserAgent,
		http: &http.Client{
			Timeout:   cfg.Timeout,
			Transport: &digest.Transport{Username: cfg.Username, Password: cfg.Password, Transport: base},
		},
	}, nil
}

// ResponseStatus is the body ISAPI returns for writes and for errors.
type ResponseStatus struct {
	XMLName       xml.Name `xml:"ResponseStatus"`
	RequestURL    string   `xml:"requestURL"`
	StatusCode    int      `xml:"statusCode"`
	StatusString  string   `xml:"statusString"`
	SubStatusCode string   `xml:"subStatusCode"`
	ID            string   `xml:"id"`
}

// ISAPI statusCode values (ISAPI core protocol spec).
const (
	StatusOK               = 1
	StatusInvalidOperation = 4
	StatusRebootRequired   = 7
)

// Error is a failed request.
type Error struct {
	Method, Path string
	HTTPStatus   int
	Status       *ResponseStatus // nil if the body was not a ResponseStatus
	Body         string          // first bytes of the body when Status is nil
	NotActivated bool            // the device has no admin password yet
}

func (e *Error) Error() string {
	if e.NotActivated {
		return fmt.Sprintf("%s %s: the device is not activated (factory state); apply hikvision_activation first", e.Method, e.Path)
	}
	if e.Status != nil {
		return fmt.Sprintf("%s %s: HTTP %d, ISAPI status %d %q (%s)", e.Method, e.Path, e.HTTPStatus,
			e.Status.StatusCode, e.Status.StatusString, e.Status.SubStatusCode)
	}
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.HTTPStatus, e.Body)
}

// IsNotActivated reports whether err means the device is in factory state.
func IsNotActivated(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.NotActivated
}

// IsInvalidOperation reports ISAPI status 4 (notSupport, invalidOperation, ...); for a channel's document it means the channel is not on the device.
func IsInvalidOperation(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status != nil && e.Status.StatusCode == StatusInvalidOperation
}

// ErrAuth is returned for every request after the device rejected the login.
var ErrAuth = errors.New("the device rejected the username/password; not sending more requests " +
	"to avoid locking the account (check the password, wait ~30 min if it is locked)")

// Result describes a successful write.
type Result struct {
	RebootRequired bool
	ID             string // set by some POSTs that create an object
}

// Read retries: NVRs drop connections when busy or rebooting. Only GETs are retried, only on transport errors (never on an HTTP status), so writes are never repeated and a rejected login is never re-sent.
var (
	getAttempts = 3
	retryDelay  = time.Second
)

// send performs one request under the device mutex, retrying GETs on transport errors.
func (c *Client) send(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	attempts := 1
	if method == http.MethodGet {
		attempts = getAttempts
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return 0, nil, ctx.Err()
			case <-time.After(retryDelay * time.Duration(i)):
			}
		}
		code, b, err := c.sendOnce(ctx, method, path, body)
		if err == nil {
			return code, b, nil
		}
		lastErr = err
	}
	return 0, nil, lastErr
}

func (c *Client) sendOnce(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body) // NewRequest sets GetBody, so the digest retry can replay it
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/xml; charset=UTF-8")
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: reading body: %w", method, path, err)
	}
	return resp.StatusCode, b, nil
}

// doRaw sends a request without the authentication bookkeeping; used for the unauthenticated activation endpoints. Non-2xx answers become an *Error.
func (c *Client) doRaw(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	code, b, err := c.send(ctx, method, path, body)
	if err != nil {
		return code, b, err
	}
	if code >= 300 {
		return code, b, newError(method, path, code, b)
	}
	return code, b, nil
}

// do sends an authenticated request. A 401/403 is classified: an unactivated device answers everything with 403, which is reported as NotActivated; a 401 from an activated device is a real login failure and trips authFailed.
func (c *Client) do(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if c.authFailed.Load() {
		return 0, nil, fmt.Errorf("%s %s: %w", method, path, ErrAuth)
	}
	code, b, err := c.send(ctx, method, path, body)
	if err != nil {
		return code, b, err
	}
	if code < 300 {
		return code, b, nil
	}
	e := newError(method, path, code, b)
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		activated, aerr := c.ActivationStatus(ctx)
		switch {
		case aerr == nil && !activated:
			e.NotActivated = true
		case aerr == nil && code == http.StatusUnauthorized:
			c.authFailed.Store(true)
			return code, b, fmt.Errorf("%s %s: %w", method, path, ErrAuth)
		}
		// 403 on an activated device: a real "forbidden" (e.g. an unsupported operation); report it as is.
	}
	return code, b, e
}

func newError(method, path string, code int, body []byte) *Error {
	e := &Error{Method: method, Path: path, HTTPStatus: code}
	var rs ResponseStatus
	if xml.Unmarshal(body, &rs) == nil && rs.StatusCode != 0 {
		e.Status = &rs
	} else {
		s := strings.TrimSpace(string(body))
		if len(s) > 300 {
			s = s[:300] + "…"
		}
		e.Body = s
	}
	return e
}

// Get fetches an XML document.
func (c *Client) Get(ctx context.Context, path string) (*etree.Document, error) {
	_, b, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(b); err != nil {
		return nil, fmt.Errorf("GET %s: parsing XML: %w", path, err)
	}
	if doc.Root() == nil {
		return nil, fmt.Errorf("GET %s: empty document", path)
	}
	return doc, nil
}

// Put writes a document back.
func (c *Client) Put(ctx context.Context, path string, doc *etree.Document) (Result, error) {
	return c.write(ctx, http.MethodPut, path, doc)
}

// Post sends a document (used to create objects).
func (c *Client) Post(ctx context.Context, path string, doc *etree.Document) (Result, error) {
	return c.write(ctx, http.MethodPost, path, doc)
}

// Delete removes an object.
func (c *Client) Delete(ctx context.Context, path string) (Result, error) {
	return c.write(ctx, http.MethodDelete, path, nil)
}

func (c *Client) write(ctx context.Context, method, path string, doc *etree.Document) (Result, error) {
	var body []byte
	if doc != nil {
		var err error
		if body, err = doc.WriteToBytes(); err != nil {
			return Result{}, err
		}
	}
	code, b, err := c.do(ctx, method, path, body)
	if err != nil {
		return Result{}, err
	}
	return parseResult(method, path, code, b)
}

// checkStatus validates a write's ResponseStatus body.
func checkStatus(method, path string, code int, b []byte) error {
	_, err := parseResult(method, path, code, b)
	return err
}

func parseResult(method, path string, code int, b []byte) (Result, error) {
	// A 2xx can still carry a failure status in the body.
	var rs ResponseStatus
	if xml.Unmarshal(b, &rs) != nil || rs.StatusCode == 0 {
		return Result{}, nil // some firmware answers writes with an empty body
	}
	switch rs.StatusCode {
	case StatusOK:
		return Result{ID: rs.ID}, nil
	case StatusRebootRequired:
		return Result{RebootRequired: true, ID: rs.ID}, nil
	default:
		return Result{}, &Error{Method: method, Path: path, HTTPStatus: code, Status: &rs}
	}
}
