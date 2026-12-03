package web

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
)

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func loggedClient(t *testing.T, base string) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.PostForm(base+"/login", url.Values{"username": {"admin"}, "password": {"pw"}})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login status = %d", resp.StatusCode)
	}
	return client
}

func TestHostDetailPage(t *testing.T) {
	ts := newTestServer(t)
	client := loggedClient(t, ts.URL)
	resp, err := client.Get(ts.URL + "/hosts/web-01")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "主机 web-01") {
		t.Fatalf("body missing host title: %s", body[:min(200, len(body))])
	}
}

func TestExport(t *testing.T) {
	ts := newTestServer(t)
	client := loggedClient(t, ts.URL)

	resp, err := client.Get(ts.URL + "/runs/rpt_demo_critical/export?fmt=md")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("md export status = %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "rpt_demo_critical.md") {
		t.Fatalf("content-disposition = %q", resp.Header.Get("Content-Disposition"))
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "# 巡检报告 rpt_demo_critical") {
		t.Fatalf("markdown body = %q", body[:min(120, len(body))])
	}

	bad, err := client.Get(ts.URL + "/runs/rpt_demo_critical/export?fmt=pdf")
	if err != nil {
		t.Fatal(err)
	}
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("unsupported format status = %d", bad.StatusCode)
	}
}

func TestAPIRequiresAuth(t *testing.T) {
	ts := newTestServer(t)
	resp, err := ts.Client().Get(ts.URL + "/api/v1/hosts")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth api status = %d", resp.StatusCode)
	}
}

func TestAPIHosts(t *testing.T) {
	ts := newTestServer(t)
	client := loggedClient(t, ts.URL)
	resp, err := client.Get(ts.URL + "/api/v1/hosts")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("api status = %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("content-type = %q", resp.Header.Get("Content-Type"))
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "web-01") {
		t.Fatalf("api body = %s", body)
	}
}
