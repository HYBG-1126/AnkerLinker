package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	m "ankerlinker/modules/ble"
	"github.com/egoist/mygo/native"
)

var _ = io.EOF
var _ = time.Second
var _ = native.ErrClosed

func out(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		fail(err)
	}
	fmt.Println(string(b))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10000000000)
	defer cancel()
	_ = ctx
	v, err := m.NewCentral()
	if err != nil {
		fail(err)
	}
	var a struct {
	}
	if err := json.Unmarshal([]byte(os.Args[1]), &a); err != nil {
		fail(fmt.Errorf("the arguments: %w", err))
	}
	for x, err := range v.Events(ctx) {
		if err != nil {
			fail(err)
		}
		out(x)
	}
	native.Flush()
}
