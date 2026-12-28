package report

import (
	_ "embed"
	"html/template"
	"io"

	"github.com/navingamage/facedown/internal/reveal"
)

//go:embed preview.html
var previewHTML string

var preview = template.Must(template.New("preview").Parse(previewHTML))

type line struct{ Class, Text string }

type phone struct {
	Name  string
	Lines []line
}

// HTML draws every message on two locked phones, for showing to the people who
// write the messages.
func HTML(w io.Writer, r *reveal.Report) error {
	type item struct {
		*reveal.Result
		Phones []phone
	}
	var data struct {
		Summary  string
		Messages []item
	}
	data.Summary = Summary(r)
	for _, x := range r.Results {
		it := item{Result: x}
		for _, name := range []string{"iPhone", "Android"} {
			ph := phone{Name: name}
			for _, p := range x.Parts {
				limit, class := p.IPhone, "text"
				if name == "Android" {
					limit = p.Android
				}
				switch p.Where {
				case "app name", "sender name":
					class = "from"
				case "title", "subject":
					class = "title"
				case "button":
					continue
				}
				ph.Lines = append(ph.Lines, line{class, Cut(p.Text, limit)})
			}
			it.Phones = append(it.Phones, ph)
		}
		data.Messages = append(data.Messages, it)
	}
	return preview.Execute(w, data)
}
