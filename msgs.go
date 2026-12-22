package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sync"
)

// Texts that Orbit sends by itself (messages on the phone, alerts), in the language of the NAS.
var msgs = map[string]map[string]string{
	"locked": {
		"en": "%s is locked. Type its password on the Storage page to open it.",
		"nl": "%s is vergrendeld. Typ het wachtwoord op de pagina Opslag om hem te openen.",
		"de": "%s ist gesperrt. Gib das Passwort auf der Seite Speicher ein, um ihn zu öffnen.",
		"fr": "%s est verrouillé. Saisissez son mot de passe sur la page Stockage pour l'ouvrir.",
		"es": "%s está bloqueado. Escribe su contraseña en la página Almacenamiento para abrirlo."},
	"pool-degraded": {
		"en": "A disk of pool %s is missing or broken. Your files are still there.",
		"nl": "Een schijf van pool %s ontbreekt of is kapot. Je bestanden zijn er nog.",
		"de": "Eine Festplatte von Pool %s fehlt oder ist defekt. Deine Dateien sind noch da.",
		"fr": "Un disque du pool %s manque ou est en panne. Vos fichiers sont toujours là.",
		"es": "Falta un disco del pool %s o está averiado. Tus archivos siguen ahí."},
	"pool-bad": {
		"en": "Pool %s does not work. Check whether all disks are connected.",
		"nl": "Pool %s werkt niet. Kijk of alle schijven aangesloten zijn.",
		"de": "Pool %s funktioniert nicht. Prüfe, ob alle Festplatten angeschlossen sind.",
		"fr": "Le pool %s ne fonctionne pas. Vérifiez que tous les disques sont branchés.",
		"es": "El pool %s no funciona. Comprueba que todos los discos están conectados."},
	"pool-errors": {
		"en": "Some files on pool %s are damaged. Put them back from a backup.",
		"nl": "Sommige bestanden op pool %s zijn beschadigd. Zet ze terug vanuit een back-up.",
		"de": "Einige Dateien auf Pool %s sind beschädigt. Stelle sie aus einer Sicherung wieder her.",
		"fr": "Des fichiers du pool %s sont abîmés. Restaurez-les depuis une sauvegarde.",
		"es": "Algunos archivos del pool %s están dañados. Recupéralos de una copia de seguridad."},
	"pool-full": {
		"en": "Pool %s is full (%d%%). New files may not fit any more.",
		"nl": "Pool %s is vol (%d%%). Nieuwe bestanden passen er misschien niet meer bij.",
		"de": "Pool %s ist voll (%d%%). Neue Dateien passen vielleicht nicht mehr.",
		"fr": "Le pool %s est plein (%d%%). De nouveaux fichiers risquent de ne plus tenir.",
		"es": "El pool %s está lleno (%d%%). Puede que no quepan más archivos."},
	"pool-almost": {
		"en": "Pool %s is almost full (%d%%).",
		"nl": "Pool %s is bijna vol (%d%%).",
		"de": "Pool %s ist fast voll (%d%%).",
		"fr": "Le pool %s est presque plein (%d%%).",
		"es": "El pool %s está casi lleno (%d%%)."},
	"system-full": {
		"en": "The system disk is almost full, %s left. Orbit itself may stop working.",
		"nl": "De systeemschijf is bijna vol, nog %s vrij. Orbit zelf kan daardoor stoppen.",
		"de": "Die Systemfestplatte ist fast voll, noch %s frei. Orbit selbst kann dadurch ausfallen.",
		"fr": "Le disque système est presque plein, il reste %s. Orbit lui-même peut s'arrêter.",
		"es": "El disco del sistema está casi lleno, quedan %s. Orbit podría dejar de funcionar."},
	"smart-bad": {
		"en": "Disk %s says it is failing. Replace it soon.",
		"nl": "Schijf %s geeft aan dat hij stukgaat. Vervang hem snel.",
		"de": "Festplatte %s meldet einen baldigen Ausfall. Tausche sie bald aus.",
		"fr": "Le disque %s signale une panne prochaine. Remplacez-le vite.",
		"es": "El disco %s avisa de que va a fallar. Cámbialo pronto."},
	"smart-test": {
		"en": "The health test of disk %s failed. Replace it soon.",
		"nl": "De gezondheidstest van schijf %s is mislukt. Vervang hem snel.",
		"de": "Der Gesundheitstest von Festplatte %s ist fehlgeschlagen. Tausche sie bald aus.",
		"fr": "Le test de santé du disque %s a échoué. Remplacez-le vite.",
		"es": "La prueba de salud del disco %s ha fallado. Cámbialo pronto."},
	"sectors": {
		"en": "Disk %s has %d bad spots. Keep an eye on it and have a new disk ready.",
		"nl": "Schijf %s heeft %d slechte plekken. Houd hem in de gaten en zorg voor een nieuwe schijf.",
		"de": "Festplatte %s hat %d defekte Stellen. Behalte sie im Auge und halte eine neue bereit.",
		"fr": "Le disque %s a %d zones défectueuses. Surveillez-le et prévoyez un nouveau disque.",
		"es": "El disco %s tiene %d zonas dañadas. Vigílalo y ten un disco nuevo a mano."},
	"wear": {
		"en": "SSD %s is worn for %d%%. Plan a replacement.",
		"nl": "SSD %s is voor %d%% versleten. Plan een vervanging.",
		"de": "SSD %s ist zu %d%% abgenutzt. Plane einen Austausch.",
		"fr": "Le SSD %s est usé à %d%%. Prévoyez son remplacement.",
		"es": "El SSD %s está gastado al %d%%. Planea cambiarlo."},
	"hot": {
		"en": "Disk %s is hot: %d°C. Check the fans and the air flow.",
		"nl": "Schijf %s is warm: %d°C. Kijk naar de ventilatoren en de luchtstroom.",
		"de": "Festplatte %s ist heiß: %d°C. Prüfe die Lüfter und den Luftstrom.",
		"fr": "Le disque %s est chaud : %d°C. Vérifiez les ventilateurs et l'aération.",
		"es": "El disco %s está caliente: %d°C. Revisa los ventiladores y el flujo de aire."},
	"share-gone": {
		"en": "The folder of share %s is missing.",
		"nl": "De map van share %s ontbreekt.",
		"de": "Der Ordner der Freigabe %s fehlt.",
		"fr": "Le dossier du partage %s est introuvable.",
		"es": "Falta la carpeta del recurso compartido %s."},
	"backup-failed": {
		"en": "Backup %s failed: %s",
		"nl": "Back-up %s is mislukt: %s",
		"de": "Sicherung %s ist fehlgeschlagen: %s",
		"fr": "La sauvegarde %s a échoué : %s",
		"es": "La copia de seguridad %s ha fallado: %s"},
	"source-gone": {
		"en": "The folder %s is not there now. Nothing was changed in the backup.",
		"nl": "De map %s is er nu niet. Er is niets veranderd in de back-up.",
		"de": "Der Ordner %s ist gerade nicht da. In der Sicherung wurde nichts geändert.",
		"fr": "Le dossier %s n'est pas là pour le moment. Rien n'a changé dans la sauvegarde.",
		"es": "La carpeta %s no está ahora. No se ha cambiado nada en la copia."},
	"source-empty": {
		"en": "The folder %s is empty now. Nothing was changed in the backup.",
		"nl": "De map %s is nu leeg. Er is niets veranderd in de back-up.",
		"de": "Der Ordner %s ist gerade leer. In der Sicherung wurde nichts geändert.",
		"fr": "Le dossier %s est vide pour le moment. Rien n'a changé dans la sauvegarde.",
		"es": "La carpeta %s está vacía ahora. No se ha cambiado nada en la copia."},
	"backup-old": {
		"en": "Backup %s has not worked for %d days.",
		"nl": "Back-up %s is al %d dagen niet gelukt.",
		"de": "Sicherung %s hat seit %d Tagen nicht funktioniert.",
		"fr": "La sauvegarde %s n'a pas fonctionné depuis %d jours.",
		"es": "La copia de seguridad %s no funciona desde hace %d días."},
	"ups-battery": {
		"en": "The power is out. The NAS runs on the UPS (battery %d%%).",
		"nl": "De stroom is uitgevallen. De NAS draait op de UPS (accu %d%%).",
		"de": "Stromausfall. Das NAS läuft über die USV (Akku %d%%).",
		"fr": "Coupure de courant. Le NAS fonctionne sur l'onduleur (batterie %d%%).",
		"es": "Se ha ido la luz. El NAS funciona con el SAI (batería %d%%)."},
	"ups-back": {
		"en": "The power is back.", "nl": "Er is weer stroom.", "de": "Der Strom ist wieder da.", "fr": "Le courant est revenu.", "es": "Ha vuelto la luz."},
	"ups-lost": {
		"en": "Orbit cannot reach the UPS. Check its cable.",
		"nl": "Orbit kan de UPS niet bereiken. Kijk naar de kabel.",
		"de": "Orbit kann die USV nicht erreichen. Prüfe das Kabel.",
		"fr": "Orbit ne peut pas joindre l'onduleur. Vérifiez son câble.",
		"es": "Orbit no puede conectar con el SAI. Revisa el cable."},
	"ups-replace": {
		"en": "The battery of the UPS has to be replaced.",
		"nl": "De accu van de UPS moet vervangen worden.",
		"de": "Der Akku der USV muss ausgetauscht werden.",
		"fr": "La batterie de l'onduleur doit être remplacée.",
		"es": "Hay que cambiar la batería del SAI."},
	"ups-off": {
		"en": "The power is still out. The NAS turns off safely now.",
		"nl": "Er is nog steeds geen stroom. De NAS gaat nu netjes uit.",
		"de": "Immer noch kein Strom. Das NAS schaltet sich jetzt sicher aus.",
		"fr": "Toujours pas de courant. Le NAS s'éteint proprement maintenant.",
		"es": "Sigue sin haber luz. El NAS se apaga ahora de forma segura."},
	"solved": {
		"en": "Solved: %s", "nl": "Opgelost: %s", "de": "Gelöst: %s", "fr": "Résolu : %s", "es": "Resuelto: %s"},
	"update": {
		"en": "Orbit %s is available. Install it on the page Updates & power.",
		"nl": "Orbit %s is beschikbaar. Installeer hem op de pagina Updates en energie.",
		"de": "Orbit %s ist verfügbar. Installiere es auf der Seite Updates und Energie.",
		"fr": "Orbit %s est disponible. Installez-le sur la page Mises à jour et alimentation.",
		"es": "Orbit %s está disponible. Instálalo en la página Actualizaciones y energía."},
	"login-locked": {
		"en": "Three wrong passwords for this page from %s. That address is blocked for 5 minutes.",
		"nl": "Drie keer een fout wachtwoord op deze pagina vanaf %s. Dat adres is 5 minuten geblokkeerd.",
		"de": "Drei falsche Passwörter für diese Seite von %s. Die Adresse ist 5 Minuten gesperrt.",
		"fr": "Trois mots de passe faux pour cette page depuis %s. Cette adresse est bloquée 5 minutes.",
		"es": "Tres contraseñas incorrectas en esta página desde %s. Esa dirección queda bloqueada 5 minutos."},
	"test": {
		"en": "This is a test. Messages from Orbit arrive here.",
		"nl": "Dit is een test. Berichten van Orbit komen hier aan.",
		"de": "Das ist ein Test. Nachrichten von Orbit kommen hier an.",
		"fr": "Ceci est un test. Les messages d'Orbit arrivent ici.",
		"es": "Esto es una prueba. Los mensajes de Orbit llegan aquí."},
}

