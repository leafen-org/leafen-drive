package webcopy

// comesIn copies how a slide comes in after the one before it (its
// transition), as the page plays it, and says whether this is it: which kind
// it is, the way it goes and how long it takes. A sound played with it stays
// behind, and when a show goes on by itself.
//
// One newer programs added is given in two forms (mc:AlternateContent), the
// newer said to be how long and the older for what the newer isn't known to.
// Both come along: the page takes the time of the one and the kind of the
// other.
func comesIn(part *cut, found *element) (verdict, bool) {
	depth := len(part.path)
	if depth == 2 && found.name == "AlternateContent" {
		// What else is given in two forms here stays behind, and then this.
		found.only()
		return await, true
	}
	at := 1
	if depth > 1 && part.path[1] == "AlternateContent" {
		at = 3
	}
	switch {
	case at == 3 && depth == 3:
		if found.name != "Choice" && found.name != "Fallback" {
			return drop, true
		}
		found.only("Requires")
		return keep, true
	case depth == at+1 && found.name == "transition":
		found.only("spd", "dur")
		return hold, true
	case depth == at+2 && part.path[at] == "transition":
		if !transitions[found.name] {
			return drop, true
		}
		found.only("dir", "orient", "thruBlk")
		return bare, true
	}
	return drop, at == 3
}

// transitions are the kinds there are by the format's own first list.
var transitions = map[string]bool{
	"blinds": true, "checker": true, "circle": true, "comb": true, "cover": true, "cut": true, "diamond": true,
	"dissolve": true, "fade": true, "newsflash": true, "plus": true, "pull": true, "push": true, "random": true,
	"randomBar": true, "split": true, "strips": true, "wedge": true, "wheel": true, "wipe": true, "zoom": true,
}
