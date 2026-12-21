package runtime

// ValidAssetKind checks catalog categories shared by generation, upload and project import.
func ValidAssetKind(kind string) bool {
	return kind == "character" || kind == "location" || kind == "prop" || kind == "unclassified"
}
