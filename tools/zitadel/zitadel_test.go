package zitadel_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/cairn-go/cairn/tools/zitadel"
)

func TestTheEnvironmentSaysWhichZitadelToCallAndAsWhom(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate a key: %v", err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("encode the key: %v", err)
	}
	config, err := zitadel.ReadConfig(environment(map[string]string{
		"ZITADEL_URL":             "https://id.example.com",
		"ZITADEL_SYSTEM_USER":     "tool",
		"ZITADEL_SYSTEM_USER_KEY": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})),
	}))
	if err != nil {
		t.Fatalf("read the configuration: %v", err)
	}
	if config.URL != "https://id.example.com" || config.User != "tool" || !key.Equal(config.Key) {
		t.Errorf("the configuration calls %s as %s", config.URL, config.User)
	}
	if config.Patience <= 0 || config.Pause <= 0 {
		t.Errorf("a Zitadel that is starting is called again for %v, every %v", config.Patience, config.Pause)
	}
}

func TestAKeyThatCannotBeReadIsNamed(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"", "not a key"} {
		_, err := zitadel.ReadConfig(environment(map[string]string{
			"ZITADEL_URL": "https://id.example.com", "ZITADEL_SYSTEM_USER": "tool", "ZITADEL_SYSTEM_USER_KEY": key,
		}))
		if err == nil || !strings.HasPrefix(err.Error(), "read ZITADEL_SYSTEM_USER_KEY: ") {
			t.Errorf("the key %q gave %v, want an error that names its variable", key, err)
		}
	}
}

func environment(variables map[string]string) func(name string) string {
	return func(name string) string { return variables[name] }
}
