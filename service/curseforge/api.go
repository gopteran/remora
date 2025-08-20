package curseforge

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/go-resty/resty/v2"
)

type ModDetails struct {
	Name        string `json:"name"`
	ID          int    `json:"id"`
	Description string `json:"description"`
	// Add fields that match the API response
}

var APIEndpoint = "https://api.curseforge.com/v1/mods"

func GetModDetails(modId int) (*ModDetails, error) {
	client := resty.New()

	res, err := client.R().
		EnableTrace().
		SetHeader("x-api-key", os.Getenv("CURSEFORGE_API_KEY")).
		Get(fmt.Sprintf("%s/%d", APIEndpoint, modId))

	if err != nil {
		return nil, fmt.Errorf("error fetching mod details: %v", err)
	}

	var modDetails ModDetails
	if err := json.Unmarshal(res.Body(), &modDetails); err != nil {
		return nil, fmt.Errorf("error unmarshalling mod details: %v", err)
	}

	return &modDetails, nil
}
