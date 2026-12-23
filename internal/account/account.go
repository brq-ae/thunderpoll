// Package account holds the rules for usernames, passwords and sign-in tries.
package account

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

const (
	MinPassword = 10
	maxPassword = 200
)

// Login turns a username into one fixed form, so "Samir" and "samir" are the same
// person, and so are Arabic names typed on different keyboards.
func Login(username string) string {
	return strings.ToLower(norm.NFKC.String(strings.TrimSpace(username)))
}

// GoodUsername allows 3 to 30 letters and digits of any language, and . _ -
func GoodUsername(username string) bool {
	login := Login(username)
	if n := utf8.RuneCountInString(login); n < 3 || n > 30 {
		return false
	}
	for _, r := range login {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && !strings.ContainsRune("._-", r) {
			return false
		}
	}
	return true
}

func GoodPassword(password, username string) bool {
	n := utf8.RuneCountInString(password)
	if n < MinPassword || n > maxPassword || Login(password) == Login(username) {
		return false
	}
	first, _ := utf8.DecodeRuneInString(password)
	return strings.Trim(password, string(first)) != "" // not one character repeated
}

// Argon2id with the settings OWASP recommends. Each hash needs 19 MB, so only
// two run at once; otherwise a flood of tries could use up a small server.
const (
	memory, passes, lanes, keyLength = 19 * 1024, 2, 1, 32
)

var slots = make(chan struct{}, 2)

func derive(password string, salt []byte) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey([]byte(norm.NFKC.String(password)), salt, passes, memory, lanes, keyLength)
}

func Hash(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memory, passes, lanes, b64.EncodeToString(salt), b64.EncodeToString(derive(password, salt)))
}

var nobody = sync.OnceValue(func() string { return Hash(rand.Text()) })

// Check compares a password with a stored hash. With no hash it does the same
// work anyway, so the time taken does not reveal which usernames exist.
func Check(password, hash string) bool {
	real := hash != ""
	if !real {
		hash = nobody()
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || strings.Join(parts[:4], "$") != fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d", memory, passes, lanes) {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || utf8.RuneCountInString(password) > maxPassword {
		return false
	}
	return subtle.ConstantTimeCompare(derive(password, salt), want) == 1 && real
}

// Tries slows down guessing: five free tries, then a wait that doubles up to
// 30 seconds. It counts per name, never per address, because a whole audience
// can share one address.
type Tries struct {
	mu   sync.Mutex
	list map[string]*tries
}

type tries struct {
	failed int
	next   time.Time
}

// Begin reports how long to wait, or zero if the try may go ahead. The try
// counts as failed until Passed is called, so many at once cannot slip through.
func (t *Tries) Begin(name string, now time.Time) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.list == nil {
		t.list = map[string]*tries{}
	}
	e := t.list[name]
	if e == nil {
		if len(t.list) >= 10_000 {
			for k, v := range t.list {
				if now.Sub(v.next) > time.Hour {
					delete(t.list, k)
				}
			}
		}
		// Still full: forget the name tried longest ago. Refusing newcomers
		// instead would let a stranger lock everyone out with made-up names.
		if len(t.list) >= 10_000 {
			var oldest string
			for k, v := range t.list {
				if oldest == "" || v.next.Before(t.list[oldest].next) {
					oldest = k
				}
			}
			delete(t.list, oldest)
		}
		e = &tries{}
		t.list[name] = e
	}
	if wait := e.next.Sub(now); wait > 0 {
		return wait
	}
	if now.Sub(e.next) > time.Hour {
		e.failed = 0
	}
	e.failed++
	e.next = now
	if over := e.failed - 5; over >= 0 {
		e.next = now.Add(min(time.Second<<min(over, 5), 30*time.Second))
	}
	return 0
}

func (t *Tries) Passed(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.list, name)
}
