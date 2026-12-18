package main

import (
	"encoding/json"
	"io"
	"os"
)

func main() {
	input, _ := io.ReadAll(os.Stdin)
	json.NewEncoder(os.Stdout).Encode(string(input))
}
