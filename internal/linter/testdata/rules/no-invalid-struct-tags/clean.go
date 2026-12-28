package sample

import "time"

type _record struct {
	_struct bool `codec:",omitempty"`

	ID      int            `json:"id" yaml:"id" xml:"id,attr" db:"id,primary"`
	Same    int            `xml:"id"`
	Name    string         `json:",omitempty"`
	Skip    string         `json:"-" yaml:"-" xml:"-"`
	skipped string         `json:"-"`
	Dash    string         `json:"-,"`
	Zero    time.Time      `json:"zero,omitzero"`
	When    time.Time      `json:"when,format:'2006-01-02, 15:04'"`
	Meta    meta           `json:",inline" yaml:",inline" mapstructure:",squash"`
	Rest    map[string]any `json:",unknown"`
	Count   int            `json:"count,string" default:"10"`
	Port    int            `default:"${PORT}"`
	On      bool           `default:"true"`
	Wait    time.Duration  `default:"5s"`
	Title   string         `validate:"required,anything=1" custom:"a b c"`
	Seq     []int          `asn1:"explicit,tag:0,optional,default:-1" cbor:"1,keyasint"`
	Spaced  string         `json:"spaced"  yaml:"spaced"`
	Empty   string         ``
	None    string
	Quoted  string "json:\"quoted,omitempty\""
}

type meta struct {
	*time.Time `json:"id"`
}

// XMLName has the name of the element itself.
type titled struct {
	XMLName xml.Name `xml:"title"`
	Title   string   `xml:"title"`
}