func msg(key string, args ...any) string {
	return msgIn(readState().Settings.Lang, key, args...)
}

func msgIn(lang, key string, args ...any) string {
	m := msgs[key]
	if m == nil {
		return key
	}
	f := m[lang]
	if f == "" {
		f = m["en"]
	}
	return fmt.Sprintf(f, args...)
}

var (
	webTexts   = map[string]map[string]string{}
	webTextsMu sync.Mutex
	reWebBlock = regexp.MustCompile(`(?m)^Object\\.assign\\(I18N\\.[a-z]+, (\\{.*\\})\\);$`)
)

// trErr gives an error text in the language of the NAS, from the texts of the web page.
func trErr(s string) string {
	lang := readState().Settings.Lang
	if lang == "" || lang == "en" {
		return s
	}
	webTextsMu.Lock()
	defer webTextsMu.Unlock()
	if webTexts[lang] == nil {
		f := "web/i18n-" + lang + ".js"
		if lang == "nl" {
			f = "web/i18n.js"
		}
		all := map[string]string{}
		b, _ := webFS.ReadFile(f)
		for _, m := range reWebBlock.FindAllSubmatch(b, -1) {
			part := map[string]string{}
			if json.Unmarshal(m[1], &part) == nil {
				for k, v := range part {
					all[k] = v
				}
			}
		}
		webTexts[lang] = all
	}
	if t := webTexts[lang][s]; t != "" {
		return t
	}
	return s
}
