package sample

import "encoding/json"

type user struct {
	Name     string          `json: "name"`                 // want `the struct tag is malformed; write key:"value", with a space before the next key`
	Email    string          `json:"email",xml:"email"`     // want `the struct tag is malformed; write key:"value", with a space before the next key`
	Phone    string          `json:"phone,omitemtpy"`       // want `json has no option "omitemtpy"`
	Address  string          `json:"address" json:"street"` // want `the tag has json twice, and only the first one counts`
	City     string          `json:"city"`
	Town     string          `json:"city"`                       // want `another field has the name "city" for json too`
	A, B     string          `json:"both"`                       // want `another field has the name "both" for json too`
	Password string          `json:"-,omitempty"`                // want `with an option after it, - is the name of the field for json; write only - to leave it out`
	secret   string          `json:"secret"`                     // want `json does not see secret, which is not exported`
	Age      int             `default:"ten"`                     // want `"ten" is not a value of the type of the field`
	Active   bool            `default:"maybe"`                   // want `"maybe" is not a value of the type of the field`
	Ratio    float64         `default:"half"`                    // want `"half" is not a value of the type of the field`
	Level    uint8           `default:"-1"`                      // want `"-1" is not a value of the type of the field`
	Notes    string          `yaml:"notes,omitblank"`            // want `yaml has no option "omitblank"`
	Key      string          `toml:"key,omitempy" xml:"key,atr"` // want `toml has no option "omitempy"` `xml has no option "atr"`
	Raw      json.RawMessage `name`                              // want `the struct tag is malformed; write key:"value", with a space before the next key`
	Tag      int             `asn1:"optional,tag:x"`             // want `asn1 has no option "tag:x"`
}
