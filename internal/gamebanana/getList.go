package gamebanana

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	indexURLPattern = "https://gamebanana.com/apiv11/Mod/Index?_aFilters%%5BGeneric_Game%%5D=%d&_nPage=%d&_nPerpage=%d"
	listProps       = "_sName,_sText,_sProfileUrl,_aPreviewMedia,_aFiles,_aGame,_aCategory,_aSuperCategory,_bIsNsfw,_nLikeCount,_nDownloadCount,_nViewCount"
	listPerpage     = 30
	listWorkers     = 5
	listTimeout     = 20 * time.Second
)

var allowedSorts = map[string]string{
	"":                       "",
	"newest":                 "Generic_Newest",
	"most_liked":             "Generic_MostLiked",
	"most_downloaded":        "Generic_MostDownloaded",
	"most_viewed":            "Generic_MostViewed",
	"Generic_MostLiked":      "Generic_MostLiked",
	"Generic_MostDownloaded": "Generic_MostDownloaded",
	"Generic_MostViewed":     "Generic_MostViewed",
	"Generic_Newest":         "Generic_Newest",
}

type ListedMod struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	SourceURL         string `json:"source_url"`
	ImageURL          string `json:"image_url"`
	ThumbURL          string `json:"thumb_url"`
	CategoryID        int    `json:"category_id"`
	CategoryName      string `json:"category_name"`
	SuperCategoryName string `json:"super_category_name"`
	IsNSFW            bool   `json:"is_nsfw"`
	FileCount         int    `json:"file_count"`
	LikeCount         int    `json:"like_count"`
	DownloadCount     int    `json:"download_count"`
	ViewCount         int    `json:"view_count"`
}

type ModListPage struct {
	Mods    []ListedMod `json:"mods"`
	Page    int         `json:"page"`
	Total   int         `json:"total"`
	HasMore bool        `json:"has_more"`
}

type subfeedResponse struct {
	Metadata struct {
		RecordCount int `json:"_nRecordCount"`
		Perpage     int `json:"_nPerpage"`
	} `json:"_aMetadata"`
	Records []map[string]interface{} `json:"_aRecords"`
}

func fetchListJSON(url, loader string, target interface{}) error {
	client := &http.Client{Timeout: listTimeout}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("[explore] could not build request: %w", err)
	}
	req.Header.Set("User-Agent", "XXMI-Mod-Manager/"+loader)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("[explore] connection error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("[explore] api returned status: %d", resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("[explore] failed to parse response: %w", err)
	}
	return nil
}

func extractPreviewURLs(preview map[string]interface{}) (string, string) {
	images, ok := preview["_aImages"].([]interface{})
	if !ok || len(images) == 0 {
		return "", ""
	}
	first, ok := images[0].(map[string]interface{})
	if !ok {
		return "", ""
	}

	base := strings.ReplaceAll(getString(first, "_sBaseUrl"), "\\/", "/")
	file := getString(first, "_sFile")
	if base == "" || file == "" {
		return "", ""
	}

	fullURL := fmt.Sprintf("%s/%s", base, file)
	thumbFile := getString(first, "_sFile530")
	if thumbFile == "" {
		thumbFile = getString(first, "_sFile220")
	}
	if thumbFile == "" {
		return fullURL, fullURL
	}
	return fullURL, fmt.Sprintf("%s/%s", base, thumbFile)
}

