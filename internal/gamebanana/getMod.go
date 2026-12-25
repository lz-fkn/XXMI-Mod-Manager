package gamebanana

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	baseURL        = "https://gamebanana.com/apiv11/Mod/"
	requestTimeout = 15 * time.Second
)

type GameMapping struct {
	Loader string
	GBID   int
	Name   string
}

var knownGames = []GameMapping{
	{"ZZMI", 19567, "Zenless Zone Zero"},
	{"GIMI", 8552, "Genshin Impact"},
	{"HIMI", 10349, "Honkai Impact 3rd"},
	{"SRMI", 18366, "Honkai Star Rail"},
	{"WWMI", 20357, "Wuthering Waves"},
	{"EFMI", 21842, "Arknights Endfield"},
}

type FileEntry struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	DirectURL   string `json:"direct_url"`
	Size        int64  `json:"size"`
	MD5         string `json:"md5"`
}

type ModData struct {
	Name              string      `json:"name"`
	Description       string      `json:"description"`
	ImageURL          string      `json:"image_url"`
	Files             []FileEntry `json:"files"`
	CategoryID        int         `json:"category_id"`
	CategoryName      string      `json:"category_name"`
	SuperCategoryName string      `json:"super_category_name"`
	IsNSFW            bool        `json:"is_nsfw"`
}

type GameInfo struct {
	ID   int    `json:"_idRow"`
	Name string `json:"_sName"`
}

type CategoryInfo struct {
	ID   int    `json:"_idRow"`
	Name string `json:"_sName"`
}

type ModResponse struct {
	ID                int                      `json:"_idRow"`
	Name              string                   `json:"_sName"`
	Description       string                   `json:"_sText"`
	ProfileURL        string                   `json:"_sProfileUrl"`
	Preview           map[string]interface{}   `json:"_aPreviewMedia"`
	Files             []map[string]interface{} `json:"_aFiles"`
	Game              GameInfo                 `json:"_aGame"`
	Category          CategoryInfo             `json:"_aCategory"`
	SuperCategory     CategoryInfo             `json:"_aSuperCategory"`
	IsNSFW            bool                     `json:"_bIsNsfw"`
	HasContentRatings bool                     `json:"_bHasContentRatings"`
	LikeCount         int                      `json:"_nLikeCount"`
	DownloadCount     int                      `json:"_nDownloadCount"`
	ViewCount         int                      `json:"_nViewCount"`
}

func getDirectURL(dlURL string, client *http.Client) string {
	if dlURL == "" {
		return ""
	}

	resp, err := client.Head(dlURL)
	if err != nil {
		return dlURL
	}
	defer resp.Body.Close()

	return resp.Request.URL.String()
}

func FetchModInfo(modURL string, loader string) (interface{}, string) {
	var expectedGame *GameMapping

	for i := range knownGames {
		if knownGames[i].Loader == loader {
			expectedGame = &knownGames[i]
			break
		}
	}

	if expectedGame == nil {
		return nil, fmt.Sprintf("[gbapi] unknown loader: %s", loader)
	}

	re := regexp.MustCompile(
		`https?://(?:www\.)?gamebanana\.com/mods/(\d+)`,
	)

	matches := re.FindStringSubmatch(modURL)

	if len(matches) < 2 {
		return nil, "[gbapi] not a mod url"
	}

	modID := matches[1]

	props := listProps

	apiURL := fmt.Sprintf(
		"%s%s?_csvProperties=%s",
		baseURL,
		modID,
		props,
	)

	client := &http.Client{
		Timeout: requestTimeout,
	}

	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Sprintf(
			"[gbapi] connection error: %v",
			err,
		)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Sprintf(
			"[gbapi] api returned status: %d",
			resp.StatusCode,
		)
	}

	var raw ModResponse

	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, "[gbapi] failed to parse response"
	}

	if raw.Game.ID == 0 {
		return nil, "[gbapi] mod has no game information"
	}

	if raw.Game.ID != expectedGame.GBID {
		return nil, fmt.Sprintf(
			"[gbapi] mod is for %s, but %s was expected",
			raw.Game.Name,
			expectedGame.Name,
		)
	}

	result := ModData{
		Name:              raw.Name,
		Description:       raw.Description,
		CategoryID:        raw.Category.ID,
		CategoryName:      raw.Category.Name,
		SuperCategoryName: raw.SuperCategory.Name,
		IsNSFW:            raw.IsNSFW || raw.HasContentRatings,
	}

	if images, ok := raw.Preview["_aImages"].([]interface{}); ok && len(images) > 0 {
		if firstImg, ok := images[0].(map[string]interface{}); ok {
			base := getString(firstImg, "_sBaseUrl")
			file := getString(firstImg, "_sFile")

			if base != "" && file != "" {
				base = strings.ReplaceAll(base, "\\/", "/")
				result.ImageURL = fmt.Sprintf("%s/%s", base, file)
			}
		}
	}

	for _, f := range raw.Files {
		dlURL := strings.ReplaceAll(
			getString(f, "_sDownloadUrl"),
			"\\/",
			"/",
		)

		entry := FileEntry{
			ID:          int(getFloat(f, "_idRow")),
			Name:        getString(f, "_sFile"),
			Description: getString(f, "_sDescription"),
			DirectURL:   getDirectURL(dlURL, client),
			Size:        int64(getFloat(f, "_nFilesize")),
			MD5:         getString(f, "_sMd5Checksum"),
		}

		result.Files = append(result.Files, entry)
	}

	return result, ""
}

func getString(m map[string]interface{}, key string) string {
	if val, ok := m[key].(string); ok {
		return val
	}

	return ""
}

func getFloat(m map[string]interface{}, key string) float64 {
	if val, ok := m[key].(float64); ok {
		return val
	}

	return 0
}
