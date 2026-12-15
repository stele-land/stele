package normalize

import "testing"

func TestOTAFor(t *testing.T) {
	if _, ok := OTAFor("https://discord.com/terms"); !ok {
		t.Error("Discord terms not found")
	}
	if _, ok := OTAFor("https://brave.com/terms-of-use"); !ok {
		t.Error("trailing slash not ignored")
	}
	signal, ok := OTAFor("https://www.signal.org/legal/")
	tos, _ := ParseOTA(mustRead(t, "declarations/Signal.json"), "Terms of Service")
	if !ok || string(signal.Select) != string(tos.Select) {
		t.Errorf("Signal: got %s, want the Terms of Service document", signal.Select)
	}
	for _, u := range []string{"https://telegram.org/tos", "https://example.com/terms"} {
		if _, ok := OTAFor(u); ok {
			t.Errorf("%s: declaration found, want none", u)
		}
	}
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := declarationFiles.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