func fetchListedModDetail(id int, loader string) (ListedMod, error) {
	url := fmt.Sprintf("%s%d?_csvProperties=%s", baseURL, id, listProps)
	var raw ModResponse
	if err := fetchListJSON(url, loader, &raw); err != nil {
		return ListedMod{}, err
	}

	fullURL, thumbURL := extractPreviewURLs(raw.Preview)
	return ListedMod{
		ID:                id,
		Name:              raw.Name,
		Description:       raw.Description,
		SourceURL:         strings.ReplaceAll(raw.ProfileURL, "\\/", "/"),
		ImageURL:          fullURL,
		ThumbURL:          thumbURL,
		CategoryID:        raw.Category.ID,
		CategoryName:      raw.Category.Name,
		SuperCategoryName: raw.SuperCategory.Name,
		IsNSFW:            raw.IsNSFW || raw.HasContentRatings,
		FileCount:         len(raw.Files),
		LikeCount:         raw.LikeCount,
		DownloadCount:     raw.DownloadCount,
		ViewCount:         raw.ViewCount,
	}, nil
}

func categoryIDFromProfileURL(url string) int {
	parts := strings.Split(strings.TrimRight(strings.ReplaceAll(url, "\\/", "/"), "/"), "/")
	if len(parts) == 0 {
		return 0
	}
	id, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return 0
	}
	return id
}

func buildIndexURL(gameID, page int, sort, search string, categoryID int) string {
	search = strings.TrimSpace(search)
	if search != "" {
		url := fmt.Sprintf("https://gamebanana.com/apiv11/Util/Search/Results?_sModelName=Mod&_idGameRow=%d&_nPage=%d&_nPerpage=%d&_sSearchString=%s", gameID, page, listPerpage, urlQueryEscape(search))
		return url
	}

	url := fmt.Sprintf(indexURLPattern, gameID, page, listPerpage)
	if sortAlias, ok := allowedSorts[sort]; ok && sortAlias != "" {
		url += "&_sSort=" + sortAlias
	}
	if categoryID > 0 {
		url += fmt.Sprintf("&_aFilters%%5BGeneric_Category%%5D=%d", categoryID)
	}
	return url
}

func urlQueryEscape(s string) string {
	r := strings.NewReplacer(" ", "%20", "#", "%23", "&", "%26", "+", "%2B", "%", "%25", "?", "%3F")
	return r.Replace(s)
}

func fetchListPage(gameID, page int, loader, sort, search string, categoryID int) (ModListPage, []int, map[int]ListedMod, error) {
	url := buildIndexURL(gameID, page, sort, search, categoryID)
	var feed subfeedResponse
	if err := fetchListJSON(url, loader, &feed); err != nil {
		return ModListPage{}, nil, nil, err
	}

	perpage := feed.Metadata.Perpage
	if perpage <= 0 {
		perpage = listPerpage
	}
	total := feed.Metadata.RecordCount
	if total <= 0 {
		total = len(feed.Records)
	}

	ids := make([]int, 0, len(feed.Records))
	fallbacks := make(map[int]ListedMod, len(feed.Records))
	for _, rec := range feed.Records {
		id := int(getFloat(rec, "_idRow"))
		if id <= 0 {
			continue
		}
		fullURL, thumbURL := extractPreviewURLs(asMap(rec["_aPreviewMedia"]))
		sub := asMap(rec["_aSubCategory"])
		root := asMap(rec["_aRootCategory"])
		catName := getString(sub, "_sName")
		superName := getString(root, "_sName")
		catID := categoryIDFromProfileURL(getString(sub, "_sProfileUrl"))
		if catID == 0 && categoryID > 0 {
			catID = categoryID
		}
		fallbacks[id] = ListedMod{
			ID:                id,
			Name:              getString(rec, "_sName"),
			SourceURL:         strings.ReplaceAll(getString(rec, "_sProfileUrl"), "\\/", "/"),
			ImageURL:          fullURL,
			ThumbURL:          thumbURL,
			CategoryID:        catID,
			CategoryName:      catName,
			SuperCategoryName: superName,
			IsNSFW:            rec["_bHasContentRatings"] == true,
			LikeCount:         int(getFloat(rec, "_nLikeCount")),
			DownloadCount:     int(getFloat(rec, "_nDownloadCount")),
			ViewCount:         int(getFloat(rec, "_nViewCount")),
		}
		ids = append(ids, id)
	}

	return ModListPage{
		Page:    page,
		Total:   total,
		HasMore: page*perpage < total && len(ids) > 0,
	}, ids, fallbacks, nil
}

