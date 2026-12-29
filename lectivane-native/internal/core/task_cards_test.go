package core

import (
	"fmt"
	"strings"
	"testing"
)

func sampleTask(id int, status string, commands ...string) M {
	return M{"id": id, "status": status, "user_id": 1, "name": "Alice", "format": "book", "created": 1,
		"book": M{"id": fmt.Sprintf("book-%d", id), "title": fmt.Sprintf("Livre %d", id), "author": "Auteur"},
		"menu": requestMenu{Main: commands}}
}

func sampleCard(v taskContext, r M) string {
	p := panel{lang: "fr"}
	v.labels = deliveryLabels([]M{r}, p.lang)
	p.taskCard(v, r)
	return p.String()
}

func assertTaskOutput(t *testing.T, page string, expected ...string) {
	t.Helper()
	for _, s := range expected {
		value, absent := strings.CutPrefix(s, "!")
		if strings.Contains(page, value) == absent {
			t.Errorf("unexpected rendering of %q in %s", s, page)
		}
	}
}

func TestTaskCardCopyAndApprovalPriority(t *testing.T) {
	r := sampleTask(8, "pending", "search", "reject")
	v := taskContext{admin: true, copies: M{"book:book-8": M{"id": "copy", "title": "Le port"}}}
	page := func() string { return sampleCard(v, r) }
	assertTaskOutput(t, page(), "Déjà en bibliothèque · Le port", `!data-action="choose"`, `data-id="copy"`)
	r["menu"] = requestMenu{Main: []string{"search", "reject"}, Priority: true}
	assertTaskOutput(t, page(), `data-action="choose"`)
	if r["existingCopy"] != nil {
		t.Fatal("request mutated")
	}
	r["format"] = "audio"
	assertTaskOutput(t, page(), "!Déjà en bibliothèque")
	r["format"], r["status"] = "book", "done"
	assertTaskOutput(t, page(), "!Déjà en bibliothèque")
	r["status"], r["format"] = "failed", "audio"
	obj(r["book"])["isbn"] = "print-only"
	obj(r["book"])["formats"] = []string{"book", "audio"}
	obj(r["book"])["audioEdition"] = M{"title": "Voix <1>", "author": "Jean"}
	r["note"], r["proposal"] = "</p><script>", "<img>"
	assertTaskOutput(t, page(), "Voix &lt;1&gt;", "Jean", "!print-only", "!<script>", "!<img>")
}

func TestTaskCardMailLimitAndLinks(t *testing.T) {
	mail := M{"target": "email", "status": "oversize"}
	r := sampleTask(17, "done", "download", "mailDisabled")
	r["category"], r["mailLimitMB"], r["mailWarning"], r["bytes"] = "bd", 20, "unsent", 43*1048576
	r["imports"] = []M{mail, {"target": "grimmory", "status": "confirmed"}}
	page := func() string { return sampleCard(taskContext{}, r) }
	assertTaskOutput(t, page(), "Importé dans Grimmory", "Mail non envoyé", "20 Mio", `aria-describedby="mailLimit-17"`, `id="mailLimit-17"`, "Récupérer</a>", "Envoyer par mail", "!Livraison en échec", "!taskNotice error", "!Mail envoyé", "!Envoyer un lien")
	if taskMatch(r, true, "failed") {
		t.Fatal("oversize is not a failed transfer")
	}
	for _, cmd := range []formOption{{"sendLink", "Envoyer un lien"}, {"resendLink", "Renvoyer un lien"}, {"sendMail", "Envoyer par mail"}, {"resendMail", "Renvoyer par mail"}} {
		r["menu"] = requestMenu{Main: []string{cmd.value}}
		assertTaskOutput(t, page(), cmd.label)
	}
	delete(r, "mailWarning")
	mail["status"] = "linked"
	assertTaskOutput(t, page(), "Lien envoyé par mail")
	mail["status"], mail["error"] = "failed", "Connexion SMTP impossible"
	r["phase"] = "deliveryFailed"
	assertTaskOutput(t, page(), "Livraison en échec", "Échec de l’envoi du mail · Connexion SMTP impossible")
}

