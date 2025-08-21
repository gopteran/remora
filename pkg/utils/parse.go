package utils

import (
	"encoding/json"
)

func ParseJSON(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}
