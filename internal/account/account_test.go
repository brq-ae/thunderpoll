package account

import (
	"strings"
	"testing"
	"time"
)

func TestUsernames(t *testing.T) {
	for _, good := range []string{"samir", " Samir ", "سمير", "أحمد.علي", "a-b_c.1"} {
		if !GoodUsername(good) {
			t.Errorf("%q was refused", good)
		}
	}
	for _, bad := range []string{"", "ab", "two words", "a@b.com", "<script>", strings.Repeat("a", 31), "abc\u200f", "abc\n1"} {
		if GoodUsername(bad) {
			t.Errorf("%q was accepted", bad)
		}
	}
	if Login("SAMIR ") != "samir" || Login("ا\u0654حمد") != Login("أحمد") {
		t.Error("the same name has two forms")
	}
}

func TestPasswords(t *testing.T) {
	for _, bad := range []string{"", "short", "aaaaaaaaaaaa", "MyUsername1", strings.Repeat("ab", 101)} {
		if GoodPassword(bad, "myusername1") {
			t.Errorf("%q was accepted", bad)
		}
	}
	const pass = "correct horse أحمد"
	if !GoodPassword(pass, "samir") {
		t.Fatal("a good password was refused")
	}
	a, b := Hash(pass), Hash(pass)
	if a == b || strings.Contains(a, "horse") {
		t.Fatal("hashes are not salted")
	}
	if !Check(pass, a) || !Check("correct horse ا\u0654حمد", a) {
		t.Error("the right password was refused")
	}
	if Check("wrong", a) || Check("", a) || Check(pass, "") || Check(pass, "broken") {
		t.Error("a wrong password was accepted")
	}
}

func TestTries(t *testing.T) {
	var tr Tries
	now := time.Unix(1_000_000, 0)
	for i := range 5 {
		if w := tr.Begin("a", now); w != 0 {
			t.Fatalf("try %d had to wait %v", i+1, w)
		}
	}
	if w := tr.Begin("a", now); w != time.Second {
		t.Fatalf("sixth try waits %v", w)
	}
	if w := tr.Begin("b", now); w != 0 {
		t.Fatal("another name has to wait too")
	}
	for range 20 {
		now = now.Add(30 * time.Second)
		if w := tr.Begin("a", now); w != 0 {
			t.Fatalf("still waiting %v after 30 seconds", w)
		}
	}
	if w := tr.Begin("a", now); w != 30*time.Second {
		t.Fatalf("longest wait = %v", w)
	}
	tr.Passed("a")
	if w := tr.Begin("a", now); w != 0 {
		t.Fatal("waiting after a success")
	}
}
