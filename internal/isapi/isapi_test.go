package isapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
)

const ezviz = `<?xml version="1.0" encoding="UTF-8" ?>
<EZVIZ version="1.0" xmlns="http://www.hikvision.com/ver20/XMLSchema">
<enabled>true</enabled>
<serverAddress>
<addressingFormatType>hostname</addressingFormatType>
<hostName>litedev.example</hostName>
</serverAddress>
<unknownFutureElement>keep me</unknownFutureElement>
</EZVIZ>`

func parse(t *testing.T, s string) *etree.Element {
	t.Helper()
	d := etree.NewDocument()
	if err := d.ReadFromString(s); err != nil {
		t.Fatal(err)
	}
	return d.Root()
}

func TestPathsIgnoreDefaultNamespace(t *testing.T) {
	root := parse(t, ezviz)
	if v, ok := Text(root, "serverAddress/hostName"); !ok || v != "litedev.example" {
		t.Fatalf("got %q %v", v, ok)
	}
	if _, ok := Text(root, "serverAddress/missing"); ok {
		t.Fatal("missing element reported present")
	}
}

func TestSetTextCreatesAndPreserves(t *testing.T) {
	root := parse(t, ezviz)
	SetText(root, "serverAddress/hostName", "other.example")
	SetText(root, "new/nested", "x")
	if v, _ := Text(root, "serverAddress/hostName"); v != "other.example" {
		t.Fatal(v)
	}
	if v, _ := Text(root, "new/nested"); v != "x" {
		t.Fatal(v)
	}
	if v, _ := Text(root, "unknownFutureElement"); v != "keep me" {
		t.Fatal("unmodelled element lost")
	}
}

const blocks = `<Track><S><A><Mode>CMR</Mode></A><A><Mode>CMR</Mode></A><A><Mode>MOTION</Mode></A></S></Track>`

func TestTextAllReportsDisagreement(t *testing.T) {
	root := parse(t, blocks)
	if v, _ := TextAll(root, "S/A/Mode"); v != "CMR|MOTION" {
		t.Fatalf("got %q", v)
	}
	if err := SetTextAll(root, "S/A/Mode", "CMR"); err != nil {
		t.Fatal(err)
	}
	if v, _ := TextAll(root, "S/A/Mode"); v != "CMR" {
		t.Fatalf("got %q", v)
	}
	if err := SetTextAll(root, "S/A/Nope", "x"); err == nil {
		t.Fatal("want error for missing repeated element")
	}
}

func TestWriteStatusHandling(t *testing.T) {
	cases := map[string]struct {
		code    int
		body    string
		wantErr string
		reboot  bool
	}{
		"ok":     {200, `<ResponseStatus><statusCode>1</statusCode><statusString>OK</statusString></ResponseStatus>`, "", false},
		"reboot": {200, `<ResponseStatus><statusCode>7</statusCode><statusString>Reboot Required</statusString></ResponseStatus>`, "", true},
		"failure in 200": {200, `<ResponseStatus><statusCode>6</statusCode><statusString>Invalid Content</statusString><subStatusCode>badParameters</subStatusCode></ResponseStatus>`,
			"badParameters", false},
		"http 403": {403, `<ResponseStatus><statusCode>4</statusCode><statusString>Invalid Operation</statusString><subStatusCode>notSupport</subStatusCode></ResponseStatus>`,
			"notSupport", false},
		"empty body": {200, ``, "", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c, err := New(Config{Endpoint: srv.URL, Username: "u", Password: "p"})
			if err != nil {
				t.Fatal(err)
			}
			doc := etree.NewDocument()
			doc.CreateElement("X")
			res, err := c.Put(context.Background(), "/ISAPI/x", doc)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
			if res.RebootRequired != tc.reboot {
				t.Fatalf("reboot = %v", res.RebootRequired)
			}
		})
	}
}

func TestGetRetriesTransportErrorsButNotWrites(t *testing.T) {
	retryDelay = time.Millisecond
	var gets, puts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets++
			if gets < 3 { // drop the connection twice
				hj, _ := w.(http.Hijacker)
				c, _, _ := hj.Hijack()
				_ = c.Close()
				return
			}
			if got := r.Header.Get("User-Agent"); got != "terraform-provider-hikvision/test" {
				t.Errorf("User-Agent = %q", got)
			}
			_, _ = w.Write([]byte(`<X><ok>yes</ok></X>`))
			return
		}
		puts++
		hj, _ := w.(http.Hijacker)
		c, _, _ := hj.Hijack()
		_ = c.Close()
	}))
	defer srv.Close()
	c, _ := New(Config{Endpoint: srv.URL, Username: "u", Password: "p", UserAgent: "terraform-provider-hikvision/test"})
	doc, err := c.Get(context.Background(), "/ISAPI/x")
	if err != nil || gets != 3 {
		t.Fatalf("GET: err=%v gets=%d", err, gets)
	}
	if v, _ := Text(doc.Root(), "ok"); v != "yes" {
		t.Fatal(v)
	}
	d := etree.NewDocument()
	d.CreateElement("X")
	if _, err := c.Put(context.Background(), "/ISAPI/x", d); err == nil || puts != 1 {
		t.Fatalf("PUT must not be retried: err=%v puts=%d", err, puts)
	}
}