func TestTaskCardInventoryAndDeferredImports(t *testing.T) {
	item := M{"target": "grimmory", "status": "failed"}
	r := sampleTask(4, "done")
	r["imports"] = []M{item}
	sync := M{"failed": true, "nextSync": 10000}
	v := taskContext{admin: true, inventories: M{"grimmory": sync}}
	page := func() string { return sampleCard(v, r) }
	assertTaskOutput(t, page(), "!Réessayer après synchronisation")
	item["action"] = "deferImport"
	assertTaskOutput(t, page(), "Réessayer après synchronisation")
	v.admin = false
	assertTaskOutput(t, page(), "!Réessayer après synchronisation")
	item["action"], item["problem"] = "destination", "tooLarge"
	assertTaskOutput(t, page(), "!data-import-help")
	v.admin = true
	assertTaskOutput(t, page(), "trop volumineux", "data-import-help", "!Réessayer après synchronisation")
	item["problem"] = "notFound"
	assertTaskOutput(t, page(), "Adresse de Grimmory introuvable")
	item["status"], item["action"] = "deferred", "cancelDeferred"
	r["phase"], r["tabs"] = "deferred", []string{"accepted", "active", "transferring"}
	if !taskMatch(r, true, "active") {
		t.Fatal("missing deferred import")
	}
	assertTaskOutput(t, page(), "Annuler la reprise", "!Importé dans Grimmory")
	item["status"], item["action"] = "accepted", "scanGrimmory"
	r["phase"], r["tabs"] = "verifying", []string{"accepted", "active"}
	if taskMatch(r, false, "done") || !taskMatch(r, false, "active") || !taskMatch(r, true, "done") || taskMatch(r, true, "active") {
		t.Fatal("catalogue confirmation must be distinct from transfer")
	}
	assertTaskOutput(t, page(), "Prochaine vérification", "Dernier inventaire en échec", "Présence à confirmer", "!Importé dans Grimmory")
	r["imports"] = []M{{"target": "email", "status": "mailed"}, item}
	item["warning"] = "<b>403</b>"
	assertTaskOutput(t, page(), "Mail envoyé", "Envoyé à Grimmory", "taskNotice error", "&lt;b&gt;403&lt;/b&gt;", `data-action="scanGrimmory"`)
	v.admin = false
	assertTaskOutput(t, page(), "!scanGrimmory", "!<b>403")
	item["status"] = "confirmed"
	delete(r, "phase")
	r["tabs"] = []string{"accepted", "done"}
	if !taskMatch(r, false, "done") || taskMatch(r, false, "active") {
		t.Fatal("confirmed request in active filter")
	}
	assertTaskOutput(t, page(), "Importé dans Grimmory", "!Prochaine vérification", "!403")
}

func TestTaskCardControlGroups(t *testing.T) {
	r := sampleTask(1, "failed")
	r["source"], r["torrentClient"] = "torrent", "transmission"
	v := taskContext{admin: true}
	page := func() string { return sampleCard(v, r) }
	assertTaskOutput(t, page(), "Transmission", `!data-action="recover"`)
	r["menu"] = requestMenu{Main: []string{"recover", "chooseSource"}, More: []string{"retry", "complete", "cancelRequest", "deleteRequest"}}
	main, more, ok := strings.Cut(page(), "<details")
	if !ok || strings.Index(main, `data-action="recover"`) > strings.Index(main, `data-action="choose"`) {
		t.Fatal("order of primary commands")
	}
	assertTaskOutput(t, main, `data-action="recover"`, `data-action="choose"`, `!data-action="reselect"`)
	for _, cmd := range []string{"retry", "complete", "cancel", "deleteRequest"} {
		assertTaskOutput(t, more, `data-action="`+cmd+`"`)
	}
	v.queue = true
	assertTaskOutput(t, page(), "!deleteRequest")
	r["status"], r["menu"] = "cancelled", requestMenu{Main: []string{"deleteCancelled"}}
	assertTaskOutput(t, page(), `data-action="deleteRequest"`)
	delete(r, "menu")
	assertTaskOutput(t, page(), "!deleteRequest")
	r["status"], r["menu"] = "waiting", requestMenu{Main: []string{"selectFile", "cancel"}}
	assertTaskOutput(t, page(), "Choisir un fichier")
	r["menu"] = requestMenu{Main: []string{"cancel", "unknown"}}
	assertTaskOutput(t, page(), "!Choisir un fichier", `data-action="cancel"`, "!unknown", "!choose", "!reject")
	r["menu"] = requestMenu{Main: []string{"reselect"}, More: []string{"reclassify"}}
	assertTaskOutput(t, page(), `data-action="reselect"`, `data-action="classify"`)
	r = sampleTask(1, "done")
	assertTaskOutput(t, page(), "!sendFile", "!emailBook", "!classify")
	r["menu"] = requestMenu{Main: []string{"sendFile"}}
	assertTaskOutput(t, page(), `data-action="sendFile"`)
	r = sampleTask(1, "pending")
	v.admin, v.queue = false, false
	r["managerReview"] = true
	assertTaskOutput(t, page(), "!pickTorrent")
	r["menu"] = requestMenu{Main: []string{"checkPack", "search"}, More: []string{"reject"}, Priority: true}
	assertTaskOutput(t, page(), `data-action="pickTorrent"`)
}
