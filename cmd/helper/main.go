package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"quienva/internal/pair"
)

func main() {
	client, err := pair.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer client.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			var cmd pair.Command
			if json.Unmarshal(scanner.Bytes(), &cmd) == nil {
				client.Send(cmd)
			}
		}
	}()
	out := json.NewEncoder(os.Stdout)
	for {
		select {
		case <-done:
			return
		case snapshot, ok := <-client.Updates():
			if !ok || out.Encode(snapshot) != nil {
				return
			}
		}
	}
}
