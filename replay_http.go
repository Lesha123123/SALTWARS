package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *webServer) replay(w http.ResponseWriter, r *http.Request) {
	token := bearer(r)
	if token == "" {
		writeProblem(w, noSession())
		return
	}
	if store := s.game.replay; store != nil {
		select {
		case store.serving <- struct{}{}:
			defer func() { <-store.serving }()
		default:
			writeProblem(w, issue(429, "Сервер занят чтением повторов. Попробуйте ещё раз."))
			return
		}
	}
	q := r.URL.Query()
	var round uint64
	chunk := -1
	valid := true
	for k, val := range q {
		if len(val) != 1 || val[0] == "" {
			valid = false
			break
		}
		switch k {
		case "round":
			value, err := strconv.ParseUint(val[0], 10, 53)
			if err != nil || value == 0 {
				valid = false
			}
			round = value
		case "chunk":
			value, err := strconv.ParseUint(val[0], 10, 16)
			if err != nil {
				valid = false
			}
			chunk = int(value)
		default:
			valid = false
		}
	}
	if !valid || round == 0 && chunk >= 0 {
		writeProblem(w, issue(400, "Не удалось открыть выбранный повтор. Обновите список повторов."))
		return
	}
	index, replay, err := s.game.lookupReplay(token, round)
	if err != nil {
		writeProblem(w, err)
		return
	}
	if replay == nil {
		writeJSON(w, 200, index)
		return
	}
	if chunk < 0 {
		writeJSON(w, 200, replay.manifest)
		return
	}
	if chunk >= len(replay.packed) {
		writeProblem(w, issue(404, "Часть записи матча недоступна. Обновите список повторов."))
		return
	}
	// Seal and ownership were checked under the hub lock; compressed bytes
	// are immutable and streamed only outside it, with bounded concurrency.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(8 * time.Second))
	w.Header().Set("Vary", "Accept-Encoding")
	unit := replay.packed[chunk]
	if acceptGzip(strings.Join(r.Header.Values("Accept-Encoding"), ",")) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(unit)))
		_, _ = w.Write(unit)
		return
	}
	g, err := gzip.NewReader(bytes.NewReader(unit))
	if err != nil {
		writeProblem(w, issue(500, "Не удалось прочитать повтор."))
		return
	}
	defer g.Close()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = io.Copy(w, g)
}
