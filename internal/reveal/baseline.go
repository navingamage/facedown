package reveal

import "strings"

// Known is a finding that was there when a team started checking.
type Known struct {
	ID    string `json:"id"`
	Lang  string `json:"lang,omitempty"`
	Where string `json:"where"`
	Word  string `json:"word"`
}

func (r *Result) known(f Finding) Known {
	return Known{ID: r.ID, Lang: r.Lang, Where: f.Where, Word: strings.ToLower(f.Word)}
}

// Baseline lists everything that is found now.
func (r *Report) Baseline() []Known {
	out := []Known{}
	for _, x := range r.Results {
		for _, f := range x.Findings {
			out = append(out, x.known(f))
		}
	}
	return out
}

// Without leaves out what a baseline already has, so that only new findings
// stop a release, and counts what has been put right since.
func (r *Report) Without(list []Known) {
	left := map[Known]bool{}
	for _, k := range list {
		left[k] = true
	}
	had := len(left)
	found := map[Known]bool{}
	for _, x := range r.Results {
		kept := []Finding{}
		for _, f := range x.Findings {
			if k := x.known(f); left[k] {
				found[k] = true
				r.Known++
			} else {
				kept = append(kept, f)
			}
		}
		x.Findings = kept
		if len(kept) == 0 || x.OnlyNameless() {
			x.Instead = ""
		}
	}
	r.Settled = had - len(found)
}
