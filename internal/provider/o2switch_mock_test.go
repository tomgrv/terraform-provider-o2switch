package provider

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	testingresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// mockO2switch is a small stateful imitation of the UAPI functions used by the
// resources that have no counterpart in terraform-provider-cpanel.
type mockO2switch struct {
	mu             sync.Mutex
	whitelist      []map[string]any
	slowFirewall   bool
	defaultAddress string
	redirecting    bool
	excluded       []string
	certificate    string
	calls          []string
}

func (m *mockO2switch) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()

	_ = r.ParseForm()
	if r.Header.Get("Authorization") != "cpanel user:secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	call := strings.ReplaceAll(strings.TrimPrefix(r.URL.Path, "/execute/"), "/", "::")
	m.calls = append(m.calls, call)

	var data any
	failure := ""
	switch call {
	case "SshWhitelist::list":
		data = map[string]any{"count": len(m.whitelist) / 2, "ip": "198.51.100.1", "list": m.whitelist}
	case "SshWhitelist::add":
		for _, direction := range []string{"in", "out"} {
			m.whitelist = append(m.whitelist, map[string]any{
				"address": r.Form.Get("address"), "port": r.Form.Get("port"),
				"direction": direction, "updateDate": "26/12/2026",
			})
		}
		if m.slowFirewall {
			failure = "La modification a été enregistrée mais n'a pas été prise en compte."
		}
	case "SshWhitelist::remove":
		kept := []map[string]any{}
		for _, entry := range m.whitelist {
			if entry["address"] != r.Form.Get("address") || entry["direction"] != r.Form.Get("direction") {
				kept = append(kept, entry)
			}
		}
		m.whitelist = kept
	case "Email::list_default_address":
		data = []map[string]string{{"domain": "example.fr", "defaultaddress": m.defaultAddress}}
	case "Email::set_default_address":
		switch r.Form.Get("fwdopt") {
		case "fwd":
			m.defaultAddress = r.Form.Get("fwdemail")
		case "fail":
			m.defaultAddress = `":fail: ` + r.Form.Get("failmsgs") + `"`
		case "blackhole":
			m.defaultAddress = ":blackhole:"
		}
	case "DomainInfo::domains_data":
		redirecting := "0"
		if m.redirecting {
			redirecting = "1"
		}
		data = map[string]any{
			"main_domain":    map[string]any{"domain": "example.fr", "is_https_redirecting": redirecting},
			"addon_domains":  []any{},
			"sub_domains":    []any{},
			"parked_domains": []any{},
		}
	case "SSL::toggle_ssl_redirect_for_domains":
		m.redirecting = r.Form.Get("state") == "1"
		data = []string{r.Form.Get("domains")}
	case "SSL::get_autossl_excluded_domains":
		list := []map[string]string{}
		for _, domain := range m.excluded {
			list = append(list, map[string]string{"excluded_domain": domain})
		}
		data = list
	case "SSL::add_autossl_excluded_domains":
		m.excluded = append(m.excluded, r.Form.Get("domains"))
	case "SSL::remove_autossl_excluded_domains":
		m.excluded = nil
	case "SSL::installed_hosts":
		list := []map[string]any{}
		if m.certificate != "" {
			list = append(list, map[string]any{
				"servername": "example.fr", "domains": []string{"example.fr", "www.example.fr"},
				"certificate_text": m.certificate,
			})
		}
		data = list
	case "SSL::install_ssl":
		m.certificate = r.Form.Get("cert")
	case "SSL::delete_ssl":
		m.certificate = ""
	case "SSL::start_autossl_check", "NginxCaching::disable_cache":
		data = map[string]any{"ok": 1}
	case "Quota::get_quota_info":
		data = map[string]any{"megabytes_used": "5.46", "megabyte_limit": "0.00", "inodes_used": 1035, "inode_limit": "0"}
	case "Variables::get_user_information":
		data = map[string]any{"user": "user", "domain": "example.fr", "home": "/home/user", "ip": "192.0.2.1", "plan": "unique"}
	case "DNS::parse_zone":
		encode := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
		data = []map[string]any{
			{"line_index": 3, "type": "record", "record_type": "SOA", "ttl": 86400, "dname_b64": encode("example.fr."), "data_b64": []string{encode("ns1.o2switch.net."), encode("root.o2switch.net."), encode("2026122601")}},
			{"line_index": 9, "type": "record", "record_type": "A", "ttl": 14400, "dname_b64": encode("example.fr."), "data_b64": []string{encode("192.0.2.1")}},
		}
	default:
		failure = "unknown function " + call
	}

	response := map[string]any{"status": 1, "data": data, "errors": nil}
	if failure != "" {
		response = map[string]any{"status": 0, "data": nil, "errors": []string{failure}}
	}
	_ = json.NewEncoder(w).Encode(response)
}

