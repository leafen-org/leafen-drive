package v3

import (
	"net/http"
	"slices"
	"strings"
)

// An installed app that uses the drive as a person learns who is there by
// name and ID, never by address, as one asking for itself does (appAnswer)
// and as one that reads the person's pages: the review of its install and the
// person who lets it say nothing of others' addresses. The field is there,
// empty, and named in "leafenWithheld"; the person's own address stays, and
// what an app keeps of its own with an item (properties, appProperties) is
// told as it is. A person's key and an agent read them as before.

// appPersonAnswer is an answer to an app that asks as a person.
func appPersonAnswer(response http.ResponseWriter, request *http.Request, own string) *appAnswer {
	bytes := request.URL.Query().Get("alt") == "media" || strings.HasSuffix(request.URL.Path, "/export")
	return &appAnswer{ResponseWriter: response, bytes: bytes, tells: func(value any) { withoutAddresses(value, own) }}
}

// saysAddress says whether a field holds someone's address, or their name,
// which is their address for want of one.
func saysAddress(name string) bool {
	return strings.Contains(strings.ToLower(name), "email") || name == "displayName"
}

// withoutAddresses empties the addresses in an answer but own.
func withoutAddresses(value any, own string) {
	others := func(text string) bool {
		return !strings.EqualFold(text, own) && strings.Contains(text, "@") && !strings.ContainsAny(text, " \n\t<>")
	}
	switch held := value.(type) {
	case []any:
		for _, each := range held {
			withoutAddresses(each, own)
		}
	case map[string]any:
		withheld := []string{}
		for name, each := range held {
			switch each := each.(type) {
			case string:
				if saysAddress(name) && others(each) {
					held[name] = ""
					withheld = append(withheld, name)
				}
			case []any:
				if !saysAddress(name) {
					withoutAddresses(each, own)
					continue
				}
				kept := slices.DeleteFunc(slices.Clone(each), func(one any) bool {
					text, ok := one.(string)
					return ok && others(text)
				})
				if len(kept) < len(each) {
					held[name] = kept
					withheld = append(withheld, name)
				}
			default:
				if name != "properties" && name != "appProperties" {
					withoutAddresses(each, own)
				}
			}
		}
		if len(withheld) > 0 {
			slices.Sort(withheld)
			held["leafenWithheld"] = withheld
		}
	}
}
