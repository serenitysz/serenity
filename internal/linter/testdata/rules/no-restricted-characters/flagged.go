package café // want `name "café" has "é", which is not allowed; use another name`

import straße "path" // want `name "straße" has "ß", which is not allowed; use another name`

const (
	größe      = 1    // want `name "größe" has "ß", which is not allowed; use another name`
	first, uné = 1, 2 // want `name "uné" has "é", which is not allowed; use another name`
)

var maß__ = straße.Base("é") // want `name "maß__" has "ß", which is not allowed; use another name`

type élan struct { // want `name "élan" has "é", which is not allowed; use another name`
	größe, name string // want `name "größe" has "ß", which is not allowed; use another name`
	largué      int    // want `name "largué" has "é", which is not allowed; use another name`
}

type caché[É any, é any] interface { // want `name "caché" has "é", which is not allowed; use another name` `name "é" has "é", which is not allowed; use another name`
	fermé(clé string) (résumé string) // want `name "fermé" has "é", which is not allowed; use another name` `name "clé" has "é", which is not allowed; use another name` `name "résumé" has "é", which is not allowed; use another name`
}

func (é *élan) fermé(clé string) (trouvé bool) { // want `name "é" has "é", which is not allowed; use another name` `name "fermé" has "é", which is not allowed; use another name` `name "clé" has "é", which is not allowed; use another name` `name "trouvé" has "é", which is not allowed; use another name`
	maß, second := 1, 2 // want `name "maß" has "ß", which is not allowed; use another name`

	for été, value := range []int{maß} { // want `name "été" has "é", which is not allowed; use another name`
		_, _ = été, value
	}

	if né := second; né > 1 { // want `name "né" has "é", which is not allowed; use another name`
		return true
	}

	switch typé := any(second).(type) { // want `name "typé" has "é", which is not allowed; use another name`
	case int:
		_ = typé
	}

	_ = func(année int) {} // want `name "année" has "é", which is not allowed; use another name`

	const __mois = 5 // want `name "__mois" has "__", which is not allowed; use another name`

	return false
}

func __init__() {} // want `name "__init__" has "__", which is not allowed; use another name`
