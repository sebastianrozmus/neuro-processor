package straznik

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
)

func TestClientSendsTheTurnAndReadsTheVerdict(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var turn game.GuardTurn
		if r.URL.Path != "/straznik" || json.NewDecoder(r.Body).Decode(&turn) != nil || turn.Mode != "repair" || turn.Slots["cena"] != "40 groszy" {
			http.Error(w, "zła prośba", http.StatusBadRequest)

			return
		}

		_ = json.NewEncoder(w).Encode(map[string]any{"issues": []string{}, "text": "Za {cena}.", "changes": []string{"usun-zdanie:Razem {cena}."}, "repaired": true})
	}))
	defer server.Close()

	client := New(server.URL+"/", 2)
	verdict, err := client.Guard(context.Background(), game.GuardTurn{Mode: "repair", Reply: "Za {cena}. Razem {cena}.", Slots: map[string]string{"cena": "40 groszy"}})
	if err != nil || !verdict.Repaired || verdict.Text != "Za {cena}." || client.Rerolls() != 2 {
		t.Errorf("verdict = %+v, %v", verdict, err)
	}

	if _, err := client.Guard(context.Background(), game.GuardTurn{Mode: "check"}); err == nil {
		t.Error("an error of the server went unnoticed")
	}
}
