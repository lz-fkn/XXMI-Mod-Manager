package gamebanana

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type CharacterEntry struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	IconURL string `json:"icon_url"`
}

type categoryNode struct {
	ID       int            `json:"_idRow"`
	Name     string         `json:"_sName"`
	IconURL  string         `json:"_sIconUrl"`
	ParentID int            `json:"_idParentRow"`
	Children []categoryNode `json:"_aChildren"`
}

var characterPaths = map[string][]string{
	"ZZMI": {"Character Skins"},
	"GIMI": {"Skins", "Characters"},
	"HIMI": {"Skins", "Characters"},
	"SRMI": {"Skins", "Characters"},
	"WWMI": {"Skins"},
	"EFMI": {"Skins", "Operators"},
}

func gameIDForLoader(loader string) (int, bool) {
	for _, game := range knownGames {
		if game.Loader == loader {
			return game.GBID, true
		}
	}
	return 0, false
}

func FetchCharacters(loader string) ([]CharacterEntry, error) {
	gameID, ok := gameIDForLoader(loader)
	if !ok {
		return nil, fmt.Errorf("unknown loader: %s", loader)
	}

	path, ok := characterPaths[loader]
	if !ok {
		return nil, fmt.Errorf("no character category path configured for %s", loader)
	}

	client := &http.Client{Timeout: 20 * time.Second}
	url := fmt.Sprintf(
		"https://gamebanana.com/apiv11/Util/ModCategory/NestedStructure?_idGameRow=%d",
		gameID,
	)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("could not build character request: %w", err)
	}
	req.Header.Set("User-Agent", "XXMI-Mod-Manager/"+loader)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("character request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("character request returned %s", resp.Status)
	}

	var roots []categoryNode
	if err := json.NewDecoder(resp.Body).Decode(&roots); err != nil {
		return nil, fmt.Errorf("could not parse character tree: %w", err)
	}

	node, ok := findCategoryPath(roots, path)
	if !ok {
		return nil, fmt.Errorf("character category path not found for %s", loader)
	}

	characters := make([]CharacterEntry, 0, len(node.Children))

	var collect func(nodes []categoryNode)
	collect = func(nodes []categoryNode) {
		for _, child := range nodes {
			name := strings.TrimSpace(child.Name)
			if name != "" {
				characters = append(characters, CharacterEntry{
					ID:      child.ID,
					Name:    name,
					IconURL: child.IconURL,
				})
			}
			if len(child.Children) > 0 {
				collect(child.Children)
			}
		}
	}

	collect(node.Children)
	return characters, nil
}

func findCategoryPath(roots []categoryNode, path []string) (categoryNode, bool) {
	if len(path) == 0 {
		return categoryNode{}, false
	}

	current := roots
	var found categoryNode
	for i, segment := range path {
		matched := false
		for _, node := range current {
			if strings.EqualFold(strings.TrimSpace(node.Name), segment) {
				found = node
				current = node.Children
				matched = true
				break
			}
		}
		if !matched {
			return categoryNode{}, false
		}
		if i == len(path)-1 {
			return found, true
		}
	}

	return categoryNode{}, false
}
