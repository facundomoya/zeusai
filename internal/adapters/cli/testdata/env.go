package main

import (
	"encoding/json"
	"os"
)

func main() {
	json.NewEncoder(os.Stdout).Encode(os.Getenv("ZEUS_TEST_VALUE"))
}
