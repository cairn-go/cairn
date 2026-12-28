package smtp_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/cairn-go/cairn/emailing/smtp"
)

const (
	mailpitImage = "axllent/mailpit:v1.35.1"
	smtpPort     = "1025/tcp"
	apiPort      = "8025/tcp"
)

// The certificate of the test servers, which the test process trusts.
var certificate, privateKey []byte

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run makes the certificate trusted: Go reads SSL_CERT_FILE once, the first
// time it verifies a certificate.
func run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "smtp-test")
	if err != nil {
		log.Print(err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()

	certificate, privateKey, err = newCertificate()
	if err != nil {
		log.Print(err)
		return 1
	}
	path := filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(path, certificate, 0o600); err != nil {
		log.Print(err)
		return 1
	}
	if err := os.Setenv("SSL_CERT_FILE", path); err != nil {
		log.Print(err)
		return 1
	}
	return m.Run()
}

func newCertificate() (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "localhost"},
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM, nil
}

// A mailpit is a real SMTP server that keeps what it receives.
type mailpit struct {
	host string
	port int
	api  string
}

// withCertificate adds the certificate to the settings of a server, which then
// offers encryption.
func withCertificate(settings map[string]string) map[string]string {
	settings["MP_SMTP_TLS_CERT"] = "/cert.pem"
	settings["MP_SMTP_TLS_KEY"] = "/key.pem"
	return settings
}

// startMailpit starts a server for the test. Its settings are Mailpit's
// environment variables.
func startMailpit(t *testing.T, settings map[string]string) *mailpit {
	t.Helper()
	container, err := testcontainers.Run(t.Context(), mailpitImage,
		testcontainers.WithExposedPorts(smtpPort, apiPort),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/readyz").WithPort(apiPort)),
		testcontainers.WithEnv(settings),
		testcontainers.WithFiles(
			testcontainers.ContainerFile{Reader: bytes.NewReader(certificate), ContainerFilePath: "/cert.pem", FileMode: 0o644},
			testcontainers.ContainerFile{Reader: bytes.NewReader(privateKey), ContainerFilePath: "/key.pem", FileMode: 0o644},
		),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("start Mailpit: %v", err)
	}

	host, err := container.Host(t.Context())
	if err != nil {
		t.Fatalf("find the host of Mailpit: %v", err)
	}
	port, err := container.MappedPort(t.Context(), smtpPort)
	if err != nil {
		t.Fatalf("find the SMTP port of Mailpit: %v", err)
	}
	api, err := container.PortEndpoint(t.Context(), apiPort, "http")
	if err != nil {
		t.Fatalf("find the API of Mailpit: %v", err)
	}
	return &mailpit{host: host, port: int(port.Num()), api: api}
}

func (m *mailpit) config() smtp.Config {
	config := validConfig()
	config.Host, config.Port = m.host, m.port
	return config
}

type address struct{ Name, Address string }

type received struct {
	From    address
	To      []address
	Subject string
	Text    string
	HTML    string
}

type email struct {
	received

	messageID string
	raw       string
}

// receivedBy returns the only email the server received for a recipient.
func (m *mailpit) receivedBy(t *testing.T, to string) email {
	t.Helper()
	var found struct {
		Messages []struct{ ID, MessageID string } `json:"messages"`
	}
	m.getJSON(t, "/api/v1/search?query="+url.QueryEscape("to:"+to), &found)
	if len(found.Messages) != 1 {
		t.Fatalf("the server received %d emails for %s, want 1", len(found.Messages), to)
	}

	message := found.Messages[0]
	got := email{messageID: message.MessageID, raw: string(m.get(t, "/api/v1/message/"+message.ID+"/raw"))}
	m.getJSON(t, "/api/v1/message/"+message.ID, &got.received)
	return got
}

// count returns how many emails the server received.
func (m *mailpit) count(t *testing.T) int {
	t.Helper()
	var all struct {
		Total int `json:"total"`
	}
	m.getJSON(t, "/api/v1/messages", &all)
	return all.Total
}

func (m *mailpit) getJSON(t *testing.T, path string, into any) {
	t.Helper()
	if err := json.Unmarshal(m.get(t, path), into); err != nil {
		t.Fatalf("read the answer of Mailpit to %s: %v", path, err)
	}
}

func (m *mailpit) get(t *testing.T, path string) []byte {
	t.Helper()
	body, err := m.fetch(t, path)
	if err != nil {
		t.Fatalf("ask Mailpit for %s: %v", path, err)
	}
	return body
}

func (m *mailpit) fetch(t *testing.T, path string) (body []byte, err error) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, m.api+path, http.NoBody)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %s", response.Status)
	}
	return io.ReadAll(response.Body)
}
