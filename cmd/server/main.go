package main

import (
	"fmt"
	"log"
	"net/http"

	"aijianli/internal/store"
)

func main() {
	s, err := store.Open("data/app.db")
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	addr := "127.0.0.1:8787"
	fmt.Println("listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
