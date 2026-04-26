package kafka

import _ "embed"

//go:embed schema/link_update.avsc
var linkUpdateSchema string

func LinkUpdateSchema() string {
	return linkUpdateSchema
}
