package speech

import "testing"

func TestFeminine(t *testing.T) {
	for name, want := range map[string]bool{
		"Siostra Agnes": true, "Elira Cieniokrąg": true, "Jagna": true, "Bogna Topór": true,
		"Borin Kamienna Pięść": false, "Thorin Żelazna Broda": false, "Ozryk z Akademii": false,
		"Kuba Rozpruwacz": false, "Wędrowny Kupiec": false, "": false,
		"Pani Kaliber": true, "Doktor Lena": true, "Brat Jaromir": false, "Żerca Bogumił": false, "Sanitariusz Kuba": false,
		"Sanitariuszka Mira": true, "Kwatermistrz Vey": false, "Stara Jagna": true, "Sir Gniewomir Nieugięty": false,
		"Kapitan Tamar Sokolica": true, "Sierżant Okoye": true,
		"Babcia Kastet": true, "Pani Zofia": true, "Kastet": false, "Dziadek Bolko": false, "Wiedźma z Bagien": true,
		"Zośka Rzeźnik": true, "Jagna Młot": true, "Saran Śpiewaczka": true, "Komandor Zorza": true, "Gruby Bolo": false,
		"Ałtyn z Orlicą": false, "Felczer Igła": false, "Ojciec Kajmanów": false, "Królowa Śniegu": true,
	} {
		if got := Feminine(name); got != want {
			t.Errorf("Feminine(%q) = %v", name, got)
		}
	}
}

func TestFemaleReadsTheCard(t *testing.T) {
	for _, test := range []struct {
		gender, name, description string
		want                      bool
	}{
		// The gender on the card decides, whatever the name says.
		{"m", "Babcia Kastet", "", false},
		{"f", "Kastet", "Starszy haker, który wszędzie widzi kamery.", true},
		{" F ", "Brat Jaromir", "", true},
		// A title in the name outweighs the description.
		{"", "Babcia Kastet", "Do każdego mówi „młody”, a on zawsze jej odpowiada.", true},
		{"", "Dziadek Bolko", "Była bokserka.", false},
		// A name that says nothing is told by the description.
		{"", "Kastet", "Siedemdziesięcioletnia była bokserka z ulicznych ringów, z połamanym nosem.", true},
		{"", "Pixel", "Nastoletnia hakerka, która przeciąża drony jednym poleceniem. Nie znosi, gdy mówi się jej, co ma robić.", true},
		{"", "Ałtyn z Orlicą", "Łowczyni z orlicą na rękawicy, oschła i małomówna.", true},
		{"", "Szeptun", "Starszy haker, który wszędzie widzi kamery i mówi tylko półgłosem.", false},
		{"", "Nurbek Nastawiacz", "Pięćdziesięcioletni nastawiacz kości. W Białej Jurcie czekają na niego żona i trzy córki.", false},
		{"", "Tłok", "Mosiężny automat. Mówi sztywno.", false},
		// A woman with a man's nickname stays a woman.
		{"", "Marta Niedźwiedź", "Kowal z gór, małomówny i uparty.", true},
		{"", "", "", false},
	} {
		if got := Female(test.gender, test.name, test.description); got != test.want {
			t.Errorf("Female(%q, %q, %q) = %v", test.gender, test.name, test.description, got)
		}
	}
}

func TestCastOverridesTheName(t *testing.T) {
	Cast("Kastet Testowy", true)
	Cast("Pani Testowa", false)

	if !Feminine("Kastet Testowy") || Feminine("Pani Testowa") {
		t.Error("the card's gender did not override the name")
	}

	settings := VoiceSettings{Default: "man.wav", Female: "woman.wav"}
	if got := settings.VoiceFor("Kastet Testowy", "alchemist"); got != "woman.wav" {
		t.Errorf("VoiceFor a cast woman = %q", got)
	}
}

func TestWomenSpeakWithTheirOwnSample(t *testing.T) {
	settings := VoiceSettings{Default: "man.wav", Narrator: "gm.wav", Female: "woman.wav", ByName: map[string]string{"Jagna": "jagna.wav"}}

	for _, test := range []struct{ name, kind, want string }{
		{"Siostra Agnes", "alchemist", "woman.wav"},
		{"Borin Kamienna Pięść", "towarzysz", "man.wav"},
		{"Jagna", "alchemist", "jagna.wav"},
		{"", "narrator", "gm.wav"},
	} {
		if got := settings.VoiceFor(test.name, test.kind); got != test.want {
			t.Errorf("VoiceFor(%q, %q) = %q, want %q", test.name, test.kind, got, test.want)
		}
	}
}
