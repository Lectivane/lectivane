package core

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

var errCopyFolderMissing = bad("Configurez le dossier partagé sur le serveur.")

func (a *App) copyKind(u user, format string, f libraryAsset) string {
	return libraryAssetKind(obj(a.policy(u.ID)["rules"]), a.config("classification"), format, f.row, f.ext)
}

// A client can choose an asset reference and a destination ID. The source URL,
// classification, credentials and destination path always come from the server.
func (a *App) copyRoute(ctx context.Context, u user, origin, id, format string, f libraryAsset, target string) (M, string, error) {
	if !among(u.Role, "owner", "manager") || origin == target || !a.on(target) {
		return nil, "", forbidden
	}
	manager, err := a.destinationManager(ctx, target)
	if err != nil || manager != u.ID {
		return nil, "", forbidden
	}
	if among(connector(target), "komga", "kavita") && !among(f.ext, "original", "epub", "pdf", "cbz", "cbr") {
		return nil, "", invalid
	}
	kind := a.copyKind(u, format, f)
	if kind == "review" {
		return nil, "", invalid
	}
	r := M{"user_id": u.ID, "book_id": id, "format": format, "category": kind}
	c, key, err := a.route(ctx, r, target, false)
	if err != nil {
		return nil, "", err
	}
	if c["mode"] == "folder" && folder(target) == "" {
		return nil, "", errCopyFolderMissing
	}
	if present, e := a.targetHasCopy(ctx, r, target); e != nil {
		return nil, "", e
	} else if present {
		return nil, "", conflict("Déjà présent dans cette bibliothèque.")
	}
	return c, digest(encoded([]any{u.ID, origin, id, format, f.ref, kind, target, key})), nil
}

type copyDestination struct {
	id, label string
}

// One query per page of files, not a settings lookup on every server
// for every format. copyRoute still checks the current rights for each
// proposed destination, both here and again at transfer time.
func (a *App) copyDestinations(ctx context.Context, u user) []copyDestination {
	if a.ownerID.Load() == 0 || !among(u.Role, "owner", "manager") {
		return nil
	}
	rows, err := a.query(ctx, "SELECT s.id,s.label"+receivingServers+"AND s.manager=? ORDER BY s.id", u.ID)
	if err != nil {
		return nil
	}
	var targets []copyDestination
	if u.ID == a.ownerID.Load() {
		for _, id := range defs.Targets {
			targets = append(targets, copyDestination{id: id})
		}
	}
	for _, row := range rows {
		targets = append(targets, copyDestination{id: str(row, "id"), label: str(row, "label")})
	}
	return targets
}

func (a *App) copyTargets(ctx context.Context, u user, origin, id, format string, f libraryAsset, targets []copyDestination) (ready, setup []M) {
	for _, dst := range targets {
		target := dst.id
		_, ticket, e := a.copyRoute(ctx, u, origin, id, format, f, target)
		if e == nil {
			ready = append(ready, M{"id": target, "ticket": ticket, "label": libraryName(target, a.config(target))})
			continue
		}
		// Only an approved destination's own manager can reach these errors.
		// A setup hint never grants a transfer or suggests copying a duplicate.
		if !namedServer(target) || !errors.Is(e, errDestinationDisabled) && !errors.Is(e, errCopyFolderMissing) {
			continue
		}
		if present, err := a.targetHasCopy(ctx, M{"book_id": id, "format": format}, target); err == nil && !present {
			kind := a.copyKind(u, format, f)
			if !among(kind, "book", "audio", "manga", "bd") {
				continue
			}
			setup = append(setup, M{"id": target, "kind": kind, "label": dst.label,
				"needsFolder": folderReceiver(connector(target)) && folder(target) == ""})
		}
	}
	return ready, setup
}

func (a *App) copyToLibrary(ctx context.Context, u user, b M) (any, error) {
	if !among(u.Role, "owner", "manager") || !yes(b["confirm"]) {
		return nil, forbidden
	}
	target, origin, id, format := str(b, "target"), str(b, "origin"), str(b, "id"), str(b, "format")
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return nil, slowDown
	}
	if _, busy := a.copyJobs.LoadOrStore(target, true); busy {
		return nil, conflict("Une livraison est en cours.")
	}
	defer a.copyJobs.Delete(target)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	resolve := func() (libraryAsset, M, error) {
		asset, e := a.resolveLibraryFile(ctx, u, b)
		if e != nil {
			return asset, nil, e
		}
		c, ticket, e := a.copyRoute(ctx, u, origin, id, format, asset, target)
		if e != nil {
			return asset, nil, e
		}
		if ticket != str(b, "ticket") {
			return asset, nil, conflict("La destination ou les droits ont changé.")
		}
		return asset, c, nil
	}
	if _, _, e := resolve(); e != nil {
		return nil, e
	}
	if err := a.requireInventory(ctx, target); err != nil {
		return nil, err
	}
	f, _, e := resolve()
	if e != nil {
		return nil, e
	}
	file, release, e := a.openAsset(ctx, &f, maxBytes())
	if e != nil {
		return nil, e
	}
	defer release()
	// Recheck the grant and the destination after the potentially long download.
	current, c, e := resolve()
	if e != nil {
		return nil, e
	}
	if !a.freshInventory(ctx, target) {
		return nil, conflict("Catalogue à vérifier. Synchronisez la bibliothèque avant de réessayer.")
	}
	if current.ext == "original" {
		current.ext = f.ext
		if _, ticket, e := a.copyRoute(ctx, u, origin, id, format, current, target); e != nil || ticket != str(b, "ticket") {
			return nil, forbidden
		}
	}
	book := a.displayEdition(ctx, decode(current.row["data"]), origin, id, format)
	media := map[string]string{"bd": "BD", "manga": "Manga", "book": "Livre", "audio": "Audio"}[libraryAssetKind(obj(a.policy(u.ID)["rules"]), a.config("classification"), format, current.row, f.ext)]
	replace := strings.NewReplacer("{titre}", str(book, "title"), "{auteur}", str(book, "author"), "{annee}", str(book, "year"), "{format}", media, "{lecteur}", u.Name)
	name := fileStem(replace.Replace(first(str(c, "template"), "{auteur} - {titre}"))) + " [LV-" + digest(id)[:12] + "]." + f.ext
	delivery, e := a.publishLibraryFile(ctx, target, c, file, name, f.ext)
	if e != nil {
		return nil, e
	}
	// Remember the handoff, even if the caller disconnects during indexing.
	err := a.write(context.WithoutCancel(ctx), func(tx *sql.Tx) error {
		if _, e := tx.Exec("INSERT OR REPLACE INTO library_transfers(target,book_id,format,updated) VALUES(?,?,?,?)", target, id, format, now()); e != nil {
			return e
		}
		return logEvent(tx, u.ID, "Copie demandée depuis une fiche", target)
	})
	if err != nil {
		return nil, conflict("Fichier transmis. Vérifiez la destination avant de réessayer.")
	}
	return M{"status": delivery.status}, nil
}
