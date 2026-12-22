package main

import (
	_ "embed"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/entry"
)

//go:embed config.example.toml
var configExample string

//go:embed answer/answer.json
var bundledAnswers string

func init() {
	assets.ConfigExample = configExample
	assets.Answers = bundledAnswers
}

func main() {
	entry.Run()
}
