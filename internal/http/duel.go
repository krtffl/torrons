package http

import "strings"

// duelClass is the arena where a product meets others of its type.
func duelClass(typeId string) string {
	if strings.TrimSpace(typeId) == "" {
		return ""
	}
	return "arena-" + typeId
}
