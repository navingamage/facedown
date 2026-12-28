package reveal

import (
	"testing"

	"github.com/navingamage/facedown/internal/message"
)

func in(lang, from, body string) *message.Set {
	s := sms(from, body)
	s.Messages[0].Lang = lang
	return s
}

func TestOtherLanguages(t *testing.T) {
	for _, c := range [][3]string{
		{"es", "Su cita en la casa de acogida es el martes", "abuse"}, {"es-MX", "Tus resultados de VIH están listos", "health"},
		{"es", "Tu factura vencida: paga hoy", "money"}, {"es", "Resultados de la prueba disponibles. DIAGNOSTICO listo", "health"},
		{"fr", "Votre demande d'asile a été reçue", "immigration"}, {"fr", "Rappel : échographie demain", "health"}, {"fr", "Rappel : echographie demain", "health"},
		{"fr_CA", "L'avortement est prévu mardi", "health"}, {"fr", "Violences conjugales : votre rendez-vous", "abuse"},
		{"de", "Ihr Termin im Frauenhaus ist morgen", "abuse"}, {"de", "Letzte Mahnung: bitte zahlen", "money"}, {"de", "Ihre Anhörung beginnt um 9", "law"},
		{"de", "Ihre Anhoerung beginnt um 9", "law"}, {"de", "Schwangerschaftsberatung am Montag", "health"},
		{"pt-BR", "Sua medida protetiva foi renovada", "abuse"}, {"pt", "Resultado do exame de HIV", "health"}, {"pt", "Fatura vencida", "money"},
		{"it", "Udienza domani alle 9", "law"}, {"it", "Il suo permesso di soggiorno è pronto", "immigration"}, {"it", "Esito dell'esame disponibile", "health"},
	} {
		if r := one(t, in(c[0], "Us", c[1])); r.Worst() != Tells || r.Findings[0].Topic != c[2] {
			t.Errorf("%s %q: %+v", c[0], c[1], r.Findings)
		}
	}
	// A name is often English wherever it is.
	if r := one(t, in("fr", "HarborRefuge", "Bonjour")); r.Worst() != Tells {
		t.Errorf("an English name in a French message: %+v", r.Findings)
	}
	s := in("zh", "Us", "您的艾滋病检测已完成")
	s.Words = map[string][]string{"health": {"艾滋病"}}
	if r := one(t, s); len(r.Findings) != 1 || r.Findings[0].Word != "艾滋病" {
		t.Errorf("words with no spaces between them: %+v", r.Findings)
	}
}

func TestOrdinaryMessagesAbroad(t *testing.T) {
	for _, c := range [][2]string{
		{"es", "Tu paquete llega hoy entre las 2 y las 4"}, {"es", "Tu sobrino comentó tu foto"}, {"es", "Sin embargo, el envío es gratis"},
		{"es", "Tarjeta de débito añadida"}, {"es", "Noticias de deportes: gana el Betis"}, {"es", "Nueva receta: tarta de manzana"},
		{"fr", "Votre colis arrive demain"}, {"fr", "Votre commande est prête"}, {"fr", "Traitement de votre commande en cours"},
		{"fr", "Vous avez découvert un nouveau niveau"}, {"fr", "L'enquête est terminée, merci d'avoir répondu"},
		{"de", "Schwüles Wetter am Wochenende"}, {"de", "Neues Gericht auf der Karte: Linsensuppe"}, {"de", "Es lohnt sich: 20 % Rabatt"},
		{"de", "Anna sucht dich"}, {"de", "Neue Botschaft von Tom"}, {"de", "Ihre Kreditkarte wurde hinzugefügt"}, {"de", "Das ist gut lesbar"}, {"de", "Ihr Paket kommt in 2 Std."},
		{"pt", "Seu pedido chegou"}, {"pt", "Divida a conta com amigos"}, {"pt", "Recuperação de senha concluída"},
		{"it", "Il tuo pacco arriva oggi"}, {"it", "Asilo nido: menù della settimana"}, {"it", "Carta di debito aggiunta"},
	} {
		if r := one(t, in(c[0], "Shop", c[1])); len(r.Findings) > 0 {
			t.Errorf("%s %q: %+v", c[0], c[1], r.Findings)
		}
	}
}

func TestSuggestionsAbroad(t *testing.T) {
	flagged := map[string]string{"es": "VIH", "fr": "VIH", "de": "HIV", "pt": "HIV", "it": "HIV"}
	for lang, word := range flagged {
		for about := range languages[lang].About {
			kind := languages[lang].About[about][0]
			for _, ch := range []message.Channel{message.Push, message.SMS, message.Email} {
				for _, when := range []string{"", " {{date}}"} {
					m := message.Message{ID: "m", Channel: ch, From: "Us", Lang: lang, Body: word + " " + kind + when}
					r := one(t, &message.Set{Messages: []*message.Message{&m}})
					if r.Instead == "" {
						t.Errorf("%s: no suggestion for %q", lang, m.Body)
						continue
					}
					m.Body = r.Instead
					if x := one(t, &message.Set{Messages: []*message.Message{&m}}); len(x.Findings) > 0 {
						t.Errorf("%s: the suggestion %q was itself flagged: %+v", lang, r.Instead, x.Findings)
					}
				}
			}
		}
	}
}

func TestLanguageFiles(t *testing.T) {
	keys := map[string]bool{}
	for _, x := range Topics("en") {
		keys[x.Key] = true
	}
	for code, l := range languages {
		if l.Name == "" {
			t.Errorf("%s has no name", code)
		}
		seen := map[string]string{}
		for _, part := range []map[string][]string{l.Tells, l.Hints} {
			for topic, words := range part {
				if !keys[topic] {
					t.Errorf("%s: no topic is called %q", code, topic)
				}
				for _, w := range words {
					if seen[w] != "" {
						t.Errorf("%s: %q is in both %s and %s", code, w, seen[w], topic)
					}
					seen[w] = topic
				}
			}
		}
		for _, k := range []string{"push", "sms", "email"} {
			if l.Open[k] == "" {
				t.Errorf("%s: nothing to say for %s", code, k)
			}
		}
		for _, k := range []string{"code", "remind", "reminder", "money", "other"} {
			if l.Say[k] == "" {
				t.Errorf("%s: nothing to say for %s", code, k)
			}
		}
	}
}

func TestStreetsAndAmountsAbroad(t *testing.T) {
	for _, c := range [][3]string{
		{"de", "Treffen: Lindenstraße 14", "place"}, {"fr", "RDV au 12 rue Victor Hugo", "place"}, {"es", "Nos vemos en Calle de Alcalá 45", "place"},
		{"it", "Ci vediamo in Via Roma 8", "place"}, {"fr", "Reçu : 25,50 €", "money"}, {"es", "Tu código es 4821", "code"},
	} {
		if r := one(t, in(c[0], "Us", c[1])); len(r.Findings) != 1 || r.Findings[0].Topic != c[2] {
			t.Errorf("%s %q: %+v", c[0], c[1], r.Findings)
		}
	}
}
