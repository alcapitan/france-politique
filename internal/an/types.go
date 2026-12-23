package an

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// String handles Assemblée nationale XML->JSON string quirks:
// - plain string: "PA1234"
// - null: null
// - empty object: {}
// - xsi:nil object: {"@xmlns:xsi": "...", "@xsi:nil": "true"}
// - text-wrapped object: {"@xsi:type": "IdActeur_type", "#text": "PA1234"}
type String string

func (s *String) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = ""
		return nil
	}
	if trimmed[0] == '"' {
		var str string
		if err := json.Unmarshal(trimmed, &str); err != nil {
			return err
		}
		*s = String(strings.TrimSpace(str))
		return nil
	}
	if trimmed[0] == '{' {
		var obj struct {
			Nil  string `json:"@xsi:nil"`
			Text string `json:"#text"`
		}
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			// Fallback: ignore unexpected nested object for string field
			*s = ""
			return nil
		}
		if obj.Nil == "true" {
			*s = ""
			return nil
		}
		*s = String(strings.TrimSpace(obj.Text))
		return nil
	}
	// Numbers/booleans serialized as primitives
	*s = String(strings.TrimSpace(string(trimmed)))
	return nil
}

func (s String) Ptr() *string {
	v := string(s)
	if v == "" {
		return nil
	}
	return &v
}

func (s String) Str() string {
	return string(s)
}

func (s String) Int16Ptr() *int16 {
	v := strings.TrimSpace(string(s))
	if v == "" {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 16)
	if err != nil {
		return nil
	}
	res := int16(n)
	return &res
}

func (s String) Int32() int32 {
	v := strings.TrimSpace(string(s))
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0
	}
	return int32(n)
}

func (s String) BoolPtr() *bool {
	v := strings.ToLower(strings.TrimSpace(string(s)))
	switch v {
	case "1", "true", "oui":
		b := true
		return &b
	case "0", "false", "non":
		b := false
		return &b
	default:
		return nil
	}
}

func (s String) DatePtr() *time.Time {
	v := strings.TrimSpace(string(s))
	if v == "" {
		return nil
	}
	layouts := []string{
		"2006-01-02",
		"2006-01-02T15:04:05.000-07:00",
		time.RFC3339,
		"2006-01-02 15:04:05",
		"02/01/2006",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, v); err == nil {
			d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			return &d
		}
	}
	return nil
}

func (s String) TimePtr() *time.Time {
	v := strings.TrimSpace(string(s))
	if v == "" {
		return nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000-07:00",
		"2006-01-02T15:04:05-07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"20060102150405000", // Syceron dateSeance format
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, v); err == nil {
			return &t
		}
	}
	return nil
}

// OneOrMany handles XML->JSON polymorphism where 1 element is a JSON object
// and N elements are a JSON array. Null and empty objects yield an empty slice.
type OneOrMany[T any] []T

func (o *OneOrMany[T]) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("{}")) {
		*o = nil
		return nil
	}
	if trimmed[0] == '[' {
		var slice []T
		if err := json.Unmarshal(trimmed, &slice); err != nil {
			return err
		}
		*o = slice
		return nil
	}
	var single T
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return err
	}
	*o = []T{single}
	return nil
}
