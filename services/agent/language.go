package agent

import (
	"strings"
	"unicode"
)

const (
	languageEnglish    = "en"
	languageIndonesian = "id"
	languageMalay      = "ms"
	languageSpanish    = "es"
	languageArabic     = "ar"
)

const languageInstructions = "Always write customer-facing replies in the same language as the customer's latest message. If the latest message is short or ambiguous (for example \"ok\", an emoji, or a single word), keep using the language the customer has already used in this conversation; never translate or switch to English or another language on your own. Use the business primary language only when the customer has no recognizable language yet."

// catalogText holds the customer-visible strings rendered verbatim from
// catalog tools. Keeping them language-aware prevents fixed English output
// when the customer writes in another language.
type catalogText struct {
	noMatch          string
	priceQuote       string
	priceFormat      string
	stockUnspecified string
	stockFormat      string
	countFormat      string
	knowledgeNone    string
	categoriesPrefix string
	welcomePrefix    string
	noneConfigured   string
	noDocumentMatch  string
}

var catalogTexts = map[string]catalogText{
	languageEnglish: {
		noMatch:          "No matching published products or services were found.",
		priceQuote:       "Price: ask for a quote",
		priceFormat:      "Price: %s %d.%02d",
		stockUnspecified: "Availability: not specified",
		stockFormat:      "Stock: %d",
		countFormat:      "Matching published catalog entries: %d",
		knowledgeNone:    "No matching published knowledge entry.",
		categoriesPrefix: "Published categories: ",
		welcomePrefix:    "Welcome to %s. Published categories: ",
		noneConfigured:   "none configured.",
		noDocumentMatch:  "No matching document evidence was found.",
	},
	languageIndonesian: {
		noMatch:          "Produk atau layanan yang sesuai tidak ditemukan.",
		priceQuote:       "Harga: tanyakan penawaran",
		priceFormat:      "Harga: %s %d.%02d",
		stockUnspecified: "Ketersediaan: belum ditentukan",
		stockFormat:      "Stok: %d",
		countFormat:      "Jumlah entri katalog yang sesuai: %d",
		knowledgeNone:    "Tidak ada entri pengetahuan yang sesuai.",
		categoriesPrefix: "Kategori tersedia: ",
		welcomePrefix:    "Selamat datang di %s. Kategori tersedia: ",
		noneConfigured:   "belum ada yang dikonfigurasi.",
		noDocumentMatch:  "Tidak ada bukti dokumen yang sesuai.",
	},
	languageMalay: {
		noMatch:          "Produk atau perkhidmatan yang sepadan tidak ditemui.",
		priceQuote:       "Harga: minta sebut harga",
		priceFormat:      "Harga: %s %d.%02d",
		stockUnspecified: "Ketersediaan: belum ditetapkan",
		stockFormat:      "Stok: %d",
		countFormat:      "Bilangan entri katalog yang sepadan: %d",
		knowledgeNone:    "Tiada entri pengetahuan yang sepadan.",
		categoriesPrefix: "Kategori tersedia: ",
		welcomePrefix:    "Selamat datang ke %s. Kategori tersedia: ",
		noneConfigured:   "belum dikonfigurasi.",
		noDocumentMatch:  "Tiada bukti dokumen yang sepadan.",
	},
	languageSpanish: {
		noMatch:          "No se encontraron productos o servicios publicados que coincidan.",
		priceQuote:       "Precio: consultar cotización",
		priceFormat:      "Precio: %s %d.%02d",
		stockUnspecified: "Disponibilidad: no especificada",
		stockFormat:      "Existencias: %d",
		countFormat:      "Entradas de catálogo publicadas que coinciden: %d",
		knowledgeNone:    "No se encontró ninguna entrada de conocimiento publicada que coincida.",
		categoriesPrefix: "Categorías publicadas: ",
		welcomePrefix:    "Bienvenido a %s. Categorías publicadas: ",
		noneConfigured:   "ninguna configurada.",
		noDocumentMatch:  "No se encontró evidencia documental coincidente.",
	},
	languageArabic: {
		noMatch:          "لم يتم العثور على منتجات أو خدمات منشورة مطابقة.",
		priceQuote:       "السعر: اطلب عرض سعر",
		priceFormat:      "السعر: %s %d.%02d",
		stockUnspecified: "التوفر: غير محدد",
		stockFormat:      "المخزون: %d",
		countFormat:      "عدد إدخالات الكتالوج المنشورة المطابقة: %d",
		knowledgeNone:    "لم يتم العثور على إدخال معرفة منشور مطابق.",
		categoriesPrefix: "الفئات المنشورة: ",
		welcomePrefix:    "مرحبًا بك في %s. الفئات المنشورة: ",
		noneConfigured:   "لا توجد فئات مهيأة.",
		noDocumentMatch:  "لم يتم العثور على أدلة مستندية مطابقة.",
	},
}

