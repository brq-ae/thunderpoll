package live

import "strings"

// rude lists words that hold a question back until someone approves it, even
// when questions are open to everyone. It only holds; a person decides. Words
// are in their plain form (see plain), so spellings with accents, capitals or
// Arabic letter forms are caught too. Hosts see why a question waits.
var rude = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`
		fuck fucking fucker fucked motherfucker shit shitty bullshit bitch bitches bastard asshole arsehole
		dick dickhead cock cunt pussy whore slut wanker twat prick piss pissed crap damn bollocks
		idiot idiots stupid moron morons retard retarded dumb loser losers useless ugly fat
		nigger nigga faggot fag dyke tranny chink spic kike paki retards
		kill die suicide rape nazi hitler terrorist
		porn sex sexy nude naked boobs
		كلب كلاب حمار حمير غبي اغبياء اغبي تافه تافهين حقير حقيره وسخ وسخه زباله
		خول شرموط شرموطه عاهره قحبه منيوك منيك كس زب طيز ابن_الكلب ابن_الحرام لعنه يلعن
		اخرس انقلع موت انتحار قتل اقتل ارهابي اباحي سكس
	`) {
		rude[plain(strings.ReplaceAll(w, "_", " "))] = true
	}
}

// held says whether text uses a word from the list, alone or two together.
// It also looks through digits and look-alike letters ("sh1t", Cyrillic "с")
// and letters spaced apart ("f u c k").
func held(text string) bool {
	p := plain(text)
	f := plain(fold(strings.ToLower(text))) // before plain drops "!" and "@"
	for _, words := range [][]string{strings.Fields(p), strings.Fields(f), joined(f)} {
		if rudeIn(words) {
			return true
		}
	}
	return false
}

// alike turns digits, symbols and letters from other alphabets that look like
// Latin letters into those letters. Arabic is left as it is.
var alike = map[rune]rune{
	'0': 'o', '1': 'i', '3': 'e', '4': 'a', '5': 's', '7': 't', '8': 'b', '@': 'a', '$': 's', '!': 'i', '|': 'l',
	'а': 'a', 'в': 'b', 'е': 'e', 'ё': 'e', 'к': 'k', 'м': 'm', 'н': 'h', 'о': 'o', 'р': 'p', 'с': 'c', 'т': 't',
	'у': 'y', 'х': 'x', 'і': 'i', 'ї': 'i', 'ј': 'j', 'ѕ': 's', 'ԁ': 'd', 'ɡ': 'g', 'ս': 'u', 'ı': 'i',
	'α': 'a', 'β': 'b', 'ε': 'e', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'ο': 'o', 'ρ': 'p', 'τ': 't', 'υ': 'u', 'χ': 'x',
}

func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if to, ok := alike[r]; ok {
			return to
		}
		return r
	}, s)
}

// joined puts runs of single letters back together, so "f u c k" is a word.
func joined(s string) []string {
	var out []string
	run := ""
	for _, w := range strings.Fields(s) {
		if len([]rune(w)) == 1 {
			run += w
			continue
		}
		if len([]rune(run)) > 1 {
			out = append(out, run)
		}
		run = ""
		out = append(out, w)
	}
	if len([]rune(run)) > 1 {
		out = append(out, run)
	}
	return out
}

func rudeIn(words []string) bool {
	for i, w := range words {
		if rude[w] || i > 0 && rude[words[i-1]+" "+w] {
			return true
		}
		// Arabic often joins "the" and small words to the front.
		for _, front := range []string{"ال", "يا", "و", "وال", "بال"} {
			if rest, ok := strings.CutPrefix(w, front); ok && len(rest) > 2 && rude[rest] {
				return true
			}
		}
	}
	return false
}
