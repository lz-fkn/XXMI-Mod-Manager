package main

import (
	"testing"

	"xxmimm/internal/gamebanana"
)

// test with go test -v gbapi_test.go

const (
	correctUrl   = "https://gamebanana.com/mods/580958"
	incorrectUrl = "https://gamebanana.com/mods/581336"
	nonGbUrl     = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	testLoader   = "ZZMI"

	// might change, but unlikely, given how old the mod is.
	expectedName     = "Pulchra Mask-less"
	expectedFilename = "pulchra_mask-less_c9df9.7z"
	expectedMD5      = "646e00bcd757270ff4a06bc4d24ff810"
	expectedSize     = int64(825)
)

// non gamebanana url test
func TestNonGbUrl(test *testing.T) {
	_, errStr := gamebanana.FetchModInfo(nonGbUrl, testLoader)

	if errStr != "[gbapi] not a mod url" {
		test.Fatalf("what the hell just happened... : %s", errStr)
	}

}

// correct mod test
func TestCorrectUrl(test *testing.T) {
	data, errStr := gamebanana.FetchModInfo(correctUrl, testLoader)

	if errStr != "" {
		test.Fatalf("GbApi Error: %s", errStr)
	}

	mod := data.(gamebanana.ModData)

	if mod.Name != expectedName {
		test.Errorf("Expected name: %s, got: %s", expectedName, mod.Name)
	}

	if mod.Files[0].Name != expectedFilename {
		test.Errorf("Expected filename: %s, got: %s", expectedFilename, mod.Files[0].Name)
	}

	if mod.Files[0].MD5 != expectedMD5 {
		test.Errorf("Expected MD5: %s, got: %s", expectedMD5, mod.Files[0].MD5)
	}

	if mod.Files[0].Size != expectedSize {
		test.Errorf("Expected size: %d, got: %d", expectedSize, mod.Files[0].Size)
	}
}

// incorrect mod test (stupid and unrealistic one)
func TestIncorrectUrl(test *testing.T) {
	data, errStr := gamebanana.FetchModInfo(incorrectUrl, testLoader)

	if errStr != "" {
		test.Fatalf("GbApi Error: %s", errStr)
	}

	mod := data.(gamebanana.ModData)

	if mod.Name == expectedName {
		test.Errorf("Unexpected name: %s", mod.Name)
	}

	if mod.Files[0].Name == expectedFilename {
		test.Errorf("Unexpected filename: %s", mod.Files[0].Name)
	}

	if mod.Files[0].MD5 == expectedMD5 {
		test.Errorf("Unexpected MD5: %s", mod.Files[0].MD5)
	}

	if mod.Files[0].Size == expectedSize {
		test.Errorf("Unexpected size: %d", mod.Files[0].Size)
	}
}
