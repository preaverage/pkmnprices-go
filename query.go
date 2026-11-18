package pkmnprices

import (
	"net/url"
	"strconv"
	"strings"
)

// query builds a query string, leaving out every value that was not set.
type query url.Values

func (q query) text(key, value string) {
	if value != "" {
		url.Values(q).Set(key, value)
	}
}

func (q query) integer(key string, value int) {
	if value != 0 {
		url.Values(q).Set(key, strconv.Itoa(value))
	}
}

func (q query) id(key string, value int64) {
	if value != 0 {
		url.Values(q).Set(key, strconv.FormatInt(value, 10))
	}
}

func (q query) decimal(key string, value float64) {
	if value != 0 {
		url.Values(q).Set(key, strconv.FormatFloat(value, 'f', -1, 64))
	}
}

func (q query) flag(key string, value *bool) {
	if value != nil {
		url.Values(q).Set(key, strconv.FormatBool(*value))
	}
}

func (q query) optionalInteger(key string, value *int) {
	if value != nil {
		url.Values(q).Set(key, strconv.Itoa(*value))
	}
}

// list sends a multi-value filter the way the API reads it: comma-separated.
func (q query) list(key string, values []string) {
	if len(values) > 0 {
		url.Values(q).Set(key, strings.Join(values, ","))
	}
}
