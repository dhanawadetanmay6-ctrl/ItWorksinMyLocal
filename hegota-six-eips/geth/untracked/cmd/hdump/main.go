package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ethereum/go-ethereum/core/rawdb"
)

func main() {
	db, err := rawdb.Open(rawdb.OpenOptions{Directory: os.Args[1], Ancient: os.Args[1] + "/ancient", Namespace: "XDC/chaindata"})
	if err != nil {
		panic(err)
	}
	h := rawdb.ReadCanonicalHash(db, 0)
	cfg := rawdb.ReadChainConfig(db, h)
	b, _ := json.MarshalIndent(cfg, "", " ")
	fmt.Println(string(b))
}
