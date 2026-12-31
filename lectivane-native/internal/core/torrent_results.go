package core

import (
	"cmp"
	"strings"
)

// Identity is local to this result set. Do not equate unrelated releases
// by filename, length, uploader, or a truncated v2 hash.
func torrentIdentity(r M) string {
	if r["source"] != "torrent" {
		return ""
	}
	h := strings.ToLower(str(r, "infoHash"))
	v1, v2 := magnetHashes(str(r, "url"))
	if h == "" {
		h = first(v1, v2)
	} else if (v1 != "" || v2 != "") && h != v1 && h != v2 {
		return ""
	}
	if !torrentHashRE.MatchString(h) || strings.Trim(h, "0") == "" {
		return ""
	}
	return h
}

type proposedOffer struct {
	candidate
	ticket ticket
}

func (o proposedOffer) tier() int {
	switch {
	case o.ticket.distant:
		return 0
	case yes(o.row["otherFormat"]):
		return 1
	case o.strict:
		return 3
	default:
		return 2
	}
}

// Only compare offers that independently passed rights and source checks.
// Keep one complete row (including its original permissions and client).
// Automatic selection still sees all evidence, including ambiguities.
func distinctOffers(options []proposedOffer) []proposedOffer {
	seen := map[string]int{}
	out := options[:0]
	for _, o := range options {
		if id := torrentIdentity(o.ticket.data); id != "" {
			if i, found := seen[id]; found {
				prev := out[i]
				if cmp.Or(cmp.Compare(o.tier(), prev.tier()), cmp.Compare(o.score, prev.score), cmp.Compare(number(o.row["seeds"]), number(prev.row["seeds"]))) > 0 {
					out[i] = o
				}
				continue
			}
			seen[id] = len(out)
		}
		out = append(out, o)
	}
	return out
}
