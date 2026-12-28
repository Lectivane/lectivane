package core

import (
	"strings"
	"testing"
)

func TestSpaceFormResourceAccess(t *testing.T) {
	a := communityApp(t)
	const path = "forms/space/"
	for _, who := range []string{"Alice", "Lecteur"} {
		call(t, a, who, path+"delegate/2", nil, 403)
	}
	call(t, a, "Admin", path+"delegate/2", nil, 200)
	call(t, a, "Admin", path+"limits/2", nil, 403)
	call(t, a, "Alice", path+"resource/2", nil, 403)
	call(t, a, "Admin", "community/resources", M{"action": "delegate", "manager": 2, "revision": 0}, 200)
	for _, who := range []string{"Admin", "Lecteur"} {
		call(t, a, who, path+"resource/2", nil, 403)
	}
	call(t, a, "Alice", path+"resource/3", nil, 403)
	call(t, a, "Alice", path+"limits/2", nil, 403)
	call(t, a, "Admin", path+"delegate/2", nil, 403)
	call(t, a, "Admin", path+"approve/2", nil, 403)
	caps := str(call(t, a, "Admin", path+"limits/2", nil, 200), "html")
	for _, want := range []string{`data-revision="1"`, "Alice", "Demandes du groupe", "Volume total du groupe", `aria-describedby="hint-maxMB unit-maxMB"`, "hors refus et annulations", `max="1048576"`, `max="500"`} {
		if !strings.Contains(caps, want) {
			t.Errorf("missing %q", want)
		}
	}
	private := str(call(t, a, "Alice", path+"resource/2", nil, 200), "html")
	for _, want := range []string{`max="30"`, `max="4096"`, `name="readerMB"`, `value="lectivane"`, "Volume par lecteur"} {
		if !strings.Contains(private, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestSpaceFormPrivateCredentials(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	secret := random()
	call(t, a, "Admin", "community/resources", M{"action": "delegate", "manager": 2}, 200)
	index := M{"key": secret, "url": "https://index.invalid"}
	client := M{"url": "https://client.invalid", "token": secret, "password": secret, "prefix": "/private", "username": "user<>", "tag": "lectivane"}
	if err := a.exec(ctx, `UPDATE manager_resources SET state='pending',prowlarr=?,torrent=? WHERE manager=2`, encoded(index), encoded(client)); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"approve", "suspend", "centralize", "limits"} {
		view := call(t, a, "Admin", "forms/space/"+op+"/2", nil, 200)
		for _, excluded := range []string{secret, "user&lt;", "/private"} {
			if strings.Contains(encoded(view), excluded) {
				t.Fatal("private fields visible to owner")
			}
		}
	}
	html := str(call(t, a, "Alice", "forms/space/resource/2", nil, 200), "html")
	if strings.Contains(html, secret) || !strings.Contains(html, "user&lt;&gt;") || !strings.Contains(html, "Vide pour conserver") {
		t.Fatal("credential masking")
	}
	call(t, a, "Admin", "community/resources", M{"action": "suspend", "manager": 2, "revision": 1}, 200)
	call(t, a, "Alice", "forms/space/resource/2", nil, 403)
	call(t, a, "Alice", "forms/space/off/2", nil, 403)
	call(t, a, "Admin", "forms/space/resume/2", nil, 200)
}
