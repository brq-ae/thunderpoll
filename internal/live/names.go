package live

import (
	"crypto/rand"
	"math/big"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Nobody has to think of a name or type a real one. Arabic adjectives come in
// two forms, to agree with the noun.
var (
	enFirst  = strings.Fields("Curious Bright Gentle Swift Calm Merry Clever Sunny Brave Quiet Lucky Golden Happy Bold Kind Cosmic")
	enSecond = strings.Fields("Otter Falcon Comet Maple Panda River Robin Koala Lynx Willow Dolphin Gazelle Oryx Lantern Pebble Breeze")
	arFirst  = [][2]string{{"لامع", "لامعة"}, {"هادئ", "هادئة"}, {"لطيف", "لطيفة"}, {"سريع", "سريعة"}, {"مشرق", "مشرقة"}, {"جميل", "جميلة"}, {"رائع", "رائعة"}, {"كبير", "كبيرة"}, {"نشيط", "نشيطة"}, {"أنيق", "أنيقة"}, {"شجاع", "شجاعة"}, {"ذهبي", "ذهبية"}, {"سعيد", "سعيدة"}, {"ذكي", "ذكية"}, {"قوي", "قوية"}, {"فريد", "فريدة"}}
	arSecond = []struct {
		word string
		form int
	}{{"نجمة", 1}, {"قمر", 0}, {"سحابة", 1}, {"نهر", 0}, {"زهرة", 1}, {"جبل", 0}, {"موجة", 1}, {"نسيم", 0}, {"شجرة", 1}, {"كوكب", 0}, {"صقر", 0}, {"غزالة", 1}, {"بحر", 0}, {"نخلة", 1}, {"برق", 0}, {"لؤلؤة", 1}}
)

func pick(n int) int {
	i, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(i.Int64())
}

// newName makes a friendly name that nobody in the event has.
func newName(lang string, taken func(string) bool) string {
	for try := 0; ; try++ {
		name := enFirst[pick(len(enFirst))] + " " + enSecond[pick(len(enSecond))]
		if lang == "ar" {
			noun := arSecond[pick(len(arSecond))]
			name = noun.word + " " + arFirst[pick(len(arFirst))][noun.form]
		}
		if try > 20 {
			name += " " + strconv.Itoa(2+pick(10*try))
		}
		if !taken(name) {
			return name
		}
	}
}

// plain reduces words to what matters when comparing them: no capitals,
// accents, Arabic vowel marks or punctuation, and one form of letters that
// people type in different ways.
func plain(s string) string {
	var b strings.Builder
	space := false
	for _, r := range norm.NFKD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r) || r == 'ـ':
			continue
		case r == 'ى':
			r = 'ي'
		case r == 'ة':
			r = 'ه'
		case r >= '٠' && r <= '٩':
			r = '0' + r - '٠'
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSymbol(r) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	if b.Len() == 0 {
		return strings.TrimSpace(s)
	}
	return b.String()
}
