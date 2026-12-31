// Package argus holds what the binary embeds from the top of the repository.
package argus

import _ "embed"

// ConfigTemplate is the annotated config.yaml a new install starts from: argus generate and argus setup write it on
// Raspberry Pi OS, and the card image has it on its boot partition.
//
//go:embed config.yaml
var ConfigTemplate string
