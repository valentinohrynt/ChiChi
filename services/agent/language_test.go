package agent

import (
	"strings"
	"testing"
)

func TestDetectLanguage(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"Haii", languageIndonesian},
		{"Halo kak, ada produk apa aja?", languageIndonesian},
		{"Berapa harganya?", languageIndonesian},
		{"halooo kak", languageIndonesian},
		{"Saya nak beli barang", languageMalay},
		{"Hello, what products do you have?", languageEnglish},
		{"How much is the price?", languageEnglish},
		{"Hola, ¿qué productos tienen?", languageSpanish},
		{"gracias por la informacion", languageSpanish},
		{"مرحبا، هل لديكم منتجات؟", languageArabic},
		{"ok", ""},
		{"okay", ""},
		{"👍", ""},
		{"???", ""},
		{"12345", ""},
		{"", ""},
		{"😀😀", ""},
	}
	for _, tc := range cases {
		if got := detectLanguage(tc.text); got != tc.want {
			t.Errorf("detectLanguage(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestDetectConversationLanguageKeepsCustomerLanguage(t *testing.T) {
	idHistory := []Turn{{Customer: "Haii", Assistant: "Halo!"}}
	if got := detectConversationLanguage("ok", idHistory, "en"); got != languageIndonesian {
		t.Fatalf("ambiguous message did not keep customer language: %q", got)
	}
	if got := detectConversationLanguage("👍", idHistory, "en"); got != languageIndonesian {
		t.Fatalf("emoji message did not keep customer language: %q", got)
	}
	if got := detectConversationLanguage("Hello", idHistory, "id"); got != languageEnglish {
		t.Fatalf("explicit language switch was not followed: %q", got)
	}
	if got := detectConversationLanguage("ok", nil, "id"); got != languageIndonesian {
		t.Fatalf("no history did not use business primary language: %q", got)
	}
	if got := detectConversationLanguage("ok", nil, ""); got != languageEnglish {
		t.Fatalf("empty fallback = %q, want en", got)
	}
	mixedHistory := []Turn{{Customer: "Haii", Assistant: "Halo!"}, {Customer: "Hello, any discount?", Assistant: "Hi!"}}
	if got := detectConversationLanguage("ok", mixedHistory, "id"); got != languageEnglish {
		t.Fatalf("ambiguous message did not use most recent customer language: %q", got)
	}
}

func TestAmbiguousMessageAndDirectiveHelpers(t *testing.T) {
	for _, text := range []string{"ok", "👍", "???", "", "123", "ok!"} {
		if !ambiguousMessage(text) {
			t.Errorf("ambiguousMessage(%q) = false, want true", text)
		}
	}
	for _, text := range []string{"Haii", "Halo kak", "Hello there"} {
		if ambiguousMessage(text) {
			t.Errorf("ambiguousMessage(%q) = true, want false", text)
		}
	}
	if got := languageName(languageIndonesian); got != "Indonesian" {
		t.Errorf("languageName(id) = %q", got)
	}
	if got := detectedConversationLanguage("ok", []Turn{{Customer: "Haii"}}); got != languageIndonesian {
		t.Errorf("detected conversation language = %q", got)
	}
}

func TestCatalogTemplatesFollowLanguage(t *testing.T) {
	if got := catalogTextFor("in"); got != catalogTexts[languageIndonesian] {
		t.Fatalf("legacy Indonesian code not normalized: %#v", got)
	}
	if got := catalogTextFor("fr"); got != catalogTexts[languageEnglish] {
		t.Fatalf("unknown language fallback = %#v", got)
	}
	if got := render(nil, languageIndonesian); got != "Produk atau layanan yang sesuai tidak ditemukan." {
		t.Fatalf("indonesian no-match = %q", got)
	}
	price, stock := int64(1250), int64(4)
	rows := []Offering{{SKU: "A1", Name: "Kopi", Category: "Minuman", PriceMinor: &price, Currency: "IDR", Stock: &stock, Description: "Kopi tubruk"}}
	got := render(rows, languageIndonesian)
	for _, want := range []string{"Harga: IDR 12.50", "Stok: 4"} {
		if !strings.Contains(got, want) {
			t.Fatalf("indonesian render missing %q: %q", want, got)
		}
	}
	if english := render(rows, ""); !strings.Contains(english, "Price: IDR 12.50") || !strings.Contains(english, "Stock: 4") {
		t.Fatalf("default render changed from English: %q", english)
	}
	if got := catalogTextFor("id").welcomePrefix; !strings.Contains(got, "Selamat datang") {
		t.Fatalf("indonesian welcome template = %q", got)
	}
}

func TestTurnToolStateCustomerLanguage(t *testing.T) {
	state := &adkTurnToolState{
		builder: &adkTurnBuilder{question: "ok", history: []Turn{{Customer: "Haii"}}},
		options: RunOptions{DefaultLanguage: "en"},
	}
	if got := state.customerLanguage(); got != languageIndonesian {
		t.Fatalf("tool language did not keep customer language: %q", got)
	}
	state.builder = nil
	state.options.DefaultLanguage = "id"
	if got := state.customerLanguage(); got != languageIndonesian {
		t.Fatalf("fallback language = %q", got)
	}
	state.options.DefaultLanguage = ""
	if got := state.customerLanguage(); got != languageEnglish {
		t.Fatalf("empty fallback language = %q", got)
	}
}