func hydrateMods(ids []int, fallbacks map[int]ListedMod, loader string) []ListedMod {
	details := make(map[int]ListedMod, len(ids))
	jobs := make(chan int, len(ids))
	for _, id := range ids {
		jobs <- id
	}
	close(jobs)

	var wg sync.WaitGroup
	workers := listWorkers
	if len(ids) < workers {
		workers = len(ids)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				detail, err := fetchListedModDetail(id, loader)
				if err != nil {
					continue
				}
				if fb, ok := fallbacks[id]; ok {
					if detail.SourceURL == "" {
						detail.SourceURL = fb.SourceURL
					}
					if detail.ImageURL == "" {
						detail.ImageURL = fb.ImageURL
					}
					if detail.ThumbURL == "" {
						detail.ThumbURL = fb.ThumbURL
					}
					if detail.CategoryID == 0 {
						detail.CategoryID = fb.CategoryID
					}
					if detail.CategoryName == "" {
						detail.CategoryName = fb.CategoryName
					}
					if detail.SuperCategoryName == "" {
						detail.SuperCategoryName = fb.SuperCategoryName
					}
					if detail.LikeCount == 0 {
						detail.LikeCount = fb.LikeCount
					}
					if detail.DownloadCount == 0 {
						detail.DownloadCount = fb.DownloadCount
					}
					if detail.ViewCount == 0 {
						detail.ViewCount = fb.ViewCount
					}
					if fb.IsNSFW {
						detail.IsNSFW = true
					}
				}
				details[id] = detail
			}
		}()
	}
	wg.Wait()

	mods := make([]ListedMod, 0, len(ids))
	for _, id := range ids {
		mod := details[id]
		if mod.ID == 0 {
			mod = fallbacks[id]
		}
		if mod.SourceURL == "" {
			mod.SourceURL = fmt.Sprintf("https://gamebanana.com/mods/%s", strconv.Itoa(id))
		}
		mods = append(mods, mod)
	}
	return mods
}

func FetchModList(page int, loader, sort, search string, categoryID int) (ModListPage, error) {
	gameID, ok := gameIDForLoader(loader)
	if !ok {
		return ModListPage{}, fmt.Errorf("[explore] unknown loader: %s", loader)
	}
	if page < 1 {
		page = 1
	}

	meta, ids, fallbacks, err := fetchListPage(gameID, page, loader, sort, search, categoryID)
	if err != nil {
		return ModListPage{}, err
	}

	mods := hydrateMods(ids, fallbacks, loader)
	meta.Mods = mods
	return meta, nil
}
func asMap(value interface{}) map[string]interface{} {
	if m, ok := value.(map[string]interface{}); ok {
		return m
	}
	return map[string]interface{}{}
}

func ScanModListPage(page int, loader, sort string) (ModListPage, error) {
	gameID, ok := gameIDForLoader(loader)
	if !ok {
		return ModListPage{}, fmt.Errorf("[explore] unknown loader: %s", loader)
	}
	if page < 1 {
		page = 1
	}

	meta, ids, fallbacks, err := fetchListPage(gameID, page, loader, sort, "", 0)
	if err != nil {
		return ModListPage{}, err
	}
	mods := make([]ListedMod, 0, len(ids))
	for _, id := range ids {
		mods = append(mods, fallbacks[id])
	}
	meta.Mods = mods
	return meta, nil
}

func HydrateMods(mods []ListedMod, loader string) []ListedMod {
	ids := make([]int, 0, len(mods))
	fallbacks := make(map[int]ListedMod, len(mods))
	for _, mod := range mods {
		ids = append(ids, mod.ID)
		fallbacks[mod.ID] = mod
	}
	return hydrateMods(ids, fallbacks, loader)
}
