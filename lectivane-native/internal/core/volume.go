package core

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const maxVolumes = 2000

var volumeRE = regexp.MustCompile(`^[0-9]{1,6}(?:[.,][0-9]{1,6})?$`)

// Never treat a bare year or a trailing digit as a series number.
var volumeTitle = regexp.MustCompile(`(?i)^(.+?)[\s,.:;#\-–—(\[]+(?:tome|vol(?:ume)?|t)\.?\s*([0-9]{1,4}(?:[.,][0-9]+)?)(?:$|[\s:;)\]–—]|[.]\s)`)
var volumeRange = regexp.MustCompile(`(?i)(?:tome|vol(?:ume)?|t)\.?\s*[0-9]+(?:[.,]\d+)?\s*(?:[-–—/&+]|à |et )\s*\d`)

func volumeNumber(s string) string {
	s = strings.TrimSpace(s)
	if !volumeRE.MatchString(s) {
		return ""
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil || n > maxVolumes {
		return ""
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

func collectionID(name string) string { return digest(canonical(name)) }

func (item atomEntry) addSeries(b M) {
	name, pos := first(item.Series.Name, item.Series.Value), first(item.Series.Index, item.SeriesIndex)
	for _, m := range item.Meta {
		switch first(m.Property, m.Name) {
		case "belongs-to-collection":
			// Group positions may precede the collection and may refer to a different one.
			ref := strings.TrimPrefix(m.ID, "#")
			isSeries := true
			index := ""
			for _, other := range item.Meta {
				if strings.TrimPrefix(other.Refines, "#") != ref {
					continue
				}
				switch other.Property {
				case "collection-type":
					isSeries = strings.TrimSpace(other.Value) == "series"
				case "group-position":
					index = first(other.Value, other.Content)
				}
			}
			if isSeries && (name == "" || index != "") {
				name, pos = first(m.Value, m.Content), index
			}
		case "calibre:series":
			name = first(m.Content, m.Value)
		case "calibre:series_index":
			pos = first(m.Content, m.Value)
		}
	}
	if name != "" {
		b["seriesName"], b["seriesNumber"] = name, pos
	}
}

func setSeries(b M) {
	name, pos := limit(b["seriesName"], 180), volumeNumber(str(b, "seriesNumber"))
	if name == "" || pos == "" {
		title := str(b, "title")
		if m := volumeTitle.FindStringSubmatch(title); m != nil && !volumeRange.MatchString(title) && strings.IndexFunc(m[1], unicode.IsLetter) >= 0 {
			if name == "" {
				name = limit(m[1], 180)
			}
			if pos == "" && canonical(name) == canonical(m[1]) {
				pos = volumeNumber(m[2])
			}
		}
	}
	if canonical(name) == "" {
		for _, k := range []string{"seriesName", "seriesNumber", "seriesTotal", "seriesId"} {
			delete(b, k)
		}
		return
	}
	b["seriesName"], b["seriesNumber"], b["seriesId"] = name, pos, collectionID(name)
	if n := number(b["seriesTotal"]); n < 1 || n > maxVolumes {
		delete(b, "seriesTotal")
	}
}