func supportedLanguage(value string) (string, bool) {
	code := strings.ToLower(strings.TrimSpace(value))
	switch code {
	case "en":
		return languageEnglish, true
	case "id", "in":
		return languageIndonesian, true
	case "ms":
		return languageMalay, true
	case "es":
		return languageSpanish, true
	case "ar":
		return languageArabic, true
	default:
		return "", false
	}
}

func catalogTextFor(language string) catalogText {
	if code, ok := supportedLanguage(language); ok {
		if text, found := catalogTexts[code]; found {
			return text
		}
	}
	return catalogTexts[languageEnglish]
}

func wordSet(words ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(words))
	for _, word := range words {
		set[word] = struct{}{}
	}
	return set
}

var (
	sharedIndonesianMalay = wordSet(
		"saya", "aku", "kamu", "anda", "kita", "kami", "mereka", "dia",
		"apa", "apakah", "berapa", "harga", "stok", "produk", "barang", "jual", "beli", "pesan", "kategori",
		"ada", "bisa", "boleh", "mau", "ingin", "tidak", "belum", "sudah", "terima", "kasih", "tolong", "mohon", "minta",
		"selamat", "pagi", "malam", "jam", "hari", "ini", "itu", "yang", "di", "ke", "dari", "untuk", "dengan",
		"dan", "atau", "tapi", "kalau", "siapa", "kapan", "mana", "kenapa", "mengapa", "bagaimana",
		"buka", "tutup", "kirim", "alamat", "tersedia", "layanan", "jasa", "ukuran", "warna",
		"banyak", "sedikit", "murah", "mahal", "bagus", "baru", "lama", "satu", "dua", "tiga",
		"punya", "cari", "tambah", "kurang", "makan", "minum", "datang", "pergi", "tinggal",
		"rumah", "kantor", "toko", "nama", "nomor", "kode", "harga",
	)
	indonesianOnly = wordSet(
		"gak", "nggak", "ngga", "enggak", "ga", "banget", "aja", "saja", "dong", "deh", "sih", "kok", "kan", "nih", "tuh",
		"kak", "kakak", "mas", "mbak", "min", "gan", "pengen", "pingin", "gimana", "dimana", "kemana",
		"udah", "bantuin", "bantu", "liat", "lihat", "tau", "tahu", "ngerti", "paham", "makasih", "terimakasih",
		"ongkir", "halo", "hai", "haii", "siang", "sore", "iya", "oke", "okey", "sip", "siap", "mantap",
		"gitu", "begitu", "gini", "begini", "terus", "trus", "biar", "bikin", "dibikin", "klo", "kl", "lah", "kah", "pun",
		"tanya", "nanya", "coba", "cobain", "pesen", "keluar", "masuk",
	)
	malayOnly = wordSet(
		"awak", "tak", "nak", "mahu", "hendak", "kerana", "penghantaran", "petang", "kedai",
		"bolehkah", "berapakah", "bagaimanakah", "carikan", "belikan", "tempah", "tempahan", "wang",
		"ialah", "bila", "macam", "camne", "cmne", "sbb", "sebab", "dgn", "utk", "blh", "xde", "takde", "xda",
		"je", "jer", "kot", "mmg", "korang", "kitorang", "kau", "engkau", "hang", "depa", "sila", "jemput",
		"daripada", "kepada",
	)
	englishWords = wordSet(
		"hello", "hi", "hey", "good", "morning", "afternoon", "evening", "you", "please",
		"what", "which", "how", "much", "many", "price", "prices", "cost", "stock", "available", "availability",
		"product", "products", "service", "services", "category", "categories", "can", "could", "would", "should",
		"do", "does", "did", "is", "are", "was", "were", "the", "this", "that", "these", "those",
		"i", "my", "me", "we", "they", "he", "she", "it", "want", "need", "buy", "order", "where", "when", "why", "who",
		"hours", "shipping", "delivery", "help", "yes", "have", "has", "with", "for", "from", "your", "about",
		"any", "some", "there", "here", "and", "or", "of", "to", "in", "on", "sorry", "excuse",
	)
	spanishWords = wordSet(
		"hola", "gracias", "buenos", "buenas", "dias", "días", "tardes", "noches", "precio", "precios",
		"producto", "productos", "categoria", "categoría", "categorias", "categorías", "cuanto", "cuánto",
		"cuesta", "tiene", "tienen", "disponible", "disponibilidad", "quiero", "necesito", "comprar", "pedido",
		"ayuda", "favor", "donde", "dónde", "como", "cómo", "que", "qué", "cual", "cuál", "horario", "envio", "envío",
		"adios", "adiós", "el", "la", "los", "las", "un", "una", "es", "son", "por", "para", "con", "mi", "tu",
		"puedo", "puede", "busco", "venden", "está", "están", "también", "información", "teléfono", "dirección",
	)
)

