package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoad_Defaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":3334" || c.MaxContentLength != 65536 || c.MaxLimit != 500 || c.MaxFutureSkew != 15*time.Minute {
		t.Fatalf("valores por defecto inesperados: %+v", c)
	}
	if len(c.AllowedKinds) != 0 {
		t.Fatal("por defecto se aceptan todos los kinds")
	}
	if c.MinPoW != 0 || c.AuthRequired || c.MaxNegentropyEvents != 100000 {
		t.Fatalf("NIP-13/42/77 con valores por defecto inesperados: %+v", c)
	}
	if len(c.PrivateKinds) != 2 || c.PrivateKinds[0] != 4 || c.PrivateKinds[1] != 1059 {
		t.Fatalf("los kinds privados por defecto son 4 y 1059: %v", c.PrivateKinds)
	}
}

func TestLoad_NIP13And42Options(t *testing.T) {
	c, err := Load(env(map[string]string{
		"RELAY_MIN_POW":               "20",
		"RELAY_AUTH_REQUIRED":         "true",
		"RELAY_PRIVATE_KINDS":         "4, 1059,14",
		"RELAY_PUBLIC_URL":            "https://relay.example.com/",
		"RELAY_ICON":                  " /icon.png ",
		"RELAY_RETENTION_DAYS":        "180",
		"RELAY_MAX_NEGENTROPY_EVENTS": "5000",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.MinPoW != 20 || !c.AuthRequired || len(c.PrivateKinds) != 3 || c.PublicURL != "https://relay.example.com" || c.Icon != "/icon.png" || c.RetentionDays != 180 || c.MaxNegentropyEvents != 5000 {
		t.Fatalf("opciones mal leídas: %+v", c)
	}
	none, err := Load(env(map[string]string{"RELAY_PRIVATE_KINDS": "none"}))
	if err != nil || len(none.PrivateKinds) != 0 {
		t.Fatalf("\"none\" desactiva los kinds privados: %v %v", none.PrivateKinds, err)
	}
}

func TestLoad_Overrides(t *testing.T) {
	c, err := Load(env(map[string]string{
		"RELAY_LISTEN_ADDR":             ":9999",
		"RELAY_MAX_CONTENT_LENGTH":      "1000",
		"RELAY_MAX_FUTURE_SKEW_SECONDS": "0",
		"RELAY_ALLOWED_KINDS":           "0, 1,3,7",
		"RELAY_EVENTS_PER_MINUTE":       "5",
		"RELAY_PUBKEY":                  strings.Repeat("a", 64),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":9999" || c.MaxContentLength != 1000 || c.MaxFutureSkew != 0 || c.EventsPerMinute != 5 {
		t.Fatalf("no se aplicaron los valores: %+v", c)
	}
	if len(c.AllowedKinds) != 4 || c.AllowedKinds[1] != 1 {
		t.Fatalf("kinds mal leídos: %v", c.AllowedKinds)
	}
}

func TestLoad_RejectsInvalidValuesNamingTheVariable(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"RELAY_MAX_LIMIT":               {"RELAY_MAX_LIMIT": "0"},
		"RELAY_EVENTS_BURST":            {"RELAY_EVENTS_BURST": "abc"},
		"RELAY_MAX_FUTURE_SKEW_SECONDS": {"RELAY_MAX_FUTURE_SKEW_SECONDS": "-1"},
		"RELAY_ALLOWED_KINDS":           {"RELAY_ALLOWED_KINDS": "1,x"},
		"RELAY_PUBKEY":                  {"RELAY_PUBKEY": "corta"},
		"RELAY_MIN_POW":                 {"RELAY_MIN_POW": "99"},
		"RELAY_RETENTION_DAYS":          {"RELAY_RETENTION_DAYS": "-5"},
		"RELAY_GIFTWRAP_RETENTION_DAYS": {"RELAY_GIFTWRAP_RETENTION_DAYS": "x"},
		"RELAY_AUTH_REQUIRED":           {"RELAY_AUTH_REQUIRED": "quizá"},
		"RELAY_PRIVATE_KINDS":           {"RELAY_PRIVATE_KINDS": "4,x"},
	} {
		_, err := Load(env(m))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: se esperaba un error que nombre la variable, hubo %v", name, err)
		}
	}
}

func TestLoad_DirectoryFields(t *testing.T) {
	c, err := Load(env(map[string]string{"RELAY_TAGS": " general, open ,,", "RELAY_LANGUAGES": "en,es", "RELAY_POSTING_POLICY": " https://x/y "}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Tags) != 2 || c.Tags[0] != "general" || c.Tags[1] != "open" || len(c.Languages) != 2 || c.PostingPolicy != "https://x/y" {
		t.Fatalf("campos de directorio mal leídos: %+v %+v %q", c.Tags, c.Languages, c.PostingPolicy)
	}
	if d, _ := Load(env(nil)); len(d.Tags) != 0 || len(d.Languages) != 0 {
		t.Fatal("por defecto no hay etiquetas ni idiomas")
	}
}

func TestLoad_NewKeyTrialPeriod(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.NewKeyHours != 0 || len(c.NewKeyKinds) != 4 || c.NewKeyKinds[0] != 1 || c.NewKeyKinds[3] != 30023 {
		t.Fatalf("por defecto: desactivado, y aplaza notas, reposts, reposts genéricos y artículos: %+v", c)
	}
	c, err = Load(env(map[string]string{"RELAY_NEW_KEY_HOURS": "24", "RELAY_NEW_KEY_KINDS": "1, 7"}))
	if err != nil || c.NewKeyHours != 24 || len(c.NewKeyKinds) != 2 || c.NewKeyKinds[1] != 7 {
		t.Fatalf("valores propios: %v %+v", err, c)
	}
	for _, bad := range []map[string]string{
		{"RELAY_NEW_KEY_HOURS": "-1"}, {"RELAY_NEW_KEY_HOURS": "abc"}, {"RELAY_NEW_KEY_HOURS": "99999"},
		{"RELAY_NEW_KEY_KINDS": "uno,2"}, {"RELAY_NEW_KEY_KINDS": "1,-5"},
	} {
		_, err := Load(env(bad))
		var name string
		for k := range bad {
			name = k
		}
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%v debe fallar nombrando la variable: %v", bad, err)
		}
	}
}
