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
func held(text string) bool {
	words := strings.Fields(plain(text))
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