func languageTokenCandidates(token string) [2]string {
	var b strings.Builder
	var previous rune
	for i, r := range token {
		if i > 0 && r == previous {
			continue
		}
		previous = r
		b.WriteRune(r)
	}
	return [2]string{token, b.String()}
}

func containsArabicScript(text string) bool {
	for _, r := range text {
		if (r >= 0x0600 && r <= 0x06FF) || (r >= 0x0750 && r <= 0x077F) ||
			(r >= 0x08A0 && r <= 0x08FF) || (r >= 0xFB50 && r <= 0xFDFF) ||
			(r >= 0xFE70 && r <= 0xFEFF) {
			return true
		}
	}
	return false
}

// detectLanguage returns a supported language only when the message carries a
// clear signal. Short messages such as "ok", numbers, emoji or punctuation are
// intentionally treated as ambiguous so callers keep the customer's prior
// conversation language instead of switching to a default.
func detectLanguage(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	if containsArabicScript(trimmed) {
		return languageArabic
	}
	lower := strings.ToLower(trimmed)
	if strings.ContainsAny(lower, "áéíóúñü¿¡") {
		return languageSpanish
	}
	shared, idOnly, msOnly, english, spanish := 0, 0, 0, 0, 0
	for _, token := range strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if token == "" {
			continue
		}
		matched := false
		for _, candidate := range languageTokenCandidates(token) {
			if _, ok := sharedIndonesianMalay[candidate]; ok {
				shared++
				matched = true
				break
			}
			if _, ok := indonesianOnly[candidate]; ok {
				idOnly++
				matched = true
				break
			}
			if _, ok := malayOnly[candidate]; ok {
				msOnly++
				matched = true
				break
			}
			if _, ok := englishWords[candidate]; ok {
				english++
				matched = true
				break
			}
			if _, ok := spanishWords[candidate]; ok {
				spanish++
				matched = true
				break
			}
		}
		if !matched && strings.HasPrefix(token, "hai") {
			onlyHai := true
			for _, r := range strings.TrimPrefix(token, "hai") {
				if r != 'i' {
					onlyHai = false
					break
				}
			}
			if onlyHai && len(token) <= 6 {
				idOnly++
			}
		}
	}
	scores := map[string]int{
		languageIndonesian: shared + idOnly,
		languageMalay:      shared + msOnly,
		languageSpanish:    spanish,
		languageEnglish:    english,
	}
	ranking := []string{languageIndonesian, languageMalay, languageSpanish, languageEnglish}
	best, bestScore := "", 0
	for _, language := range ranking {
		if scores[language] > bestScore {
			best, bestScore = language, scores[language]
		}
	}
	if bestScore == 0 {
		return ""
	}
	return best
}

// detectedConversationLanguage returns a supported language only when the
// latest customer message, or a previous customer turn for an ambiguous
// latest message, carries a clear signal.
func detectedConversationLanguage(latest string, history []Turn) string {
	if language := detectLanguage(latest); language != "" {
		return language
	}
	for i := len(history) - 1; i >= 0; i-- {
		if language := detectLanguage(history[i].Customer); language != "" {
			return language
		}
	}
	return ""
}

// detectConversationLanguage resolves the language used for language-aware
// tool output. The latest message wins; an ambiguous latest message inherits
// the customer's last recognizable language from history; only when the
// conversation has no signal at all does it fall back to the business profile.
func detectConversationLanguage(latest string, history []Turn, fallback string) string {
	if language := detectedConversationLanguage(latest, history); language != "" {
		return language
	}
	if code, ok := supportedLanguage(fallback); ok {
		return code
	}
	return languageEnglish
}

func languageName(code string) string {
	switch code {
	case languageIndonesian:
		return "Indonesian"
	case languageMalay:
		return "Malay"
	case languageSpanish:
		return "Spanish"
	case languageArabic:
		return "Arabic"
	default:
		return "English"
	}
}

// ambiguousMessage reports whether a message carries no meaningful language
// signal (emoji, punctuation, numbers, or at most two letters such as "ok").
// Such messages should inherit the customer's language or the business
// primary language rather than switch to a default.
func ambiguousMessage(text string) bool {
	if containsArabicScript(text) {
		return false
	}
	letters := 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters <= 2
}