func (m *mockO2switch) count(call string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := 0
	for _, name := range m.calls {
		if name == call {
			total++
		}
	}

	return total
}

func runMock(t *testing.T, mock *mockO2switch, destroyed func() error, steps ...testingresource.TestStep) {
	t.Helper()

	server := httptest.NewServer(mock)
	defer server.Close()
	config := fmt.Sprintf(`provider "o2switch" {
  host      = %q
  username  = "user"
  api_token = "secret"
}
`, server.URL)
	for index := range steps {
		if steps[index].Config != "" {
			steps[index].Config = config + steps[index].Config
		}
	}
	testingresource.UnitTest(t, testingresource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             func(*terraform.State) error { return destroyed() },
		Steps:                    steps,
	})
}

func TestSSHWhitelistLifecycle(t *testing.T) {
	for name, slow := range map[string]bool{"confirmed": false, "saved but firewall slow": true} {
		t.Run(name, func(t *testing.T) {
			mock := &mockO2switch{slowFirewall: slow}
			config := `resource "o2switch_ssh_whitelist" "ci" { address = "203.0.113.10" }`
			runMock(t, mock,
				func() error {
					if len(mock.whitelist) != 0 {
						return fmt.Errorf("directions left behind: %v", mock.whitelist)
					}
					return nil
				},
				testingresource.TestStep{
					Config: config,
					Check:  testingresource.TestCheckResourceAttr("o2switch_ssh_whitelist.ci", "port", "22"),
				},
				testingresource.TestStep{
					ResourceName: "o2switch_ssh_whitelist.ci", ImportState: true,
					ImportStateId: "203.0.113.10/22", ImportStateVerify: true,
					ImportStateVerifyIdentifierAttribute: "address",
				},
				testingresource.TestStep{
					// Removed outside Terraform: it must come back.
					PreConfig: func() { mock.whitelist = nil },
					Config:    config + "\n" + `data "o2switch_ssh_whitelist" "all" { depends_on = [o2switch_ssh_whitelist.ci] }`,
					Check: testingresource.ComposeAggregateTestCheckFunc(
						testingresource.TestCheckResourceAttr("data.o2switch_ssh_whitelist.all", "slots_used", "1"),
						testingresource.TestCheckResourceAttr("data.o2switch_ssh_whitelist.all", "caller_ip", "198.51.100.1"),
						testingresource.TestCheckResourceAttr("data.o2switch_ssh_whitelist.all", "entries.#", "2"),
					),
				},
			)
		})
	}
}

func TestEmailDefaultAddressLifecycle(t *testing.T) {
	mock := &mockO2switch{defaultAddress: `":fail: Custom message"`}
	resourceConfig := func(body string) string {
		return `resource "o2switch_email_default_address" "main" {
  domain = "example.fr"
  ` + body + `
}`
	}
	check := func(attribute, value string) testingresource.TestCheckFunc {
		return testingresource.TestCheckResourceAttr("o2switch_email_default_address.main", attribute, value)
	}
	runMock(t, mock,
		func() error {
			if mock.defaultAddress != `":fail: Custom message"` {
				return fmt.Errorf("previous value not restored: %s", mock.defaultAddress)
			}
			return nil
		},
		testingresource.TestStep{
			Config:      resourceConfig(`action = "forward"`),
			ExpectError: regexp.MustCompile("Missing forward_to"),
		},
		testingresource.TestStep{
			Config: resourceConfig("action = \"forward\"\nforward_to = \"me@example.fr\""),
			Check:  check("previous_value", `":fail: Custom message"`),
		},
		testingresource.TestStep{Config: resourceConfig(`action = "fail"`), Check: check("action", "fail")},
		testingresource.TestStep{Config: resourceConfig("action = \"fail\"\nfail_message = \"Gone\""), Check: check("fail_message", "Gone")},
		testingresource.TestStep{Config: resourceConfig(`action = "blackhole"`), Check: check("action", "blackhole")},
	)
}

func TestDomainTogglesLifecycle(t *testing.T) {
	mock := &mockO2switch{}
	runMock(t, mock,
		func() error {
			if mock.redirecting || len(mock.excluded) != 0 {
				return fmt.Errorf("settings still on: %v %v", mock.redirecting, mock.excluded)
			}
			return nil
		},
		testingresource.TestStep{Config: `
resource "o2switch_https_redirect" "main" { domain = "example.fr" }
resource "o2switch_autossl_exclusion" "main" { domain = "example.fr" }`},
		testingresource.TestStep{
			ResourceName: "o2switch_https_redirect.main", ImportState: true, ImportStateId: "example.fr",
			ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "domain",
		},
	)
}

func TestSSLInstallationLifecycle(t *testing.T) {
	firstCertificate, firstKey := testCertificate(t, 1)
	secondCertificate, secondKey := testCertificate(t, 2)
	config := func(certificate, key string) string {
		return fmt.Sprintf(`resource "o2switch_ssl_installation" "main" {
  domain      = "example.fr"
  certificate = %q
  private_key = %q
}`, certificate, key)
	}
	mock := &mockO2switch{}
	runMock(t, mock,
		func() error {
			if mock.certificate != "" {
				return fmt.Errorf("certificate still installed")
			}
			return nil
		},
		testingresource.TestStep{
			Config:      config(firstCertificate, secondKey),
			ExpectError: regexp.MustCompile("do not form a valid pair"),
		},
		testingresource.TestStep{
			Config: config(firstCertificate, firstKey),
			Check:  testingresource.TestCheckNoResourceAttr("o2switch_ssl_installation.main", "private_key"),
		},
		testingresource.TestStep{Config: config(secondCertificate, secondKey)},
		testingresource.TestStep{
			// Replaced by AutoSSL: Terraform must reinstall ours.
			PreConfig: func() { mock.certificate = firstCertificate },
			Config:    config(secondCertificate, secondKey),
			Check: func(*terraform.State) error {
				if !sameCertificate(mock.certificate, secondCertificate) {
					return fmt.Errorf("certificate was not reinstalled")
				}
				return nil
			},
		},
	)
}

func TestUAPICall(t *testing.T) {
	mock := &mockO2switch{}
	runMock(t, mock,
		func() error {
			if got := mock.count("SSL::remove_autossl_excluded_domains"); got != 1 {
				return fmt.Errorf("destroy function ran %d times, want 1", got)
			}
			return nil
		},
		testingresource.TestStep{
			Config: `data "o2switch_uapi_call" "x" {
  module   = "SSL"
  function = "start_autossl_check"
}`,
			ExpectError: regexp.MustCompile("Function is not read-only"),
		},
		testingresource.TestStep{
			Config: `resource "o2switch_uapi_call" "x" {
  module   = "NginxCaching"
  function = "disable_cache"
}`,
			ExpectError: regexp.MustCompile("Destructive function"),
		},
		testingresource.TestStep{
			Config: `resource "o2switch_uapi_call" "x" {
  module   = "Tokens"
  function = "rename"
}`,
			ExpectError: regexp.MustCompile("o2switch_api_token"),
		},
		testingresource.TestStep{
			Config: `
resource "o2switch_uapi_call" "autossl" {
  module   = "SSL"
  function = "start_autossl_check"
}
data "o2switch_uapi_call" "quota" {
  module   = "Quota"
  function = "get_quota_info"
}
resource "o2switch_uapi_call" "cache" {
  module            = "NginxCaching"
  function          = "disable_cache"
  allow_destructive = true
}
resource "o2switch_uapi_call" "undo" {
  module           = "SSL"
  function         = "start_autossl_check"
  destroy_function = "remove_autossl_excluded_domains"
}`,
			Check: testingresource.ComposeAggregateTestCheckFunc(
				testingresource.TestMatchResourceAttr("data.o2switch_uapi_call.quota", "result", regexp.MustCompile("1035")),
				testingresource.TestCheckResourceAttr("o2switch_uapi_call.autossl", "result", `{"ok":1}`),
			),
		},
	)
}

func TestAccountAndZoneDataSources(t *testing.T) {
	mock := &mockO2switch{}
	runMock(t, mock, func() error { return nil }, testingresource.TestStep{
		Config: `
data "o2switch_account" "me" {}
data "o2switch_dns_zone" "main" { zone = "example.fr" }`,
		Check: testingresource.ComposeAggregateTestCheckFunc(
			testingresource.TestCheckResourceAttr("data.o2switch_account.me", "ip_address", "192.0.2.1"),
			testingresource.TestCheckResourceAttr("data.o2switch_account.me", "disk_used_mb", "5.46"),
			testingresource.TestCheckResourceAttr("data.o2switch_dns_zone.main", "serial", "2026122601"),
			testingresource.TestCheckResourceAttr("data.o2switch_dns_zone.main", "records.1.name", "@"),
			testingresource.TestCheckResourceAttr("data.o2switch_dns_zone.main", "records.1.line_index", "9"),
		),
	})
}

func TestNormalizeHost(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]string{
		"server.o2switch.net":              "https://server.o2switch.net:2083",
		"https://server.o2switch.net":      "https://server.o2switch.net:2083",
		"https://server.o2switch.net:2083": "https://server.o2switch.net:2083",
		"https://cpanel.example.fr":        "https://cpanel.example.fr",
		"http://127.0.0.1:8080":            "http://127.0.0.1:8080",
	} {
		if got := normalizeHost(input); got != want {
			t.Errorf("normalizeHost(%q) = %q, want %q", input, got, want)
		}
	}
}

func testCertificate(t *testing.T, serial int64) (string, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"example.fr"},
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes}))
}
